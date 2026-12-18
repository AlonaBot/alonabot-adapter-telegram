package telegram

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	platform "github.com/AlonaBot/AlonaBot/sdk/action"
	"github.com/AlonaBot/AlonaBot/sdk/adapter"
	"github.com/AlonaBot/AlonaBot/sdk/component"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	msg "github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/alonabot-adapter-telegram/action"
	"github.com/AlonaBot/alonabot-adapter-telegram/telegramtest"
)

// startCompletion 启动真实实例并登记停止清理，供 Bot API 主路径验收共用。
func startCompletion(t *testing.T, server *telegramtest.Server, core adapter.Core) *instance {
	t.Helper()
	running, err := New(component.Metadata{}).Start(adapter.NewContext(t.Context(), startRequest(t, server), core))
	if err != nil {
		t.Fatal(err)
	}
	registerStop(t, running)
	return running
}

// TestMediaSources 固定外部 Bot API 的来源映射、相册边界、URL 按钮和完整预检契约。
func TestMediaSources(t *testing.T) {
	server := telegramtest.NewServer(t, "local-secret-token")
	core := &sendTestCore{recordingCore: newRecordingCore(), media: map[string][]byte{"gif": []byte("GIF89a-media"), "document": []byte("document")}}
	running := startCompletion(t, server, core)
	source := func(id string) msg.MediaSource { return msg.MediaSource{PlatformFile: id} }
	inline := func(data string) msg.MediaSource {
		return msg.MediaSource{InlineBase64: base64.StdEncoding.EncodeToString([]byte(data))}
	}
	chain := msg.Chain{
		msg.Image(source("photo-a")), msg.Image(source("photo-b")),
		msg.Image(msg.MediaSource{MediaRef: "gif", MIME: "image/gif"}),
		msg.VoiceSegment{Source: inline("voice"), Caption: "caption", Duration: 2 * time.Second},
		msg.File(inline("document"), "file.txt"), msg.Image(inline("GIF89a-inline")),
		msg.Image(msg.MediaSource{HTTPSURL: "https://example.test/image.gif", MIME: "image/gif"}),
		msg.Image(source("photo-c")), msg.Text("last"),
		msg.Buttons([]msg.Button{msg.URLButton("Open", "https://example.test"), {Label: "Callback", CoreToken: "core-token"}}),
	}
	result, safe := running.Send(t.Context(), "test-instance:private:9", chain)
	if safe != nil || result.Status != msg.SendAccepted {
		t.Fatalf("send: %+v %v", result, safe)
	}
	requests := server.Requests()
	want := []string{"sendMediaGroup", "sendAnimation", "sendVoice", "sendDocument", "sendAnimation", "sendMediaGroup", "sendMessage"}
	if len(requests) != len(want) {
		t.Fatalf("requests=%+v", requests)
	}
	for n, name := range want {
		if requests[n].Method != name {
			t.Fatalf("method %d=%s want %s", n, requests[n].Method, name)
		}
	}
	if !bytes.Equal(requests[1].Files["media_2"], core.media["gif"]) || string(requests[2].Files["media_3"]) != "voice" || requests[2].Params["duration"] != "2" {
		t.Fatalf("uploads=%+v", requests)
	}
	for _, upload := range []struct {
		request int
		field   string
		want    telegramtest.FileMetadata
	}{
		{1, "media_2", telegramtest.FileMetadata{Filename: "media_2.gif", ContentType: "image/gif"}},
		{2, "media_3", telegramtest.FileMetadata{Filename: "media_3", ContentType: "application/octet-stream"}},
		{3, "media_4", telegramtest.FileMetadata{Filename: "file.txt", ContentType: "application/octet-stream"}},
		{4, "media_5", telegramtest.FileMetadata{Filename: "media_5.gif", ContentType: "image/gif"}},
	} {
		if got := requests[upload.request].FileMetadata[upload.field]; got != upload.want {
			t.Fatalf("%s metadata=%+v want=%+v", upload.field, got, upload.want)
		}
	}
	media := requests[5].Params["media"].([]any)
	if media[0].(map[string]any)["media"] != "https://example.test/image.gif" {
		t.Fatal("https URL was changed")
	}
	buttons := requests[6].Params["reply_markup"].(map[string]any)["inline_keyboard"].([]any)[0].([]any)
	if buttons[0].(map[string]any)["url"] != "https://example.test" || buttons[0].(map[string]any)["callback_data"] != nil || buttons[1].(map[string]any)["callback_data"] != "core-token" {
		t.Fatalf("buttons=%+v", buttons)
	}
	before := len(requests)
	_, safe = running.Send(t.Context(), "test-instance:private:9", msg.Chain{msg.Text("before"), msg.Image(msg.MediaSource{InlineBase64: "invalid!"})})
	if safe == nil || len(server.Requests()) != before {
		t.Fatal("invalid later source caused a partial send")
	}
	filename := `报告"2026".txt`
	_, safe = running.Send(t.Context(), "test-instance:private:9", msg.Chain{msg.File(msg.MediaSource{MediaRef: "document", MIME: "text/plain"}, filename)})
	if safe != nil {
		t.Fatal(safe)
	}
	if got := server.Requests()[before].FileMetadata["media_0"]; got.Filename != filename || got.ContentType != "text/plain" {
		t.Fatalf("named file metadata=%+v", got)
	}
}

// interruptedMediaCore 在第二块读取失败，或在首块等待取消，以覆盖上传退出交接。
type interruptedMediaCore struct {
	*recordingCore
	entered chan struct{}
	failure error
}

// ReadMedia 用 entered 通知测试已开始取件，等待取消或返回预设分块故障。
const fixtureMediaChunk = 1 << 20 // Core 媒体读取单块上限。

func (c *interruptedMediaCore) ReadMedia(ctx context.Context, _ string, offset uint64, _ uint32) ([]byte, uint64, bool, error) {
	if c.entered != nil {
		close(c.entered) // 当前场景只读取这一文件，通知测试可以取消上传。
		<-ctx.Done()
		return nil, offset, false, ctx.Err()
	}
	if offset > 0 {
		return nil, offset, false, c.failure
	}
	return bytes.Repeat([]byte("x"), fixtureMediaChunk), fixtureMediaChunk, false, nil
}

// TestStreamingFailure 保留读取原因和取消，后续物理操作停在未尝试状态。
func TestStreamingFailure(t *testing.T) {
	for _, cancelRead := range []bool{false, true} {
		t.Run(fmt.Sprint(cancelRead), func(t *testing.T) {
			server := telegramtest.NewServer(t, "local-secret-token")
			core := &interruptedMediaCore{recordingCore: newRecordingCore(), failure: errcode.PermissionDenied.New("media lease read failed")}
			if cancelRead {
				core.entered = make(chan struct{})
			}
			running := startCompletion(t, server, core)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if cancelRead {
				go func() { <-core.entered; cancel() }() // 确认进入取件后再取消，覆盖 pipe 退出路径。
			}
			result, safe := running.Send(ctx, "test-instance:private:9", msg.Chain{msg.Image(msg.MediaSource{MediaRef: "token"}), msg.Text("after")})
			if safe == nil || result.Status == msg.SendAccepted || len(result.PartResults) != 2 || result.PartResults[1].Status != msg.PartNotAttempted {
				t.Fatalf("result=%+v error=%v", result, safe)
			}
			if !cancelRead && (!strings.Contains(safe.Message, "media lease read failed") || safe.Code != errcode.PermissionDenied) {
				t.Fatalf("read error lost: %v", safe)
			}
			if cancelRead && !strings.Contains(safe.Message, "context canceled") {
				t.Fatalf("cancel error lost: %v", safe)
			}
		})
	}
}

// TestDeleteBatches 覆盖 100/101 边界、同聊顺序和明确失败/未知结果后的停发。
func TestDeleteBatches(t *testing.T) {
	for _, scenario := range []struct {
		count   int
		failure string
	}{{100, ""}, {101, ""}, {201, "rejected"}, {201, "unknown"}} {
		t.Run(fmt.Sprintf("%d-%s", scenario.count, scenario.failure), func(t *testing.T) {
			server := telegramtest.NewServer(t, "local-secret-token")
			running := startCompletion(t, server, newRecordingCore())
			if scenario.failure == "rejected" {
				server.FailMethod("deleteMessages", 2, 403, "delete denied")
			}
			if scenario.failure == "unknown" {
				server.Drop("deleteMessages", 2)
			}
			ids := make([]string, scenario.count)
			for n := range ids {
				ids[n] = strconv.Itoa(n + 1)
			}
			result, safe := running.Delete(t.Context(), "test-instance:group:-9#77", ids)
			if (safe != nil) != (scenario.failure != "") || len(result.Items) != len(ids) {
				t.Fatalf("delete=%+v %v", result, safe)
			}
			requests := server.Requests()
			wantRequests := (len(ids) + 99) / 100
			if scenario.failure != "" {
				wantRequests = 2
			}
			if len(requests) != wantRequests {
				t.Fatalf("requests=%d want=%d", len(requests), wantRequests)
			}
			for n, r := range requests {
				batch := r.Params["message_ids"].([]any)
				if len(batch) > 100 || r.Params["message_thread_id"] != nil || r.Params["chat_id"] != float64(-9) || batch[0] != float64(n*100+1) {
					t.Fatalf("batch=%+v", r)
				}
			}
			for n, item := range result.Items {
				want := msg.PartAccepted
				if scenario.failure != "" && n >= 100 {
					want = msg.PartRejected
					if scenario.failure == "unknown" {
						want = msg.PartUnknown
					}
					if n >= 200 {
						want = msg.PartNotAttempted
					}
				}
				if item.PlatformMessageID != ids[n] || item.Status != want {
					t.Fatalf("item=%+v want=%v", item, want)
				}
			}
			before := len(requests)
			_, safe = running.Delete(t.Context(), "test-instance:group:-9", []string{"1", "bad"})
			if safe == nil || len(server.Requests()) != before {
				t.Fatal("invalid delete was attempted")
			}
		})
	}
}

type dispatchAction func(to, name string, version uint32, params any) (json.RawMessage, error)

// bindTestActions 将冻结注册表的动作分发绑定到已启动的 Telegram 实例。
func bindTestActions(t *testing.T, running *instance) dispatchAction {
	t.Helper()
	binding := adapter.Bind(New(component.Metadata{}))
	if _, err := binding.Freeze(); err != nil {
		t.Fatal(err)
	}
	return func(to, name string, version uint32, params any) (json.RawMessage, error) {
		raw, err := json.Marshal(params)
		if err != nil {
			return nil, err
		}
		result, safe := binding.Action(running, t.Context(), to, name, version, raw)
		if safe != nil {
			return result, safe
		}
		return result, nil
	}
}

// invokeTestAction 按动作定义解码实例返回的结果，保留部分成功时的平台错误。
func invokeTestAction[P, R any](dispatch dispatchAction, to string, def platform.ChatDefinition[P, R], params P) (R, error) {
	d := def.Declaration()
	raw, err := dispatch(to, d.Name(), d.Version(), params)
	var value R
	if len(raw) > 0 {
		err = errors.Join(err, json.Unmarshal(raw, &value))
	}
	return value, err
}

// TestPlatformActions 经冻结注册表验证全部 14 个 Bot API 映射与结果原文。
func TestPlatformActions(t *testing.T) {
	server := telegramtest.NewServer(t, "local-secret-token")
	server.SetChatAdministrators(-9, 200, json.RawMessage(`{"status":"administrator","user":{"id":7,"is_bot":false,"first_name":"Admin"}}`))
	running := startCompletion(t, server, newRecordingCore())
	dispatch := bindTestActions(t, running)
	to := "test-instance:group:-9#77"
	ref := msg.Ref(to, "42")
	refTo, refID, err := msg.ParseRef(ref)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		call func() error
	}{
		{"banChatMember", func() error {
			_, err := invokeTestAction(dispatch, to, action.BanChatMemberDef, action.BanChatMemberParams{UserID: "7"})
			return err
		}},
		{"unbanChatMember", func() error {
			_, err := invokeTestAction(dispatch, to, action.UnbanChatMemberDef, action.UnbanChatMemberParams{UserID: "7"})
			return err
		}},
		{"restrictChatMember", func() error {
			_, err := invokeTestAction(dispatch, to, action.RestrictChatMemberDef, action.RestrictChatMemberParams{UserID: "7"})
			return err
		}},
		{"pinChatMessage", func() error {
			_, err := invokeTestAction(dispatch, refTo, action.PinChatMessageDef, action.PinChatMessageParams{MessageID: refID})
			return err
		}},
		{"unpinChatMessage", func() error {
			_, err := invokeTestAction(dispatch, refTo, action.UnpinChatMessageDef, action.UnpinChatMessageParams{MessageID: refID})
			return err
		}},
		{"setMessageReaction", func() error {
			_, err := invokeTestAction(dispatch, refTo, action.SetMessageReactionDef, action.SetMessageReactionParams{MessageID: refID})
			return err
		}},
		{"getChat", func() error {
			chat, err := invokeTestAction(dispatch, to, action.GetChatDef, action.Empty{})
			if chat.ID != -9 {
				t.Errorf("chat=%+v", chat)
			}
			return err
		}},
		{"getChatMember", func() error {
			member, err := invokeTestAction(dispatch, to, action.GetChatMemberDef, action.GetChatMemberParams{UserID: "7"})
			if member.User.ID != 7 {
				t.Errorf("member=%+v", member)
			}
			return err
		}},
		{"getChatMemberCount", func() error {
			count, err := invokeTestAction(dispatch, to, action.GetChatMemberCountDef, action.Empty{})
			if count != 3 {
				t.Errorf("count=%d", count)
			}
			return err
		}},
		{"getChatAdministrators", func() error {
			members, err := invokeTestAction(dispatch, to, action.GetChatAdministratorsDef, action.Empty{})
			if len(members) != 1 || members[0].User.ID != 7 {
				t.Errorf("members=%+v", members)
			}
			return err
		}},
		{"setChatTitle", func() error {
			_, err := invokeTestAction(dispatch, to, action.SetChatTitleDef, action.SetChatTitleParams{Title: "Title"})
			return err
		}},
		{"leaveChat", func() error {
			_, err := invokeTestAction(dispatch, to, action.LeaveChatDef, action.Empty{})
			return err
		}},
		{"sendChatAction", func() error {
			_, err := invokeTestAction(dispatch, to, action.SendChatActionDef, action.SendChatActionParams{Action: "typing"})
			return err
		}},
		{"sendMessageDraft", func() error {
			_, err := invokeTestAction(dispatch, "test-instance:private:9#77", action.SendMessageDraftDef, action.SendMessageDraftParams{DraftID: "123", Text: "partial", CanStop: true})
			return err
		}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if err := test.call(); err != nil {
				t.Fatal(err)
			}
			if server.Calls(test.name) != 1 {
				t.Fatalf("%s was not called", test.name)
			}
		})
	}
	requests := server.Requests()
	for _, r := range requests {
		if r.Params["message_ref"] != nil {
			t.Fatal("message handle leaked to platform")
		}
		if r.Method == "pinChatMessage" || r.Method == "unpinChatMessage" || r.Method == "setMessageReaction" {
			if r.Params["message_id"] != float64(42) || r.Params["chat_id"] != float64(-9) {
				t.Fatalf("message id=%+v", r)
			}
		}
		if r.Method == "sendChatAction" || r.Method == "sendMessageDraft" {
			if r.Params["message_thread_id"] != float64(77) {
				t.Fatalf("thread missing: %+v", r)
			}
		} else if r.Params["message_thread_id"] != nil {
			t.Fatalf("unexpected thread: %+v", r)
		}
	}
	if _, err := invokeTestAction(dispatch, to, action.UnpinChatMessageDef, action.UnpinChatMessageParams{}); err != nil {
		t.Fatal(err)
	}
	unpin := server.Requests()[len(server.Requests())-1]
	if unpin.Method != "unpinChatMessage" || unpin.Params["message_id"] != nil || unpin.Params["chat_id"] != float64(-9) {
		t.Fatalf("unpin without id = %+v", unpin)
	}
	full := json.RawMessage(`{"id":4503599627370495,"type":"private","new_platform_field":{"value":1234567890123456789}}`)
	server.SetResult("getChat", full)
	private := "test-instance:private:9"
	getChat := action.GetChatDef.Declaration()
	result, err := dispatch(private, getChat.Name(), getChat.Version(), action.Empty{})
	if err != nil || result == nil || !bytes.Equal(result, full) {
		t.Fatalf("raw result=%v %v", result, err)
	}
	chat, err := invokeTestAction(dispatch, private, action.GetChatDef, action.Empty{})
	if err != nil || chat.ID != 4503599627370495 {
		t.Fatalf("typed id=%+v %v", chat, err)
	}
	server.FailMethod("getChat", server.Calls("getChat")+1, 400, "action rejected with partial result")
	result, err = dispatch(private, getChat.Name(), getChat.Version(), action.Empty{})
	if err == nil || result == nil || !bytes.Equal(result, full) {
		t.Fatalf("partial raw result=%v %v", result, err)
	}
	server.FailMethod("getChat", server.Calls("getChat")+1, 403, "typed action rejected with partial result")
	chat, err = invokeTestAction(dispatch, private, action.GetChatDef, action.Empty{})
	if err == nil || chat.ID != 4503599627370495 {
		t.Fatalf("typed partial result=%+v %v", chat, err)
	}
	before := len(server.Requests())
	for _, test := range []struct {
		to, name string
		params   any
		code     errcode.Code
	}{
		{to, "telegram.send_message_draft", action.SendMessageDraftParams{DraftID: "1", Text: "draft"}, errcode.Unsupported},
		{"test-instance:private:9", "telegram.send_message_draft", action.SendMessageDraftParams{DraftID: "0", Text: "draft"}, errcode.InvalidArgument},
		{to, "telegram.pin_chat_message", action.PinChatMessageParams{MessageID: "bad"}, errcode.InvalidArgument},
		{to, "telegram.pin_chat_message", action.PinChatMessageParams{MessageID: "0"}, errcode.InvalidArgument},
	} {
		_, err := dispatch(test.to, test.name, 1, test.params)
		if errcode.Of(err) != test.code {
			t.Fatalf("preflight=%v", err)
		}
	}
	if len(server.Requests()) != before {
		t.Fatal("invalid action was attempted")
	}
}

// TestMemberActionInvalidatesCache 验证成员管理成功会作废接收循环的管理员权限缓存。
func TestMemberActionInvalidatesCache(t *testing.T) {
	server := telegramtest.NewServer(t, "local-secret-token")
	running := startCompletion(t, server, newRecordingCore())
	dispatch := bindTestActions(t, running)
	to := "test-instance:group:-9"
	for name, call := range map[string]func() (bool, error){
		"ban": func() (bool, error) {
			return invokeTestAction(dispatch, to, action.BanChatMemberDef, action.BanChatMemberParams{UserID: "7"})
		},
		"unban": func() (bool, error) {
			return invokeTestAction(dispatch, to, action.UnbanChatMemberDef, action.UnbanChatMemberParams{UserID: "7"})
		},
		"restrict": func() (bool, error) {
			return invokeTestAction(dispatch, to, action.RestrictChatMemberDef, action.RestrictChatMemberParams{UserID: "7"})
		},
	} {
		running.administratorsMu.Lock()
		running.administrators[-9] = administratorCache{fetchedAt: time.Now()}
		running.administratorsMu.Unlock()
		if _, err := call(); err != nil {
			t.Fatal(err)
		}
		running.administratorsMu.Lock()
		_, exists := running.administrators[-9]
		running.administratorsMu.Unlock()
		if exists {
			t.Fatalf("%s left cached permissions", name)
		}
	}
}

// TestDraftHelperCancellation 验证已取消的 context 直接结束输入状态与草稿助手。
func TestDraftHelperCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := action.Typing(ctx, "test-instance:private:9"); !errors.Is(err, context.Canceled) {
		t.Fatalf("typing=%v", err)
	}
	if _, err := action.StreamDraft(ctx, "test-instance:private:9", "1", make(chan action.DraftUpdate)); !errors.Is(err, context.Canceled) {
		t.Fatalf("draft=%v", err)
	}
}
