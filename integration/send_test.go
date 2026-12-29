package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/AlonaBot/AlonaBot/sdk/adapter"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	msg "github.com/AlonaBot/AlonaBot/sdk/message"
	telegram "github.com/AlonaBot/alonabot-adapter-telegram"
	"github.com/AlonaBot/alonabot-adapter-telegram/internal/outbound"
	"github.com/AlonaBot/alonabot-adapter-telegram/telegramtest"
)

// sendTestCore 持有出站媒体字节，按平台上传过程记录分块读取次数。
type sendTestCore struct {
	*recordingCore
	media map[string][]byte
	reads int
}

// ReadMedia 按偏移和长度返回 fixture 字节，验证 Adapter 遵守 1 MiB 分块契约。
func (c *sendTestCore) ReadMedia(_ context.Context, token string, offset uint64, length uint32) ([]byte, uint64, bool, error) {
	c.reads++
	content, ok := c.media[token]
	if !ok {
		return nil, 0, false, fmt.Errorf("unknown media token %q", token)
	}
	if length > 1<<20 {
		return nil, 0, false, fmt.Errorf("read length exceeds 1 MiB: %d", length)
	}
	end := min(offset+uint64(length), uint64(len(content)))
	return content[offset:end], end, end == uint64(len(content)), nil
}

// TestSendPlan 验证真实实例的物理发送顺序、媒体上传、部分回执和预检零副作用。
func TestSendPlan(t *testing.T) {
	text := msg.Text
	image := func(token string) msg.Segment { return msg.Image(msg.MediaSource{MediaRef: token}) }
	chain := func() msg.Chain {
		return msg.Chain{
			msg.Quote(msg.Ref("send-instance:group:-123", "42")),
			text("before"), image("photo-a"), image("photo-b"), text("after"),
			msg.File(msg.MediaSource{MediaRef: "document"}, "example.bin"),
			msg.Buttons([]msg.Button{{Label: "Open", CoreToken: "core-token"}}),
		}
	}
	for _, scenario := range []string{"accepted", "second rejected", "first unknown", "long text", "forward", "missing button token", "invalid entity range"} {
		t.Run(scenario, func(t *testing.T) {
			// 1. 每个场景启动独立实例与媒体源，注入单一平台或预检故障。
			server := telegramtest.NewServer(t, "send-test-secret")
			core := &sendTestCore{recordingCore: newRecordingCore(), media: map[string][]byte{"photo-a": bytes.Repeat([]byte{0, 1, 255}, 400000), "photo-b": []byte("second photo"), "document": []byte("document bytes")}}
			config, err := json.Marshal(map[string]string{"token": "send-test-secret", "api_mode": "self_hosted", "api_base_url": server.URL()})
			if err != nil {
				t.Fatal(err)
			}
			running, err := telegram.New().Start(adapter.NewContext(context.Background(), adapter.StartRequest{InstanceID: "send-instance", ConfigJSON: config}, core))
			if err != nil {
				t.Fatal(err)
			}
			registerStop(t, running)
			message := chain()
			expectedCode := errcode.InvalidArgument
			switch scenario {
			case "second rejected":
				server.FailMethod("sendMediaGroup", 1, 400, "bad media")
			case "first unknown":
				server.Drop("sendMessage", 1)
			case "long text":
				message = append(message, text(strings.Repeat("a", 4097)))
			case "forward":
				message = append(message, msg.ForwardSegment{})
				expectedCode = errcode.Unsupported
			case "missing button token":
				message[6].(msg.ButtonsSegment).Rows[0][0].CoreToken = ""
			case "invalid entity range":
				segment := msg.TextSegment{Text: "bad", Entities: []msg.TextEntity{{Type: msg.EntityBold, LengthUTF16: 4}}}
				message = append(message, segment)
			}

			// 2. 经实例发送完整链，读取实际 Bot API 请求与部分回执。
			target := msg.SID("send-instance", msg.ChatGroup, "-123", "")
			result, safe := running.Send(context.Background(), target, message)
			requests := server.Requests()
			if result == nil || result.Session != target {
				t.Fatalf("result target: %v", result)
			}

			// 3. 预检错误须零副作用；发送故障须保留已尝试与未尝试步骤。
			if scenario != "accepted" && scenario != "second rejected" && scenario != "first unknown" {
				if safe == nil || safe.Code != expectedCode || result.Status != msg.SendRejected || len(result.PartResults) != 0 || len(requests) != 0 || core.reads != 0 {
					t.Fatalf("preflight: %v %v requests=%d reads=%d", result, safe, len(requests), core.reads)
				}
				return
			}
			if len(result.PartResults) != 4 {
				t.Fatalf("parts: %v", result)
			}
			indexes := [][]uint32{{0, 1}, {2, 3}, {4}, {5, 6}}
			for index, part := range result.PartResults {
				if part.PartIndex != uint32(index) || !reflect.DeepEqual(part.SegmentIndexes, indexes[index]) {
					t.Fatalf("part indexes: %v", part)
				}
			}
			switch scenario {
			case "accepted":
				var names []string
				limit := &msg.TextLimit{Max: outbound.MaxTextUTF16, Unit: msg.TextUTF16CodeUnits}
				for _, capability := range result.CapabilitiesUsed {
					if capability.Version != 1 || !capability.Supported {
						t.Fatalf("used capability: %v", capability)
					}
					if capability.Name == "message.send" && !reflect.DeepEqual(capability.TextLimit, limit) {
						t.Fatalf("receipt limit: %v", capability.TextLimit)
					}
					names = append(names, capability.Name)
				}
				slices.Sort(names)
				if !reflect.DeepEqual(names, []string{"message.album", "message.buttons", "message.reference", "message.send"}) {
					t.Fatalf("used capabilities: %v", names)
				}
				descriptor, err := adapter.Bind(telegram.New()).Freeze()
				if err != nil {
					t.Fatal(err)
				}
				var supported []string
				for _, capability := range descriptor.Capabilities {
					if !capability.Supported || capability.Version != 1 {
						t.Fatalf("declared capability: %v", capability)
					}
					if capability.Name == "message.send" && !reflect.DeepEqual(capability.TextLimit, limit) {
						t.Fatalf("send limit: %v", capability.TextLimit)
					}
					supported = append(supported, capability.Name)
				}
				if !slices.Equal(supported, []string{
					"commands.sync", "media.read", "message.buttons", "message.delete", "message.edit",
					"message.file", "message.image", "message.markdown", "message.mention",
					"message.reference", "message.send", "message.text", "message.video", "message.voice",
				}) {
					t.Fatalf("declared capabilities: %v", supported)
				}
				if safe != nil || result.Status != msg.SendAccepted || !reflect.DeepEqual(result.PlatformMessageIDs, []string{"1", "2", "3", "4", "5"}) || result.PrimaryPlatformMessageID != "1" {
					t.Fatalf("accepted: %v %v", result, safe)
				}
				methods := []string{"sendMessage", "sendMediaGroup", "sendMessage", "sendDocument"}
				if len(requests) != len(methods) {
					t.Fatalf("requests: %v", requests)
				}
				for index, request := range requests {
					if request.Method != methods[index] || result.PartResults[index].Status != msg.PartAccepted {
						t.Fatalf("operation %d: %v", index, request)
					}
				}
				if requests[0].Params["reply_parameters"].(map[string]any)["message_id"] != float64(42) {
					t.Fatal("reference missing")
				}
				for _, request := range requests[1:] {
					if request.Params["reply_parameters"] != nil {
						t.Fatal("reference repeated")
					}
				}
				if len(requests[1].Params["media"].([]any)) != 2 || !bytes.Equal(requests[1].Files["media_2"], core.media["photo-a"]) || !bytes.Equal(requests[1].Files["media_3"], core.media["photo-b"]) || !bytes.Equal(requests[3].Files["media_5"], core.media["document"]) || core.reads != 4 {
					t.Fatal("multipart bytes or chunking mismatch")
				}
				keyboard := requests[3].Params["reply_markup"].(map[string]any)["inline_keyboard"].([]any)
				if keyboard[0].([]any)[0].(map[string]any)["callback_data"] != "core-token" {
					t.Fatal("button token missing")
				}
				for index, want := range [][]string{{"1"}, {"2", "3"}, {"4"}, {"5"}} {
					if !reflect.DeepEqual(result.PartResults[index].PlatformMessageIDs, want) {
						t.Fatalf("part IDs: %v", result.PartResults[index])
					}
				}
			case "second rejected":
				if safe == nil || safe.Code != errcode.InvalidArgument || result.Status != msg.SendPartial || len(requests) != 2 || !reflect.DeepEqual(result.PlatformMessageIDs, []string{"1"}) {
					t.Fatalf("partial: %v %v", result, safe)
				}
				for index, want := range []msg.PartStatus{msg.PartAccepted, msg.PartRejected, msg.PartNotAttempted, msg.PartNotAttempted} {
					if result.PartResults[index].Status != want {
						t.Fatalf("part status: %v", result.PartResults[index])
					}
				}
				if !reflect.DeepEqual(result.PartResults[1].Error, safe) {
					t.Fatal("part error lost")
				}
			case "first unknown":
				if safe == nil || result.Status != msg.SendUnknown || len(requests) != 1 || core.reads != 0 || len(result.PlatformMessageIDs) != 0 || result.PartResults[0].Status != msg.PartUnknown {
					t.Fatalf("unknown: %v %v", result, safe)
				}
				for _, part := range result.PartResults[1:] {
					if part.Status != msg.PartNotAttempted {
						t.Fatalf("unexpected attempt: %v", part)
					}
				}
			}
		})
	}
}

// TestSplitPhotoAlbum 验证同一话题内的续组都引用首张，保留原引用和图片顺序。
func TestSplitPhotoAlbum(t *testing.T) {
	server := telegramtest.NewServer(t, "album")
	config, err := json.Marshal(map[string]string{"token": "album", "api_mode": "self_hosted", "api_base_url": server.URL()})
	if err != nil {
		t.Fatal(err)
	}
	running, err := telegram.New().Start(adapter.NewContext(t.Context(), adapter.StartRequest{InstanceID: "bot", ConfigJSON: config}, newRecordingCore()))
	if err != nil {
		t.Fatal(err)
	}
	registerStop(t, running)
	const to = "bot:group:-123#5"
	chain := msg.Chain{msg.Quote(msg.Ref(to, "42"))}
	for i := range 21 {
		chain = append(chain, msg.ImageURL(fmt.Sprintf("https://example.com/%d.jpg", i)))
	}
	result, safe := running.Send(t.Context(), to, chain)
	requests := server.Requests()
	if safe != nil || len(result.PlatformMessageIDs) != 21 || len(requests) != 3 {
		t.Fatalf("send: %+v %v, %d requests", result, safe, len(requests))
	}
	photo := 0
	for i, size := range []int{10, 9, 2} {
		params := requests[i].Params
		media, _ := params["media"].([]any)
		if len(media) != size || params["message_thread_id"] != float64(5) || !reflect.DeepEqual(params["reply_parameters"], map[string]any{"message_id": []float64{42, 1, 1}[i]}) {
			t.Fatalf("group %d: %v", i, params)
		}
		for _, item := range media {
			image := item.(map[string]any)
			if image["media"] != fmt.Sprintf("https://example.com/%d.jpg", photo) || image["caption"] != nil {
				t.Fatalf("photo %d: %v", photo, image)
			}
			photo++
		}
	}
}
