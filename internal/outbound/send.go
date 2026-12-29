// Package outbound 校验和规划 Telegram 消息，执行发送、编辑和删除并生成回执。
package outbound

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strconv"
	"time"

	"github.com/AlonaBot/AlonaBot/sdk/adapter"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	msg "github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/alonabot-adapter-telegram/internal/client"
)

// Sender 复用账号的客户端、媒体读取能力和会话类型查询。
type Sender struct {
	client          *client.Client
	core            adapter.Core
	resolveChatType func(context.Context, int64) (msg.ChatType, *errcode.Error)
}

// New 将出站操作绑定到同一账号的客户端、Core 和会话类型缓存。
func New(bot *client.Client, core adapter.Core, resolve func(context.Context, int64) (msg.ChatType, *errcode.Error)) Sender {
	return Sender{client: bot, core: core, resolveChatType: resolve}
}

type sentMessage struct {
	ID   *int64 `json:"message_id"` // nil 表示平台遗漏 ID；0 表示已接受但无可用 ID。
	Date int64  `json:"date"`       // Unix 秒；只以非零值填写接收时间。
}

// Send 将直接发送与 SDK 共用相同的物理计划和逐项回执。
func (s *Sender) Send(ctx context.Context, to string, chain msg.Chain) (*msg.SendResult, *errcode.Error) {
	operations, safe := s.SendPlan(ctx, to, chain)
	if safe != nil {
		result := adapter.Rejected()
		result.Session = to
		return result, safe
	}
	return adapter.ExecuteSendPlan(ctx, to, len(chain), operations)
}

// SendPlan 校验整链并绑定物理操作；媒体在所属操作执行时才读取。
func (s *Sender) SendPlan(_ context.Context, to string, chain msg.Chain) ([]adapter.SendOperation, *errcode.Error) {
	target, safe := ParseTarget(to)
	if safe != nil {
		return nil, safe
	}
	plan, safe := buildSendPlan(target, chain)
	if safe != nil {
		return nil, safe
	}
	operations := make([]adapter.SendOperation, len(plan.operations))
	// SDK 按顺序执行本次计划，引用只在同一段连续媒体内共享。
	var firstID int64
	for index, operation := range plan.operations {
		operations[index] = adapter.SendOperation{
			SegmentIndexes: operation.segmentIndexes,
			Execute: func(ctx context.Context) (*msg.SendResult, *errcode.Error) {
				if index == 0 {
					if safe := target.CheckChatType(ctx, s.resolveChatType); safe != nil {
						return adapter.Rejected(), safe
					}
				}
				if !operation.continuation {
					firstID = 0
				} else if firstID != 0 {
					operation.params["reply_parameters"] = map[string]any{"message_id": firstID}
				}
				return s.sendOperation(ctx, operation, &firstID)
			},
		}
	}
	return operations, nil
}

// sendOperation 执行一次 Bot API 发送，保留相册消息和可用 ID。
func (s *Sender) sendOperation(ctx context.Context, operation sendOperation, firstID *int64) (*msg.SendResult, *errcode.Error) {
	// 1. 调用平台；上传只读取当前操作使用的媒体。
	for _, video := range operation.videos {
		if err := s.describeVideo(ctx, video); err != nil {
			return adapter.Rejected(), s.client.SendError(ctx, err)
		}
	}
	result := adapter.Accepted()
	result.CapabilitiesUsed = usedSendCapabilities(operation)
	var messages []sentMessage
	var message sentMessage
	var response any = &message
	if operation.method == "sendMediaGroup" {
		response = &messages
	}
	var err error
	if len(operation.uploads) > 0 {
		err = s.client.Multipart(ctx, operation.method, operation.params, operation.uploads, s.writeSendMedia, response)
	} else {
		err = s.client.Call(ctx, operation.method, operation.params, response)
	}
	if err != nil {
		result.Status = msg.SendUnknown
		var api *client.APIError
		if errors.As(err, &api) {
			result.Status = msg.SendRejected
		}
		return result, s.client.SendError(ctx, err)
	}
	if operation.method != "sendMediaGroup" {
		messages = []sentMessage{message}
	}

	// 2. 零 ID 代表已接收但无法引用；记录相册中可确认的部分。
	if !operation.continuation && operation.method == "sendMediaGroup" && len(messages) > 0 && messages[0].ID != nil {
		*firstID = *messages[0].ID
	}
	part := msg.PartResult{Status: msg.PartAccepted}
	complete, accepted := len(messages) > 0, false
	for _, returned := range messages {
		if returned.ID == nil {
			complete = false
			continue
		}
		accepted = true
		if *returned.ID == 0 {
			part.MessageIDsUnavailable = true
		} else {
			part.PlatformMessageIDs = append(part.PlatformMessageIDs, strconv.FormatInt(*returned.ID, 10))
		}
		if result.ProviderAcceptedAt.IsZero() && returned.Date != 0 {
			result.ProviderAcceptedAt = time.Unix(returned.Date, 0)
		}
	}
	if accepted {
		result.PartResults = append(result.PartResults, part)
	}
	if complete {
		result.PlatformMessageIDs = part.PlatformMessageIDs
		return result, nil
	}
	safe := PlanError(errcode.ProtocolError, "telegram response omitted message IDs")
	result.Status = msg.SendUnknown
	if accepted {
		result.Status = msg.SendPartial
		result.PlatformMessageIDs = part.PlatformMessageIDs
	}
	result.PartResults = append(result.PartResults, msg.PartResult{Status: msg.PartUnknown, Error: safe})
	return result, safe
}

// writeSendMedia 将内联字节或 Core 令牌内容写入当前上传；取消和读取、写入错误原样返回。
func (s *Sender) writeSendMedia(ctx context.Context, writer io.Writer, upload client.Upload) error {
	reader, err := s.openUpload(ctx, upload)
	if err != nil {
		return err
	}
	_, err = io.Copy(writer, reader)
	return errors.Join(err, reader.Close())
}

// openUpload 读取规划阶段已解码的内联字节，或按本操作的上下文分块读取令牌内容。
func (s *Sender) openUpload(ctx context.Context, upload client.Upload) (io.ReadCloser, error) {
	if upload.Token == "" {
		return io.NopCloser(bytes.NewReader(upload.Content)), nil
	}
	return adapter.OpenMedia(ctx, s.core, upload.Token)
}

const buttonsCapability = "message.buttons"

// usedCapability 记录单次平台操作使用的标准能力。
func usedCapability(name string) msg.Capability {
	return msg.Capability{Name: name, Version: 1, Supported: true}
}

// usedSendCapabilities 按请求方法和参数记录本次发送使用的能力。
func usedSendCapabilities(operation sendOperation) []msg.Capability {
	send := usedCapability("message.send")
	send.TextLimit = &msg.TextLimit{Max: MaxTextUTF16, Unit: msg.TextUTF16CodeUnits}
	used := []msg.Capability{send}
	if operation.method == "sendMediaGroup" {
		used = append(used, usedCapability("message.album"))
	}
	if operation.method == "sendVoice" {
		used = append(used, usedCapability("message.voice"))
	}
	if operation.params["reply_parameters"] != nil {
		used = append(used, usedCapability("message.reference"))
	}
	if operation.params["reply_markup"] != nil {
		used = append(used, usedCapability(buttonsCapability))
	}
	return used
}
