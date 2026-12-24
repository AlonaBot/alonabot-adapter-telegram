// Package message 定义只能发往 Telegram 的消息片段，与 SDK 的标准片段组成同一条消息链。
package message

import (
	"github.com/AlonaBot/AlonaBot/sdk/adapter"
	"github.com/AlonaBot/AlonaBot/sdk/adapter/format"
	sdkmessage "github.com/AlonaBot/AlonaBot/sdk/message"
)

const telegram = adapter.Namespace("telegram")

// HTMLPayload 保存一段 Telegram HTML。
type HTMLPayload struct {
	Text string `json:"text"`
}

// HTMLDef 声明 telegram.html 格式，供适配器登记和插件查询支持情况。
var HTMLDef = format.Define[HTMLPayload](telegram).Name("html").
	Description("Telegram HTML. Directly after an image, video, voice message or file it becomes the caption of that delivery (the first item of an album); otherwise it is sent as its own message. Supports b, i, u, s, code, pre, a, tg-spoiler, blockquote and blockquote expandable. Escape <, > and & in plain text.").
	Example(HTMLPayload{Text: "<b>Title</b>\n<blockquote expandable>Long text</blockquote>"})

// HTML 创建 Telegram HTML 片段。
//
//	c.Send(sdkmessage.Chain{sdkmessage.Video(ref.Source()), message.HTML("<b>标题</b>")})
//
// 紧跟在图片、视频、语音或文件后面时作为该次投递的说明，相册挂在首项；其他位置单独发送一条消息。
// 外部文字须先用 html.EscapeString 转义。标签和长度由 Telegram 校验，发往其他平台返回 UNSUPPORTED。
func HTML(text string) sdkmessage.Segment { return HTMLDef.Segment(HTMLPayload{Text: text}) }
