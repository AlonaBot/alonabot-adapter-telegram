package integration_test

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/AlonaBot/AlonaBot/sdk/adapter"
	msg "github.com/AlonaBot/AlonaBot/sdk/message"
	telegram "github.com/AlonaBot/alonabot-adapter-telegram"
	"github.com/AlonaBot/alonabot-adapter-telegram/message"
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
		msg.ImageURL("https://example.com/second.jpg"),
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

// mp4Box 按 MP4 盒结构封装内容。
func mp4Box(name string, body ...[]byte) []byte {
	box := append(make([]byte, 4), name...)
	for _, part := range body {
		box = append(box, part...)
	}
	binary.BigEndian.PutUint32(box, uint32(len(box)))
	return box
}

// TestHTMLMessage 验证 HTML 作为相册说明、独立正文和视频说明的归属，以及上传视频携带的显示尺寸和时长。
func TestHTMLMessage(t *testing.T) {
	// 1. 视频索引位于文件末尾，轨道为 1920×1080 并旋转 90 度，时长 20.6 秒。
	movie := make([]byte, 100)
	binary.BigEndian.PutUint32(movie[12:], 1000)
	binary.BigEndian.PutUint32(movie[16:], 20600)
	track := make([]byte, 84)
	binary.BigEndian.PutUint32(track[44:], 1<<16)
	binary.BigEndian.PutUint32(track[76:], 1920<<16)
	binary.BigEndian.PutUint32(track[80:], 1080<<16)
	video := slices.Concat(mp4Box("ftyp", []byte("isom")), mp4Box("mdat", make([]byte, 1<<20)),
		mp4Box("moov", mp4Box("mvhd", movie), mp4Box("trak", mp4Box("tkhd", track))))
	server := telegramtest.NewServer(t, "html-test")
	core := &sendTestCore{recordingCore: newRecordingCore(), media: map[string][]byte{"video": video}}
	config, err := json.Marshal(map[string]string{"token": "html-test", "api_mode": "self_hosted", "api_base_url": server.URL()})
	if err != nil {
		t.Fatal(err)
	}
	running, err := telegram.New().Start(adapter.NewContext(context.Background(), adapter.StartRequest{InstanceID: "html-instance", ConfigJSON: config}, core))
	if err != nil {
		t.Fatal(err)
	}
	registerStop(t, running)

	// 2. 相册后的首个 HTML 是说明，第二个 HTML 单独发送并承载按钮；视频说明与按钮同属一条消息。
	buttons := msg.Buttons([]msg.Button{{Label: "Open", CoreToken: "core-token"}})
	const body = "<blockquote expandable>A &amp; B</blockquote>"
	for _, chain := range []msg.Chain{
		{msg.ImageURL("https://example.com/1.jpg"), msg.ImageURL("https://example.com/2.jpg"), message.HTML(body), message.HTML("<b>end</b>"), buttons},
		{msg.Video(msg.MediaSource{MediaRef: "video", MIME: "video/mp4"}), message.HTML(body), buttons},
	} {
		result, safe := running.Send(context.Background(), "html-instance:group:-123", chain)
		if safe != nil || result.Status != msg.SendAccepted {
			t.Fatalf("send: result=%+v error=%v", result, safe)
		}
	}

	// 3. 核对平台请求。
	requests := server.Requests()
	if len(requests) != 3 || requests[0].Method != "sendMediaGroup" || requests[1].Method != "sendMessage" || requests[2].Method != "sendVideo" {
		t.Fatalf("deliveries: %+v", requests)
	}
	first := requests[0].Params["media"].([]any)[0].(map[string]any)
	if first["caption"] != body || first["parse_mode"] != "HTML" {
		t.Fatalf("album caption: %+v", first)
	}
	if requests[1].Params["text"] != "<b>end</b>" || requests[1].Params["parse_mode"] != "HTML" || requests[1].Params["reply_markup"] == nil {
		t.Fatalf("message: %+v", requests[1].Params)
	}
	params := requests[2].Params
	if params["caption"] != body || params["reply_markup"] == nil || fmt.Sprintf("%v %v %v", params["width"], params["height"], params["duration"]) != "1080 1920 21" {
		t.Fatalf("video: %+v", params)
	}
}
