package telegram

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	msg "github.com/AlonaBot/AlonaBot/sdk/message"
)

const (
	albumRule   = "telegram.album"
	replyRule   = "telegram.reply_first"
	buttonsRule = "telegram.buttons_last"
)

//go:embed declarations/formats.json
var formatsJSON []byte

//go:embed declarations/combinations.json
var combinationsJSON []byte

// formatDeclaration 仅补充平台支持信息；基础 Schema 与例子由 SDK 生成。
type formatDeclaration struct {
	Name              string                `json:"name"`
	Status            msg.SupportStatus     `json:"status"`
	Description       string                `json:"description"`        // 非空时替换 SDK 说明。
	AppendDescription string                `json:"append_description"` // 保留前导空格，与 SDK 说明直接拼接。
	Sources           []msg.MediaSourceName `json:"sources"`
}

func messageFormats() []msg.MessageFormat {
	// 1. 每次解析平台补充，确保调用者修改声明时不会影响下一次装配。
	var declarations []formatDeclaration
	if err := json.Unmarshal(formatsJSON, &declarations); err != nil {
		panic(fmt.Errorf("decode declarations/formats.json: %w", err))
	}

	// 2. SDK 继续拥有标准格式、Schema 和例子，Go 常量提供运行时共用限额。
	formats := msg.StandardFormats()
	for index := range formats {
		format := &formats[index]
		format.Status = msg.SupportSupported
		for _, declaration := range declarations {
			if declaration.Name != format.Name {
				continue
			}
			format.Status = declaration.Status
			format.Sources = declaration.Sources
			if declaration.Description != "" {
				format.Description = declaration.Description
			}
			format.Description += strings.ReplaceAll(declaration.AppendDescription, "{max_caption_utf16}", strconv.Itoa(maxCaptionUTF16))
		}
		if format.Name == "text" || format.Name == "markdown" {
			format.TextLimit = &msg.TextLimit{Max: maxTextUTF16, Unit: msg.TextUTF16CodeUnits}
		}
	}
	return formats
}

func combinationRules() []msg.CombinationRule {
	var rules []msg.CombinationRule
	if err := json.Unmarshal(combinationsJSON, &rules); err != nil {
		panic(fmt.Errorf("decode declarations/combinations.json: %w", err))
	}
	for index := range rules {
		rules[index].Description = strings.ReplaceAll(rules[index].Description, "{max_album_media}", strconv.Itoa(maxAlbumMedia))
	}
	return rules
}
