package integration_test

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/AlonaBot/AlonaBot/sdk/adapter"
	msg "github.com/AlonaBot/AlonaBot/sdk/message"
	telegram "github.com/AlonaBot/alonabot-adapter-telegram"
	"github.com/AlonaBot/alonabot-adapter-telegram/telegramtest"
)

// TestRichMessageAlbumButtons 验证相册后的正文承载按钮，引用仅归首投递且回执保留原下标。
func TestRichMessageAlbumButtons(t *testing.T) {
	// 1. 启动真实 Adapter，以本地 Bot API 模拟端记录平台请求。
	server := telegramtest.NewServer(t, "rich-message-test")
	config, err := json.Marshal(map[string]string{"token": "rich-message-test", "api_mode": "self_hosted", "api_base_url": server.URL()})
	if err != nil {
		t.Fatal(err)
	}
	running, err := telegram.New().Start(adapter.NewContext(context.Background(), adapter.StartRequest{InstanceID: "rich-instance", ConfigJSON: config}, newRecordingCore()))
	if err != nil {
		t.Fatal(err)
	}
	registerStop(t, running)

	// 2. 发送引用、相册、正文和已签发按钮组成的完整消息链。
	chain := msg.Chain{
		msg.Quote(msg.Ref("rich-instance:group:-123", "42")),
		msg.ImageURL("https://example.com/first.jpg"),
		msg.VideoSegment{
			Source:          msg.MediaSource{HTTPSURL: "https://example.com/second.mp4"},
			Caption:         "📷 Details",
			CaptionEntities: []msg.TextEntity{{Type: msg.EntityExpandableBlockquote, LengthUTF16: 10}, {Type: msg.EntityBold, OffsetUTF16: 3, LengthUTF16: 7}},
		},
		msg.Text("Choose an option"),
		msg.Buttons([]msg.Button{{Label: "Continue", CoreToken: "issued-token"}}),
	}
	result, safe := running.Send(context.Background(), "rich-instance:group:-123", chain)
	if safe != nil || result.Status != msg.SendAccepted || len(result.PartResults) != 2 {
		t.Fatalf("send: result=%+v error=%v", result, safe)
	}

	// 3. 核对投递顺序、引用与按钮归属，以及原片段下标和全部平台 ID。
	requests := server.Requests()
	if len(requests) != 2 || requests[0].Method != "sendMediaGroup" || requests[1].Method != "sendMessage" {
		t.Fatalf("delivery order: %+v", requests)
	}
	album := requests[0].Params["media"].([]any)
	photo, video := album[0].(map[string]any), album[1].(map[string]any)
	wantEntities := []any{
		map[string]any{"type": "expandable_blockquote", "offset": float64(0), "length": float64(10)},
		map[string]any{"type": "bold", "offset": float64(3), "length": float64(7)},
	}
	if photo["caption_entities"] != nil || video["caption"] != "📷 Details" || video["supports_streaming"] != true || !reflect.DeepEqual(video["caption_entities"], wantEntities) {
		t.Fatalf("album formatting: %+v", album)
	}
	if requests[0].Params["reply_markup"] != nil || requests[1].Params["reply_parameters"] != nil {
		t.Fatalf("reply or keyboard repeated: %+v", requests)
	}
	if requests[0].Params["reply_parameters"].(map[string]any)["message_id"] != float64(42) {
		t.Fatal("first delivery lost quote")
	}
	keyboard := requests[1].Params["reply_markup"].(map[string]any)["inline_keyboard"].([]any)
	button := keyboard[0].([]any)[0].(map[string]any)
	if requests[1].Params["text"] != "Choose an option" || button["text"] != "Continue" || button["callback_data"] != "issued-token" {
		t.Fatalf("last delivery: %+v", requests[1])
	}
	for index, want := range [][]uint32{{0, 1, 2}, {3, 4}} {
		part := result.PartResults[index]
		if part.Status != msg.PartAccepted || !reflect.DeepEqual(part.SegmentIndexes, want) {
			t.Fatalf("receipt %d: %+v", index, part)
		}
	}
	if !reflect.DeepEqual(result.PlatformMessageIDs, []string{"1", "2", "3"}) {
		t.Fatalf("message IDs: %v", result.PlatformMessageIDs)
	}
}
