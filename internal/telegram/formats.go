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
	Name    string                `json:"name"`
	Status  msg.SupportStatus     `json:"status"`
	Sources []msg.MediaSourceName `json:"sources"`
}

// messageFormats 从 SDK 标准格式和平台资源生成独立支持策略；损坏资源以原始解码原因报告。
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
		}
		if format.Name == "text" || format.Name == "markdown" {
			format.TextLimit = &msg.TextLimit{Max: maxTextUTF16, Unit: msg.TextUTF16CodeUnits}
		}
	}
	return formats
}

// combinationRules 解析平台组合说明并填入相册与 caption 上限，每次返回独立切片。
func combinationRules() []msg.CombinationRule {
	// 1. 解析平台组合资源，损坏内容连同路径和原始错误显式报告。
	var rules []msg.CombinationRule
	if err := json.Unmarshal(combinationsJSON, &rules); err != nil {
		panic(fmt.Errorf("decode declarations/combinations.json: %w", err))
	}

	// 2. 将真实行为共用的相册和 caption 限额写入说明，返回独立声明。
	for index := range rules {
		rules[index].Description = strings.NewReplacer(
			"{max_album_media}", strconv.Itoa(maxAlbumMedia),
			"{max_caption_utf16}", strconv.Itoa(maxCaptionUTF16),
		).Replace(rules[index].Description)
	}
	return rules
}
