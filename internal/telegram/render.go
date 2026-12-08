package telegram

import (
	"strconv"
	"strings"

	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	msg "github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/alonabot-adapter-telegram/internal/telegramtext"
)

// Telegram Bot API 的发送文本、caption 和 callback_data 上限。
const (
	maxTextUTF16     = 4096
	maxCaptionUTF16  = 1024
	maxCallbackBytes = 64
)

func planError(code errcode.Code, message string) *errcode.Error {
	return &errcode.Error{Code: code, Message: message}
}

func invalidPlan(message string) *errcode.Error {
	return planError(errcode.InvalidArgument, message)
}

func decimalID(value string) (int64, bool) {
	id, err := strconv.ParseInt(value, 10, 64)
	return id, err == nil
}

func renderText(segments msg.Chain) (map[string]any, *errcode.Error) {
	// 1. 合并文本和提及，将实体偏移平移到合并后的位置。
	var output strings.Builder
	var entities []map[string]any
	units := 0
	for _, segment := range segments {
		if text, ok := segment.(msg.TextSegment); ok {
			for _, entity := range text.Entities {
				rendered, err := telegramtext.Entity(text.Text, entity, units)
				if err != nil {
					return nil, err
				}
				entities = append(entities, rendered)
			}
			output.WriteString(text.Text)
			units += telegramtext.UTF16Length(text.Text)
			continue
		}
		mention, ok := segment.(msg.MentionSegment)
		if !ok {
			return nil, invalidPlan("missing text or mention")
		}
		id, ok := decimalID(mention.ExternalUserID)
		if !ok {
			return nil, planError(errcode.Unsupported, "telegram mention requires a decimal user ID")
		}
		display := mention.Display
		if mention.Display == "" {
			display = mention.ExternalUserID
		}
		if display == "" {
			return nil, invalidPlan("mention display must not be empty")
		}
		length := telegramtext.UTF16Length(display)
		output.WriteString(display)
		entities = append(entities, map[string]any{"type": "text_mention", "offset": units, "length": length, "user": map[string]any{"id": id}})
		units += length
	}

	// 2. 在产生请求前拒绝超限；保留原文字和实体，不截断。
	if units == 0 || units > maxTextUTF16 {
		return nil, invalidPlan("telegram text exceeds UTF-16 length limits")
	}
	result := map[string]any{"text": output.String()}
	if len(entities) > 0 {
		result["entities"] = entities
	}
	return result, nil
}

// checkButtons 校验布局、标签及 URL 与 CoreToken 互斥，允许选项按钮尚未签发 CoreToken。
func checkButtons(buttons msg.ButtonsSegment) *errcode.Error {
	if len(buttons.Rows) == 0 {
		return invalidPlan("buttons require rows")
	}
	for _, row := range buttons.Rows {
		if len(row) == 0 {
			return invalidPlan("button row must not be empty")
		}
		for _, button := range row {
			if button.Label == "" {
				return invalidPlan("button label must not be empty")
			}
			if button.URL != "" && button.CoreToken != "" {
				return invalidPlan("URL button must not include core_token")
			}
		}
	}
	return nil
}

func renderButtons(buttons msg.ButtonsSegment) (map[string]any, *errcode.Error) {
	// 1. 复用预检的布局与标签规则。
	if err := checkButtons(buttons); err != nil {
		return nil, err
	}

	// 2. 链接按钮保留 URL；选项按钮携带 Core 已签发且长度合规的 token（按字节计）。
	rows := make([][]map[string]any, 0, len(buttons.Rows))
	for _, row := range buttons.Rows {
		rendered := make([]map[string]any, 0, len(row))
		for _, button := range row {
			if button.URL != "" {
				rendered = append(rendered, map[string]any{"text": button.Label, "url": button.URL})
				continue
			}
			if len(button.CoreToken) == 0 || len(button.CoreToken) > maxCallbackBytes {
				return nil, invalidPlan("button core_token must contain 1 to 64 bytes")
			}
			rendered = append(rendered, map[string]any{"text": button.Label, "callback_data": button.CoreToken})
		}
		rows = append(rows, rendered)
	}
	return map[string]any{"inline_keyboard": rows}, nil
}
