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

const mediaReadChunk = 1 << 20 // CONTRACTS §1.3：每次媒体读取至多 1 MiB。

type sentMessage struct {
	ID   *int64 `json:"message_id"` // nil 表示平台遗漏 ID 并报错；0 在 SendChain 中表示已接受但无可用 ID。
	Date int64  `json:"date"`       // Unix 秒；SendChain 仅以非零值填写 ProviderAcceptedAt。
}

// SendChain 完整预检后依次执行物理操作，失败时返回已发生的结果和安全错误。
func (i *instance) SendChain(ctx context.Context, to string, chain msg.Chain) (*msg.SendResult, *errcode.Error) {
	// 1. 校验完整输入链并生成发送计划，预检失败时返回拒绝回执。
	result := &msg.SendResult{Session: to, Status: msg.SendRejected}
	target, safe := parseChatTarget(to)
	if safe != nil {
		return result, safe
	}
	plan, safe := buildSendPlan(target, chain)
	if safe != nil {
		return result, safe
	}
	safe = i.checkChatType(ctx, target)
	if safe != nil {
		return result, safe
	}

	// 2. 为全部计划操作预置未尝试回执，保留每项的原始片段下标。
	for index, operation := range plan.operations {
		result.PartResults = append(result.PartResults, msg.PartResult{PartIndex: uint32(index), SegmentIndexes: operation.segmentIndexes, Status: msg.PartNotAttempted})
	}

	// 3. 依次执行物理请求并记录平台确认；遇到失败或调用方取消后停止后续操作。
	for index, operation := range plan.operations {
		part := &result.PartResults[index]
		if err := ctx.Err(); err != nil {
			safe = i.platformSendError(ctx, err)
			part.Error = safe
			break
		}

		// 到达当前操作才分块读取并上传 Core token 媒体；
		// inline_base64 已在规划阶段完整解码并保存在 plannedUpload.content 中。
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
		if err == nil {
			if operation.method != "sendMediaGroup" {
				messages = []sentMessage{message}
			}
			if len(messages) == 0 {
				err = errors.New("telegram returned no messages")
			}
			for _, message := range messages {
				if message.ID == nil {
					err = errors.New("telegram message has no message_id")
					break
				}
			}
		}
		if err != nil {
			part.Status = msg.PartUnknown
			var api *apiError
			if errors.As(err, &api) {
				part.Status = msg.PartRejected
			}
			safe = i.platformSendError(ctx, err)
			part.Error = safe
			break
		}

		// 保留所有已确认 ID；零 ID 只记录平台已接受的事实。
		part.Status = msg.PartAccepted
		for _, message := range messages {
			if *message.ID == 0 {
				part.MessageIDsUnavailable = true
				continue
			}
			id := strconv.FormatInt(*message.ID, 10)
			part.PlatformMessageIDs = append(part.PlatformMessageIDs, id)
			if result.ProviderAcceptedAt.IsZero() && message.Date != 0 {
				result.ProviderAcceptedAt = time.Unix(message.Date, 0)
			}
		}
	}

	// 4. 由 SDK 汇总实际物理操作，保留失败之后全部未尝试项。
	receipt := adapter.NewReceipt(to)
	for _, part := range result.PartResults {
		receipt.Add(part)
	}
	return receipt.Result(result.ProviderAcceptedAt, result.CapabilitiesUsed)
}

// writeSendMedia 将内联字节或 Core 令牌内容写入当前上传；取消和读取、写入错误原样返回。
func (i *instance) writeSendMedia(ctx context.Context, writer io.Writer, upload plannedUpload) error {
	// 1. 内联来源直接写入规划阶段已解码的字节。
	if upload.token == "" {
		_, err := writer.Write(upload.content)
		return err
	}

	// 2. 令牌来源从零偏移分块读取，逐块写入，任一失败立即返回原始原因。
	var offset uint64
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		chunk, next, eof, err := i.core.ReadMedia(ctx, upload.token, offset, mediaReadChunk)
		if err != nil {
			return err
		}
		if _, err := writer.Write(chunk); err != nil {
			return err
		}
		if eof {
			return nil
		}
		offset = next
	}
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
