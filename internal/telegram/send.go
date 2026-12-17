package telegram

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/AlonaBot/AlonaBot/sdk"
	"github.com/AlonaBot/AlonaBot/sdk/adapter"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	msg "github.com/AlonaBot/AlonaBot/sdk/message"
)

type sentMessage struct {
	ID   *int64 `json:"message_id"` // nil 表示平台遗漏 ID；0 表示已接受但无可用 ID。
	Date int64  `json:"date"`       // Unix 秒；只以非零值填写接收时间。
}

// Send 将直接发送与 SDK 共用相同的物理计划和逐项回执。
func (i *instance) Send(ctx context.Context, to string, chain msg.Chain) (*msg.SendResult, *errcode.Error) {
	operations, safe := i.SendPlan(ctx, to, chain)
	if safe != nil {
		result := adapter.Rejected()
		result.Session = to
		return result, safe
	}
	return adapter.ExecuteSendPlan(ctx, to, len(chain), operations)
}

// SendPlan 校验整链并绑定物理操作；媒体在所属操作执行时才读取。
func (i *instance) SendPlan(_ context.Context, to string, chain msg.Chain) ([]adapter.SendOperation, *errcode.Error) {
	target, safe := parseChatTarget(to)
	if safe != nil {
		return nil, safe
	}
	plan, safe := buildSendPlan(target, chain)
	if safe != nil {
		return nil, safe
	}
	operations := make([]adapter.SendOperation, len(plan.operations))
	for index, operation := range plan.operations {
		operations[index] = adapter.SendOperation{
			SegmentIndexes: operation.segmentIndexes,
			Execute: func(ctx context.Context) (*msg.SendResult, *errcode.Error) {
				if index == 0 {
					if safe := i.checkChatType(ctx, target); safe != nil {
						return adapter.Rejected(), safe
					}
				}
				return i.sendOperation(ctx, operation)
			},
		}
	}
	return operations, nil
}

// sendOperation 执行一次 Bot API 发送，保留相册消息和可用 ID。
func (i *instance) sendOperation(ctx context.Context, operation sendOperation) (*msg.SendResult, *errcode.Error) {
	// 1. 调用平台；上传只读取当前操作使用的媒体。
	result := adapter.Accepted()
	i.usedSendCapabilities(result, operation)
	var messages []sentMessage
	var message sentMessage
	var response any = &message
	if operation.method == "sendMediaGroup" {
		response = &messages
	}
	var err error
	if len(operation.uploads) > 0 {
		err = i.client.multipart(ctx, operation.method, operation.params, operation.uploads, i.writeSendMedia, response)
	} else {
		err = i.client.call(ctx, operation.method, operation.params, response)
	}
	if err != nil {
		result.Status = msg.SendUnknown
		var api *apiError
		if errors.As(err, &api) {
			result.Status = msg.SendRejected
		}
		return result, i.platformSendError(ctx, err)
	}
	if operation.method != "sendMediaGroup" {
		messages = []sentMessage{message}
	}

	// 2. 零 ID 代表已接收但无法引用；记录相册中可确认的部分。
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
	safe := planError(errcode.ProtocolError, "telegram response omitted message IDs")
	result.Status = msg.SendUnknown
	if accepted {
		result.Status = msg.SendPartial
		result.PlatformMessageIDs = part.PlatformMessageIDs
	}
	result.PartResults = append(result.PartResults, msg.PartResult{Status: msg.PartUnknown, Error: safe})
	return result, safe
}

// writeSendMedia 将内联字节或 Core 令牌内容写入当前上传；取消和读取、写入错误原样返回。
func (i *instance) writeSendMedia(ctx context.Context, writer io.Writer, upload plannedUpload) error {
	// 1. 内联来源直接写入规划阶段已解码的字节。
	if upload.token == "" {
		_, err := writer.Write(upload.content)
		return err
	}

	// 2. 令牌来源按本操作的上下文分块读取，保留上传和关闭错误。
	reader, err := adapter.OpenMedia(ctx, i.core, upload.token)
	if err != nil {
		return err
	}
	_, err = io.Copy(writer, reader)
	return errors.Join(err, reader.Close())
}

// platformSendError 保留完整脱敏文本及 SDK、平台错误码，只将调用方 ctx 的实际结束映射为取消或到期。
// err 中的内部清理取消仍保留为诊断，调用方 context 活跃时沿用实际失败分类。
func (i *instance) platformSendError(ctx context.Context, err error) *errcode.Error {
	code := errcode.Unavailable
	message := i.client.safeError(err).Error()
	var public *sdk.Error
	if errors.As(err, &public) {
		code = public.Code
	}

	if errors.Is(err, context.Canceled) && errors.Is(ctx.Err(), context.Canceled) {
		code = errcode.Cancelled
	} else if errors.Is(err, context.DeadlineExceeded) && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		code = errcode.DeadlineExceeded
	}

	var api *apiError
	if errors.As(err, &api) {
		switch api.status {
		case http.StatusBadRequest:
			code = errcode.InvalidArgument
		case http.StatusUnauthorized:
			code = errcode.Unauthenticated
		case http.StatusForbidden:
			code = errcode.PermissionDenied
		case http.StatusTooManyRequests:
			code = errcode.ResourceExhausted
			message = fmt.Sprintf("%s; retry_after=%d seconds", message, int64(api.retryAfter/time.Second))
		}
	}

	return planError(code, message)
}

// usedSendCapabilities 向 result.CapabilitiesUsed 追加当前操作实际使用且尚未记录的能力。
// result 必须非 nil，其余字段保留；此操作只读取平台声明，不发送请求或返回错误。
func (i *instance) usedSendCapabilities(result *msg.SendResult, operation sendOperation) {
	// 1. 从当前请求的方法与参数识别实际使用的能力名称。
	names := []string{"message.send"}
	if operation.method == "sendMediaGroup" {
		names = append(names, "message.album")
	}
	if operation.method == "sendVoice" {
		names = append(names, "message.voice")
	}
	if operation.params["reply_parameters"] != nil {
		names = append(names, "message.reference")
	}
	if operation.params["reply_markup"] != nil {
		names = append(names, "message.buttons")
	}

	// 2. 只追加平台已声明且本次回执尚未记录的能力，保持首次使用顺序。
	for _, name := range names {
		found := false
		for _, used := range result.CapabilitiesUsed {
			if used.Name == name {
				found = true
				break
			}
		}
		if found {
			continue
		}
		for _, declared := range i.Capabilities() {
			if declared.Name == name {
				result.CapabilitiesUsed = append(result.CapabilitiesUsed, declared)
				break
			}
		}
	}
}
