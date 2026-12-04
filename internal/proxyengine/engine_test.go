// engine_test.go —— proxyengine 冒烟测试：真实 HTTP 转发 + 记录采集 + 落盘闭环。
package proxyengine

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"netpocket/internal/capturetypes"
	"netpocket/internal/storage"
)

func TestProxySmoke(t *testing.T) {
	// 1. 上游测试服务器（GET /ping 返回 JSON）
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"pong":true}`))
	}))
	defer upstream.Close()

	// 2. 会话目录 + 写入器
	root := t.TempDir()
	sess, err := storage.CreateSession(root, "冒烟测试")
	if err != nil {
		t.Fatalf("创建会话失败: %v", err)
	}
	writer, err := storage.NewSessionWriter(root, sess.ID, time.Now())
	if err != nil {
		t.Fatalf("打开写入器失败: %v", err)
	}

	// 3. 引擎启动
	eng := NewEngine()
	eng.SetWriter(writer)
	eng.SetRootDir(root)

	var mu sync.Mutex
	var got []*capturetypes.HttpRecord
	eng.SetEventEmitter(func(event string, payload any) {
		if event == "http:record" {
			mu.Lock()
			defer mu.Unlock()
			var rec capturetypes.HttpRecord
			b, _ := json.Marshal(payload)
			if err := json.Unmarshal(b, &rec); err == nil {
				got = append(got, &rec)
			}
		}
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := eng.Start(ctx, Config{ListenHost: "127.0.0.1", ListenPort: 18080, HTTPSDecrypt: false}); err != nil {
		t.Fatalf("引擎启动失败: %v", err)
	}
	defer func() { _ = eng.Stop() }()

	// 4. 经代理发请求
	client := &http.Client{Transport: &http.Transport{Proxy: proxyAddr(t, "127.0.0.1:18080")}, Timeout: 5 * time.Second}
	resp, err := client.Get(upstream.URL + "/ping")
	if err != nil {
		t.Fatalf("经代理请求失败: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("上游返回非 200: %d", resp.StatusCode)
	}

	// 5. 等待响应体 EOF 完结推送（tap 在客户端读完时完结）
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(got)
		mu.Unlock()
		if n >= 1 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	_ = eng.Stop()
	_ = writer.Close()

	// 6. 校验事件推送
	mu.Lock()
	defer mu.Unlock()
	if len(got) < 1 {
		t.Fatalf("未收到 http:record 推送")
	}
	rec := got[0]
	if rec.Host == "" || rec.StatusCode != 200 || rec.Protocol != "HTTP" {
		t.Fatalf("记录字段不完整: %+v", rec)
	}

	// 7. 校验索引落盘（载荷文件应在会话目录 http_bodies/ 下）
	records, err := storage.LoadHttpIndex(root, sess.ID)
	if err != nil {
		t.Fatalf("读索引失败: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("索引行数 != 1: %d", len(records))
	}
	if records[0].ResponseBody != "" || records[0].ResBodyFile == "" {
		t.Fatalf("索引不应含正文但应有文件引用: res=%q file=%q", records[0].ResponseBody, records[0].ResBodyFile)
	}

	// 8. 校验详情读回正文
	detail, err := storage.LoadHttpDetail(root, sess.ID, records[0].ID)
	if err != nil {
		t.Fatalf("读详情失败: %v", err)
	}
	if detail.ResponseBody != `{"pong":true}` {
		t.Fatalf("详情正文不对: %q", detail.ResponseBody)
	}
	// 8. 校验载荷文件真实存在于会话目录（root 即 sessions 根，CreateSession 直接在其下建目录）
	if _, err := os.Stat(filepath.Join(root, sess.FolderName, "http_bodies", "res-"+records[0].ID+".bin")); err != nil {
		t.Fatalf("载荷文件缺失: %v", err)
	}
}

func proxyAddr(t *testing.T, addr string) func(*http.Request) (*url.URL, error) {
	t.Helper()
	return func(*http.Request) (*url.URL, error) { return url.Parse("http://" + addr) }
}

// TestHTTPIndexFlushedWhileRunning 回归：仅 HTTP 抓包（网卡引擎未启动）时，
// 索引 bufio 缓冲必须由引擎自身的周期 flush 落盘，
// 否则会话页/详情读盘在引擎停止前看不到任何记录。
func TestHTTPIndexFlushedWhileRunning(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":1}`))
	}))
	defer upstream.Close()

	root := t.TempDir()
	sess, err := storage.CreateSession(root, "flush")
	if err != nil {
		t.Fatalf("创建会话失败: %v", err)
	}
	writer, err := storage.NewSessionWriter(root, sess.ID, time.Now())
	if err != nil {
		t.Fatalf("打开写入器失败: %v", err)
	}
	defer func() { _ = writer.Close() }()

	eng := NewEngine()
	eng.SetWriter(writer)
	eng.SetRootDir(root)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := eng.Start(ctx, Config{ListenHost: "127.0.0.1", ListenPort: 18097}); err != nil {
		t.Fatalf("引擎启动失败: %v", err)
	}
	defer func() { _ = eng.Stop() }()

	client := &http.Client{Transport: &http.Transport{Proxy: proxyAddr(t, "127.0.0.1:18097")}, Timeout: 5 * time.Second}
	resp, err := client.Get(upstream.URL + "/x")
	if err != nil {
		t.Fatalf("经代理请求失败: %v", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()

	// 引擎仍在运行：等待周期 flush（1s ticker）把索引刷到磁盘。
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		recs, err := storage.LoadHttpIndex(root, sess.ID)
		if err == nil && len(recs) == 1 {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("引擎运行期间索引未落盘（周期 flush 缺失）")
}
