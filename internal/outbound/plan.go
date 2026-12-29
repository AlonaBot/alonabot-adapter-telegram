package outbound

import (
	"slices"

	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	msg "github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/alonabot-adapter-telegram/internal/client"
	"github.com/AlonaBot/alonabot-adapter-telegram/internal/telegramtext"
	"github.com/AlonaBot/alonabot-adapter-telegram/message"
)

const maxAlbumMedia = 10 // MESSAGE-MODEL §6.2：连续图片、视频每组最多十项。

// sendOperation 保存一次 Bot API 投递及其输入片段归属。
type sendOperation struct {
	continuation   bool // 与上一操作属于同一段连续媒体。
	method         string
	params         map[string]any
	uploads        []client.Upload
	videos         []videoUpload // uploads 中的视频，发送前补充宽高和时长。
	segmentIndexes []uint32      // 输入链中从零开始的下标，升序排列，含归本次投递的引用或按钮。
}

// sendPlan 按输入顺序保存非空投递列表，供 Send 依次执行并记录分项回执。
type sendPlan struct {
	operations []sendOperation
}

// sendTopology 保存预检与发送共用的编排，仅依据链内信息分组，媒体取件留给发送阶段。
type sendTopology struct {
	common                       map[string]any // 每次投递共用的 chat_id 和可选 message_thread_id。
	content                      msg.Chain      // 已移除引用和按钮的可发送内容，保持输入顺序。
	indexes                      []uint32       // 与 content 一一对应，值为输入链中从零开始的下标。
	groups                       []sendGroup    // 按 content 的位置划分投递；unknown 时分组尚待可信 MIME 确定。
	reply                        map[string]any // 首次投递使用的 reply_parameters，缺少引用时为 nil。
	referenceIndex, buttonsIndex int            // 各自在原始输入链中的下标；-1 表示未提供。
	unknown                      bool           // 至少一张图片缺少决定独立动画或相册分组的可信 MIME。
}

// sendGroup 用非空半开区间标记 content 中归同一次投递的连续片段。
type sendGroup struct {
	start, end int  // content[start:end]，引用和按钮由 buildSendPlan 另行归属。
	caption    bool // content[end] 是这组媒体的 HTML 说明。
}

func planTopology(target Target, chain msg.Chain) (*sendTopology, *errcode.Error) {
	// 1. 校验目标、引用和按钮结构，分离可发送内容并保留原下标。
	common := map[string]any{"chat_id": target.ID}
	if target.Thread != "" {
		threadID, ok := DecimalID(target.Thread)
		if !ok {
			return nil, InvalidPlan("telegram target requires a decimal thread_id")
		}
		common["message_thread_id"] = threadID
	}
	topology := &sendTopology{}
	var content msg.Chain
	var indexes []uint32
	referenceIndex, buttonsIndex := -1, -1
	var reply map[string]any
	for index, segment := range chain {
		if segment == nil {
			return nil, InvalidPlan("missing message segment")
		}
		switch data := segment.(type) {
		case msg.ReferenceSegment:
			if referenceIndex >= 0 {
				return nil, InvalidPlan(replyRule + ": chain requires at most one reference")
			}
			referenceIndex = index
			other, messageID, err := msg.ParseRef(data.Ref)
			if err != nil {
				return nil, InvalidPlan(err.Error())
			}
			id, ok := DecimalID(messageID)
			if !ok {
				return nil, InvalidPlan("reference requires a decimal message ID")
			}
			otherInstance, otherType, otherChat, _, _ := msg.ParseSID(other)
			otherID, ok := DecimalID(otherChat)
			if !ok {
				return nil, InvalidPlan("reference requires a decimal chat_id")
			}
			if otherInstance != target.instance || otherType != target.ChatType || otherID != target.ID {
				return nil, PlanError(errcode.Unsupported, replyRule+": cross-chat replies are unsupported")
			}
			reply = map[string]any{"message_id": id}
		case msg.ButtonsSegment:
			if buttonsIndex >= 0 {
				return nil, InvalidPlan(buttonsRule + ": chain requires at most one buttons segment")
			}
			buttonsIndex = index
			if err := checkButtons(data); err != nil {
				return nil, err
			}
		case msg.MarkdownSegment:
			// SDK 的组合预检会传入尚未渲染的 Markdown。
			text, err := telegramtext.Markdown(data.Content)
			if err != nil {
				return nil, PlanError(errcode.Unsupported, err.Error())
			}
			content = append(content, text)
			indexes = append(indexes, uint32(index))
		case msg.ExtensionSegment:
			// 协议内容在此解码，后续只处理 HTML 载荷。
			if _, err := message.HTMLDef.Decode(data); err != nil {
				return nil, InvalidPlan(err.Error())
			}
			content = append(content, data)
			indexes = append(indexes, uint32(index))
		case msg.TextSegment, msg.MentionSegment, msg.ImageSegment, msg.VideoSegment, msg.FileSegment, msg.VoiceSegment:
			content = append(content, segment)
			indexes = append(indexes, uint32(index))
		case msg.ForwardSegment:
			return nil, PlanError(errcode.Unsupported, "telegram forward segments are unsupported")
		default:
			return nil, InvalidPlan("missing message segment data")
		}
	}
	if len(content) == 0 {
		return nil, InvalidPlan("chain requires sendable content")
	}

	// 2. 合并邻接文本与相册；记录未知 MIME 对后续分组的影响。
	lastUncertain := false
	for start := 0; start < len(content); {
		end := start + 1
		uncertain := imageMIMEUnknown(content[start])
		switch {
		case isText(content[start]):
			for end < len(content) && isText(content[end]) {
				end++
			}
		case isAlbum(content[start]):
			for end < len(content) && end-start < maxAlbumMedia && isAlbum(content[end]) {
				uncertain = uncertain || imageMIMEUnknown(content[end])
				end++
			}
			// 未知图片可能切断前一相册，改变同一连续媒体段的后续分组。
			if start > 0 && isAlbum(content[start-1]) {
				uncertain = uncertain || lastUncertain
				if end-start == 1 && canPairLastPhoto(content, start, buttonsIndex >= 0) {
					topology.groups[len(topology.groups)-1].end--
					start--
				}
			}
		}
		group := sendGroup{start: start, end: end}
		if !isText(content[start]) && !isHTML(content[start]) && end < len(content) && isHTML(content[end]) {
			for _, media := range content[start:end] {
				if _, caption := mediaSource(media); caption != "" {
					return nil, InvalidPlan(htmlRule + ": media followed by telegram.html must not set its own caption")
				}
			}
			group.caption = true
			end++
		}
		topology.groups = append(topology.groups, group)
		topology.unknown = topology.unknown || uncertain
		lastUncertain = uncertain
		start = end
	}

	// 3. 末组确定为相册时拒绝按钮；分组尚未确定则保留 unknown。
	last := topology.groups[len(topology.groups)-1]
	if buttonsIndex >= 0 && last.end-last.start > 1 && isAlbum(content[last.start]) && !lastUncertain {
		return nil, PlanError(errcode.Unsupported, buttonsRule+": telegram cannot attach buttons to an album; add text after the album")
	}
	topology.common, topology.content, topology.indexes = common, content, indexes
	topology.referenceIndex, topology.buttonsIndex, topology.reply = referenceIndex, buttonsIndex, reply
	return topology, nil
}

// canPairLastPhoto 只调整纯图片段，保留末张按钮及两张图片各自的说明归属。
func canPairLastPhoto(content msg.Chain, last int, buttons bool) bool {
	if last+1 == len(content) && buttons || last+1 < len(content) && isHTML(content[last+1]) {
		return false
	}
	for i := last; i >= 0 && isAlbum(content[i]); i-- {
		photo, ok := content[i].(msg.ImageSegment)
		if !ok || i >= last-1 && photo.Caption != "" {
			return false
		}
	}
	return true
}

func buildSendPlan(target Target, chain msg.Chain) (*sendPlan, *errcode.Error) {
	// 1. 与只读预检共用目标、引用与片段分组。
	topology, err := planTopology(target, chain)
	if err != nil {
		return nil, err
	}
	content, indexes, common := topology.content, topology.indexes, topology.common
	plan := &sendPlan{}

	// 2. 按组渲染平台参数和上传描述，取件留给 Send。
	for _, group := range topology.groups {
		start, end := group.start, group.end
		var operation sendOperation
		operation.continuation = start > 0 && isAlbum(content[start]) && isAlbum(content[start-1])
		switch {
		case isText(content[start]):
			rendered, err := renderText(content[start:end])
			if err != nil {
				return nil, err
			}
			operation.method = "sendMessage"
			operation.params = rendered
		case isHTML(content[start]):
			operation.method = "sendMessage"
			operation.params = map[string]any{"text": htmlText(content[start]), "parse_mode": parseModeHTML}
		default:
			var media []map[string]any
			for index := start; index < end; index++ {
				rendered, upload, err := renderMedia(content[index], indexes[index])
				if err != nil {
					return nil, err
				}
				media = append(media, rendered)
				if upload != nil {
					operation.uploads = append(operation.uploads, *upload)
					if rendered["type"] == "video" {
						operation.videos = append(operation.videos, videoUpload{upload: *upload, params: rendered})
					}
				}
			}
			if group.caption {
				media[0]["caption"], media[0]["parse_mode"] = htmlText(content[end]), parseModeHTML
			}
			if len(media) > 1 {
				operation.method = "sendMediaGroup"
				operation.params = map[string]any{"media": media}
			} else {
				params := media[0]
				kind := params["type"].(string)
				operation.method = map[string]string{
					"photo": "sendPhoto", "video": "sendVideo", "document": "sendDocument",
					"voice": "sendVoice", "animation": "sendAnimation",
				}[kind]

				// 单发按媒体类型命名文件字段，其余参数沿用相册项。
				params[kind] = params["media"]
				delete(params, "type")
				delete(params, "media")
				operation.params = params
			}
		}
		for key, value := range common {
			operation.params[key] = value
		}
		if group.caption {
			end++
		}
		operation.segmentIndexes = slices.Clone(indexes[start:end])
		plan.operations = append(plan.operations, operation)
	}

	// 3. 引用归首步，按钮归末步；相册按钮在首发前拒绝。
	if topology.referenceIndex >= 0 {
		plan.operations[0].params["reply_parameters"] = topology.reply
		plan.operations[0].segmentIndexes = append(plan.operations[0].segmentIndexes, uint32(topology.referenceIndex))
	}
	if topology.buttonsIndex >= 0 {
		last := &plan.operations[len(plan.operations)-1]
		if last.method == "sendMediaGroup" {
			return nil, PlanError(errcode.Unsupported, buttonsRule+": telegram cannot attach buttons to an album; add text after the album")
		}
		markup, err := renderButtons(chain[topology.buttonsIndex].(msg.ButtonsSegment))
		if err != nil {
			return nil, err
		}
		last.params["reply_markup"] = markup
		last.segmentIndexes = append(last.segmentIndexes, uint32(topology.buttonsIndex))
	}
	for index := range plan.operations {
		slices.Sort(plan.operations[index].segmentIndexes)
	}
	return plan, nil
}

const parseModeHTML = "HTML" // Bot API 的 parse_mode 值。

func isHTML(s msg.Segment) bool { _, ok := s.(msg.ExtensionSegment); return ok }

// htmlText 读取 planTopology 已确认可解码的 HTML 片段。
func htmlText(s msg.Segment) string {
	payload, _ := message.HTMLDef.Decode(s)
	return payload.Text
}

func isText(s msg.Segment) bool {
	switch s.(type) {
	case msg.TextSegment, msg.MentionSegment:
		return true
	}
	return false
}
func isAlbum(s msg.Segment) bool {
	if isStandaloneMedia(s) {
		return false
	}
	switch s.(type) {
	case msg.ImageSegment, msg.VideoSegment:
		return true
	}
	return false
}
