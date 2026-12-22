package inbound

import (
	"encoding/json"
	"fmt"
	msg "github.com/AlonaBot/AlonaBot/sdk/message"
	"reflect"
	"testing"
)

// TestIncomingMappings 固定 voice/audio/video_note/sticker 的平台映射与 chat_title 来源。
func TestIncomingMappings(t *testing.T) {
	n := Normalizer{InstanceID: "test", AccountID: "1"}
	for _, test := range []struct {
		field string
		want  any
	}{
		{`"voice":{"file_id":"v","duration":3}`, msg.VoiceSegment{}},
		{`"audio":{"file_id":"a","mime_type":"audio/mpeg"}`, msg.FileSegment{}},
		{`"animation":{"file_id":"a"}`, msg.VideoSegment{}},
		{`"video_note":{"file_id":"n"}`, msg.VideoSegment{}},
		{`"sticker":{"file_id":"s","is_animated":false,"is_video":false}`, msg.ImageSegment{}},
		{`"sticker":{"file_id":"s","is_animated":true}`, nil},
		{`"sticker":{"file_id":"s","is_video":true}`, nil},
	} {
		raw := json.RawMessage(`{"update_id":1,"message":{"message_id":1,"chat":{"id":9,"type":"private","first_name":"First","last_name":"Last"},` + test.field + `}}`)
		events, err := n.Normalize(raw)
		if err != nil || len(events) != 1 {
			t.Fatalf("normalize=%v %v", events, err)
		}
		e := events[0]
		if e.ChatTitle != "First Last" {
			t.Fatalf("title=%q", e.ChatTitle)
		}
		chain := e.Message.Chain
		if test.want == nil {
			if len(chain) != 0 {
				t.Fatalf("unmapped sticker=%+v", chain)
			}
			continue
		}
		if len(chain) != 1 || reflect.TypeOf(chain[0]) != reflect.TypeOf(test.want) {
			t.Fatalf("chain=%+v", chain)
		}
	}
}

// TestServiceEvents 保持服务过滤先于内容映射、成员去重、迁移单侧及事件 JSON 字段契约。
func TestServiceEvents(t *testing.T) {
	n := Normalizer{InstanceID: "test", AccountID: "1"}
	for _, test := range []struct{ field, payload, event, expected string }{
		{"forum_topic_created", `{"name":"Topic","icon_color":123}`, "telegram.forum_topic_created", `{"name":"Topic","icon_color":123}`},
		{"forum_topic_edited", `{"icon_custom_emoji_id":""}`, "telegram.forum_topic_edited", `{"icon_custom_emoji_id":""}`},
		{"forum_topic_closed", `{}`, "telegram.forum_topic_closed", `{}`},
		{"forum_topic_reopened", `{}`, "telegram.forum_topic_reopened", `{}`},
		{"pinned_message", `{"message_id":42}`, "telegram.message_pinned", `{"message_id":"42"}`},
		{"new_chat_title", `"New title"`, "telegram.chat_title_changed", `{"new_chat_title":"New title"}`},
		{"migrate_from_chat_id", `-8`, "telegram.chat_migrated", `{"migrate_from_chat_id":"-8"}`},
		{"migrate_to_chat_id", `-100`, "", ""}, {"new_chat_members", `[{"id":7}]`, "", ""}, {"left_chat_member", `{"id":7}`, "", ""},
		{"location", `{"latitude":1,"longitude":2}`, "message.created", ""}, {"poll", `{"id":"p"}`, "message.created", ""},
	} {
		raw := json.RawMessage(fmt.Sprintf(`{"update_id":1,"message":{"message_id":1,"chat":{"id":-9,"type":"supergroup","title":"Group"},"message_thread_id":77,"is_topic_message":true,"text":"skip malformed entities","entities":[{"type":"bold","offset":999,"length":1}],%q:%s}}`, test.field, test.payload))
		if test.event == "message.created" {
			raw = json.RawMessage(fmt.Sprintf(`{"update_id":1,"message":{"message_id":1,"chat":{"id":-9,"type":"supergroup","title":"Group"},"message_thread_id":77,"is_topic_message":true,%q:%s}}`, test.field, test.payload))
		}
		events, err := n.Normalize(raw)
		if err != nil {
			t.Fatal(err)
		}
		if test.event == "" {
			if len(events) != 0 {
				t.Fatalf("service leaked: %s", test.field)
			}
			continue
		}
		if len(events) != 1 || events[0].Type != test.event || events[0].ChatTitle != "Group" || events[0].Session != "test:group:-9#77" {
			t.Fatalf("event=%+v", events)
		}
		if test.expected != "" {
			p := events[0].Payload.(*msg.AdapterEventPayload)
			if p.Version != 1 || p.PayloadJSON != test.expected || events[0].Message != nil {
				t.Fatalf("payload=%+v", p)
			}
		} else if len(events[0].Message.Chain) != 0 {
			t.Fatalf("ordinary unmapped content=%+v", events[0].Message.Chain)
		}
	}
	// 官方列表中的其余服务字段都必须跳过，内容映射前的错误实体也不影响游标。
	mapped := map[string]bool{"forum_topic_created": true, "forum_topic_edited": true, "forum_topic_closed": true, "forum_topic_reopened": true, "pinned_message": true, "new_chat_title": true, "migrate_from_chat_id": true}
	for _, field := range serviceFieldNames {
		if mapped[field] {
			continue
		}
		raw := json.RawMessage(fmt.Sprintf(`{"update_id":1,"message":{"message_id":1,"chat":{"id":-9,"type":"group"},%q:{}}}`, field))
		events, err := n.Normalize(raw)
		if err != nil || len(events) != 0 {
			t.Fatalf("service %s=%+v %v", field, events, err)
		}
	}
}
