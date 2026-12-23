// Package telegramtext 渲染发送和草稿共用的 Telegram 富文本实体。
package telegramtext

import (
	"strconv"
	"unicode/utf16"

	"github.com/AlonaBot/AlonaBot/contracts/markdown"
	native "github.com/AlonaBot/AlonaBot/contracts/message"
	pb "github.com/AlonaBot/AlonaBot/contracts/pb/alonabotv1"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	msg "github.com/AlonaBot/AlonaBot/sdk/message"
)

// Markdown 复用 Core 的 CommonMark 解析及协议解码，得到发送使用的富文本片段。
func Markdown(content string) (msg.TextSegment, error) {
	text, err := markdown.RichText(content)
	if err != nil {
		return msg.TextSegment{}, err
	}

	chain := &pb.MessageChain{Segments: []*pb.Segment{{Data: &pb.Segment_Text{Text: text}}}}
	return native.DecodeChain(chain, nil)[0].(msg.TextSegment), nil
}

// UTF16Length 返回 Telegram 文本、caption 和实体共用的码元数。
func UTF16Length(text string) int { return len(utf16.Encode([]rune(text))) }

func entityBoundary(text string, offset uint64) bool {
	var position uint64
	for _, r := range text {
		if position == offset {
			return true
		}
		position += uint64(utf16.RuneLen(r))
	}
	return position == offset
}

// Entity 将富文本片段的实体转成 Telegram 字段，并按 base 平移 UTF-16 偏移。
func Entity(text string, entity msg.TextEntity, base int) (map[string]any, *errcode.Error) {
	start, length := uint64(entity.OffsetUTF16), uint64(entity.LengthUTF16)
	end := start + length
	if length == 0 || end > uint64(UTF16Length(text)) || !entityBoundary(text, start) || !entityBoundary(text, end) {
		return nil, errcode.InvalidArgument.New("invalid UTF-16 entity range")
	}
	names := map[msg.EntityType]string{
		msg.EntityBlockquote: "blockquote", msg.EntityExpandableBlockquote: "expandable_blockquote",
		msg.EntityBold: "bold", msg.EntityItalic: "italic",
		msg.EntityUnderline: "underline", msg.EntityStrikethrough: "strikethrough",
		msg.EntitySpoiler: "spoiler", msg.EntityCode: "code", msg.EntityPre: "pre",
		msg.EntityTextLink: "text_link", msg.EntityTextMention: "text_mention",
	}
	name, ok := names[entity.Type]
	if !ok {
		return nil, errcode.Unsupported.New("unsupported text entity")
	}
	result := map[string]any{"type": name, "offset": base + int(start), "length": int(length)}
	switch entity.Type {
	case msg.EntityTextLink:
		if entity.URL == "" {
			return nil, errcode.InvalidArgument.New("text_link requires url")
		}
		result["url"] = entity.URL
	case msg.EntityTextMention:
		if entity.ExternalUserID == "" {
			return nil, errcode.InvalidArgument.New("text_mention requires external_user_id")
		}
		id, err := strconv.ParseInt(entity.ExternalUserID, 10, 64)
		if err != nil {
			return nil, errcode.Unsupported.New("telegram mention requires a decimal user ID")
		}
		result["user"] = map[string]any{"id": id}
	case msg.EntityPre:
		if entity.Language != "" {
			result["language"] = entity.Language
		}
	}
	return result, nil
}
