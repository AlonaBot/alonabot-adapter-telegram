package instance

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	platform "github.com/AlonaBot/AlonaBot/sdk/action"
	"github.com/AlonaBot/AlonaBot/sdk/adapter"
	"github.com/AlonaBot/AlonaBot/sdk/component"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	"github.com/AlonaBot/alonabot-adapter-telegram/action"
	"github.com/AlonaBot/alonabot-adapter-telegram/telegramtest"
)

// recordingCore 记录轮次重建时提交的完整游标。
type recordingCore struct {
	adapter.Core
	mu      sync.Mutex
	offsets []int64
	cursors []cursor
	saved   chan struct{}
	onSave  func(cursor)
}

// ReportConnection 忽略连接状态，由接收结果判断是否恢复。
func (c *recordingCore) ReportConnection(context.Context, *errcode.Error) error { return nil }

// SaveCursor 记录持久化内容后通知等待中的测试。
func (c *recordingCore) SaveCursor(_ context.Context, raw []byte) error {
	var next cursor
	if err := json.Unmarshal(raw, &next); err != nil {
		return err
	}
	c.mu.Lock()
	c.offsets = append(c.offsets, next.Offset)
	c.cursors = append(c.cursors, next)
	c.mu.Unlock()
	if c.onSave != nil {
		c.onSave(next)
	}
	c.saved <- struct{}{}
	return nil
}

func startRequest(t *testing.T, server *telegramtest.Server) adapter.StartRequest {
	t.Helper()
	raw, err := json.Marshal(map[string]string{"token": "local-secret-token", "api_mode": "self_hosted", "api_base_url": server.URL()})
	if err != nil {
		t.Fatal(err)
	}
	return adapter.StartRequest{InstanceID: "test-instance", ConfigJSON: raw}
}

func waitSaved(t *testing.T, channel <-chan struct{}) {
	t.Helper()
	// 保存通知与超时竞争，避免接收循环故障让测试永久等待。
	select {
	case <-channel:
	case <-time.After(5 * time.Second):
		t.Fatal("receive did not finish")
	}
}

func awaitCondition(t *testing.T, ready func() bool) {
	t.Helper()
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	for !ready() {
		// 定时重查异步状态，同时给等待设置测试期限。
		select {
		case <-deadline.C:
			t.Fatal("condition was not reached")
		case <-tick.C:
		}
	}
}

func registerStop(t *testing.T, running adapter.Instance) {
	t.Helper()
	t.Cleanup(func() {
		if err := running.Stop(context.Background()); err != nil {
			t.Error(err)
		}
	})
}

// TestRoundRebuild 验证长时间无新交付后先保存新轮次，再使用零 offset 拉取。
func TestRoundRebuild(t *testing.T) {
	server := telegramtest.NewServer(t, "local-secret-token")
	server.Push(json.RawMessage(`{"update_id":100,"callback_query":{}}`))
	old := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var clock atomic.Int64
	clock.Store(old.UnixMilli())
	a := New(component.Metadata{})
	a.now = func() time.Time { return time.UnixMilli(clock.Load()) }
	core := &recordingCore{saved: make(chan struct{}, 16)}
	core.onSave = func(c cursor) {
		if c.Offset == 101 {
			clock.Store(old.Add(receiveRoundDuration).UnixMilli())
		}
	}
	request := startRequest(t, server)
	request.Cursor = []byte(`{"offset":100,"round_start_unix_ms":1767225600000,"last_accepted_unix_ms":0}`)
	instance, err := a.Start(adapter.NewContext(context.Background(), request, core))
	if err != nil {
		t.Fatal(err)
	}
	registerStop(t, instance)
	for range 2 {
		waitSaved(t, core.saved)
	}
	awaitCondition(t, func() bool { return len(server.Offsets()) >= 2 })
	if err := instance.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	core.mu.Lock()
	defer core.mu.Unlock()
	if len(core.offsets) < 2 || core.offsets[0] != 101 || core.offsets[1] != 0 || core.cursors[1].RoundStartUnixMS != old.Add(receiveRoundDuration).UnixMilli() || core.cursors[1].LastAcceptedUnixMS != 0 {
		t.Fatalf("round cursors: %v", core.offsets)
	}
	offsets := server.Offsets()
	if len(offsets) < 2 || offsets[0] != 100 || offsets[1] != 0 {
		t.Fatalf("round offsets: %v", offsets)
	}
}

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

// TestMemberActionInvalidatesCache 验证成员管理成功会作废接收循环的管理员权限缓存。
func TestMemberActionInvalidatesCache(t *testing.T) {
	server := telegramtest.NewServer(t, "local-secret-token")
	running := startCompletion(t, server, &recordingCore{saved: make(chan struct{}, 16)})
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
