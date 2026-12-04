// app_test.go —— 绑定层端到端闭环：引擎启动 → 真实流量 → 索引落盘 → 详情/导出 → 归档。
package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"netpocket/internal/capturetypes"
	"netpocket/internal/proxyengine"
	"netpocket/internal/storage"
)

// eventSink 收集引擎推送的事件，模拟前端订阅。
type eventSink struct {
	mu     sync.Mutex
	events map[string][]any
}

func newEventSink() *eventSink { return &eventSink{events: map[string][]any{}} }

func (s *eventSink) record(event string, payload any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events[event] = append(s.events[event], payload)
}

func (s *eventSink) first(event string) any {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.events[event]) == 0 {
		return nil
	}
	return s.events[event][0]
}

func (s *eventSink) count(event string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.events[event])
}

// TestCaptureEndToEnd 走真实代理流量验证「启动 → 采集 → 落盘 → 详情 → 导出 → 归档」全链路。
func TestCaptureEndToEnd(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"pong":true}`))
	}))
	defer upstream.Close()

	root := t.TempDir()
	app := NewApp(root, false, proxyengine.NewEngine())
	app.ctx = context.Background()

	sink := newEventSink()
	app.httpEngine.SetEventEmitter(sink.record)
	app.nicEngine.SetEventEmitter(sink.record)
	app.httpEngine.SetRootDir(root)

	// 1. 启动 HTTP 引擎：应惰性建会话
	cfg := capturetypes.ProxyConfig{ListenHost: "127.0.0.1", ListenPort: 18095}
	if res := app.StartHttpEngine(cfg); !res.OK {
		t.Fatalf("StartHttpEngine 失败: %+v", res.Error)
	}
	defer func() { _ = app.EndRecording() }()

	sid := app.GetActiveSessionID().Data
	if sid == "" {
		t.Fatal("启动引擎后活跃会话 ID 为空")
	}

	// 2. 经代理产生真实流量（转发流不得被采集破坏）
	proxyURL, _ := url.Parse("http://127.0.0.1:18095")
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)}, Timeout: 5 * time.Second}
	resp, err := client.Get(upstream.URL + "/ping")
	if err != nil {
		t.Fatalf("经代理请求失败: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(body) != `{"pong":true}` {
		t.Fatalf("代理转发正文被破坏: %q", body)
	}

	// 3. 等 http:record 推送（节流 200ms）
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && sink.count("http:record") == 0 {
		time.Sleep(50 * time.Millisecond)
	}
	if sink.count("http:record") == 0 {
		t.Fatal("未收到 http:record 事件推送")
	}

	// 4. 推送载荷必须能反序列化成 HttpRecord（JSON 契约）
	var pushed capturetypes.HttpRecord
	raw, _ := json.Marshal(sink.first("http:record"))
	if err := json.Unmarshal(raw, &pushed); err != nil {
		t.Fatalf("http:record 载荷解析失败: %v", err)
	}
	if pushed.ID == "" || pushed.StatusCode != 200 || pushed.Host == "" {
		t.Fatalf("推送记录字段不完整: %+v", pushed)
	}
	if pushed.ResponseBody != "" {
		t.Fatal("列表推送不应携带正文（内存纪律）")
	}

	// 5. 引擎运行中索引即应落盘（验证周期 flush）
	var recs []capturetypes.HttpRecord
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		res := app.LoadHttpIndex(sid)
		if res.OK && len(res.Data) > 0 {
			recs = res.Data
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if len(recs) == 0 {
		t.Fatal("引擎运行期间索引未落盘")
	}

	// 6. 详情按需读回正文
	detail := app.GetHttpDetail(sid, recs[0].ID)
	if !detail.OK {
		t.Fatalf("GetHttpDetail 失败: %+v", detail.Error)
	}
	if detail.Data.ResponseBody != `{"pong":true}` {
		t.Fatalf("详情正文不对: %q", detail.Data.ResponseBody)
	}

	// 7. 导出 HAR（前端传当前筛选 ID）
	exp := app.ExportSession(sid, "har", []string{recs[0].ID})
	if !exp.OK {
		t.Fatalf("ExportSession(har) 失败: %+v", exp.Error)
	}
	if exp.Data.Count != 1 {
		t.Fatalf("HAR 导出条数 = %d, want 1", exp.Data.Count)
	}

	// 8. 结束录制：归档会话、清空活跃态
	if res := app.EndRecording(); !res.OK {
		t.Fatalf("EndRecording 失败: %+v", res.Error)
	}
	if app.GetActiveSessionID().Data != "" {
		t.Fatal("结束录制后活跃会话未清空")
	}
	sessions, err := storage.ListSessions(root)
	if err != nil || len(sessions) != 1 {
		t.Fatalf("会话列表异常: %v (n=%d)", err, len(sessions))
	}
	if sessions[0].Status != "archived" {
		t.Fatalf("会话状态 = %s, want archived", sessions[0].Status)
	}
	if sessions[0].HTTPCount != 1 {
		t.Fatalf("meta.httpCount = %d, want 1", sessions[0].HTTPCount)
	}
}

// TestEnvChecksExposeNpcap 环境自检必须暴露 Npcap 项（前端据此显示「一键安装」）。
func TestEnvChecksExposeNpcap(t *testing.T) {
	app := NewApp(t.TempDir(), false, proxyengine.NewEngine())
	res := app.GetEnvChecks()
	if !res.OK {
		t.Fatalf("GetEnvChecks 失败: %+v", res.Error)
	}
	var found bool
	for _, it := range res.Data {
		if it.ID == "env-npcap" {
			found = true
			if it.Category != "driver" {
				t.Fatalf("env-npcap category = %q, want driver", it.Category)
			}
		}
		if it.ID == "env-cgo" {
			t.Fatal("Windows 动态加载 wpcap.dll，不应再有 env-cgo 自检项")
		}
	}
	if !found {
		t.Fatal("环境自检缺少 env-npcap")
	}
}

// TestConfigSavedOnFreshRoot 回归：全新安装（会话根目录尚不存在）保存配置必须成功。
func TestConfigSavedOnFreshRoot(t *testing.T) {
	root := t.TempDir() + "/sessions"
	app := NewApp(root, false, proxyengine.NewEngine())
	res := app.SaveProxyConfig(capturetypes.ProxyConfig{ListenHost: "127.0.0.1", ListenPort: 9999})
	if !res.OK {
		t.Fatalf("首次保存代理配置失败: %+v", res.Error)
	}
	got := app.GetProxyConfig()
	if !got.OK || got.Data.ListenPort != 9999 {
		t.Fatalf("配置回读不一致: %+v", got)
	}
}
