package outbound

import (
	"encoding/json"
	"fmt"

	msg "github.com/AlonaBot/AlonaBot/sdk/message"
)

const (
	albumRule   = "telegram.album"
	replyRule   = "telegram.reply_first"
	buttonsRule = "telegram.buttons_last"
	htmlRule    = "telegram.html_caption"
)

// albumWithButtonsExample 演示相册后接文本，再由文本携带按钮。
const albumWithButtonsExample = `{"parts":[
	{"type":"image","source":{"https_url":"https://example.com/first.jpg"}},
	{"type":"image","source":{"https_url":"https://example.com/second.jpg"}},
	{"type":"text","text":"Choose an option"},
	{"type":"buttons","rows":[[{"label":"Continue"}]]}
]}`

// CombinationRules 返回供调用方查询的消息组合说明；实际约束由发送计划执行。
func CombinationRules() []msg.CombinationRule {
	return []msg.CombinationRule{
		{
			Name:        albumRule,
			Formats:     []string{"image", "video"},
			Description: fmt.Sprintf("Consecutive images and videos form albums of at most %d items. Split groups reply to the first group. Photo albums avoid a lone final photo when captions and buttons allow. GIF animations and voice messages break albums.", maxAlbumMedia),
			ExampleJSON: json.RawMessage(albumWithButtonsExample),
		},
		{
			Name:        replyRule,
			Formats:     []string{"quote", "text", "markdown", "mention", "image", "video", "voice", "file"},
			Description: "At most one quote; it applies only to the first physical delivery and must refer to the same chat.",
			ExampleJSON: json.RawMessage(`{"parts":[
				{"type":"quote","message_ref":"<confirmed-message-ref>"},
				{"type":"image","source":{"https_url":"https://example.com/first.jpg"}},
				{"type":"text","text":"Details"}
			]}`),
		},
		{
			Name:        buttonsRule,
			Formats:     []string{"buttons", "text", "markdown", "mention", "image", "video", "voice", "file"},
			Description: "At most one keyboard; it attaches only to the last physical delivery. An album cannot carry buttons: add text after the album, then buttons. Labels are preserved in full and must be nonempty.",
			ExampleJSON: json.RawMessage(albumWithButtonsExample),
		},
		{
			Name:        htmlRule,
			Formats:     []string{"telegram.html", "image", "video", "voice", "file"},
			Description: "telegram.html directly after media becomes the caption of that delivery, on the first item of an album. That media must not set its own caption. In any other position it is sent as a separate message.",
			ExampleJSON: json.RawMessage(`{"parts":[
				{"type":"image","source":{"https_url":"https://example.com/first.jpg"}},
				{"type":"telegram.html","version":1,"payload":{"text":"<b>Title</b>"}}
			]}`),
		},
		{
			Name:        "telegram.text_run",
			Formats:     []string{"text", "markdown", "mention"},
			Description: "Adjacent text, rendered Markdown and mentions share the text limit. User ID must be decimal.",
		},
		{
			Name:        "telegram.media_sources",
			Formats:     []string{"image", "video", "voice", "file"},
			Description: fmt.Sprintf("Caption limit: %d UTF-16 code units. Trusted image/gif references and GIF8 inline bytes are sent as standalone animations; HTTPS image URLs pass directly to Telegram. Filename must not contain a path.", maxCaptionUTF16),
		},
	}
}
