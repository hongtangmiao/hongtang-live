package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPendingPairRequiresConfirmationAndDoesNotOverwrite(t *testing.T) {
	a, _, srv, _ := pairedAgent(t)
	ui, err := startUI(a)
	if err != nil {
		t.Fatal(err)
	}
	defer ui.ln.Close()

	base := "http://127.0.0.1:" + strings.Split(ui.ln.Addr().String(), ":")[1]
	evilHits := atomic.Int32{}
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		evilHits.Add(1)
		w.WriteHeader(200)
	}))
	defer evil.Close()

	// 模拟系统通过 hlpair:// 调起已运行实例并转发到 /api/pending-pair
	link := "hlpair://pair?s=" + evil.URL + "&c=EVIL-1234"
	b, _ := json.Marshal(M{"link": link})
	req, _ := http.NewRequest("POST", base+"/api/pending-pair", strings.NewReader(string(b)))
	req.Header.Set("X-HL-Key", ui.key)
	req.Header.Set("X-HL-Agent", "1")
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("/api/pending-pair status = %d, want 200", resp.StatusCode)
	}

	// 绝不能向恶意服务器发起任何配对请求，也不能覆盖当前已配对服务器
	if evilHits.Load() != 0 {
		t.Fatalf("pending-pair contacted evil server %d times without confirmation", evilHits.Load())
	}
	cfg, _ := a.snapshot()
	if cfg.Server != srv.srv.URL {
		t.Fatalf("existing server overwritten: got %q, want %q", cfg.Server, srv.srv.URL)
	}

	// /api/status 应带出 pending_pair 供 UI 展示确认提示
	req2, _ := http.NewRequest("GET", base+"/api/status", nil)
	req2.Header.Set("X-HL-Key", ui.key)
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	var stResp struct {
		PendingPair *PendingPair `json:"pending_pair"`
	}
	if err := json.NewDecoder(resp2.Body).Decode(&stResp); err != nil {
		t.Fatal(err)
	}
	if stResp.PendingPair == nil || stResp.PendingPair.Server != evil.URL || stResp.PendingPair.Code != "EVIL-1234" {
		t.Fatalf("unexpected pending_pair: %+v", stResp.PendingPair)
	}

	// 取消后 pending_pair 应清空
	req3, _ := http.NewRequest("POST", base+"/api/pending-pair/clear", strings.NewReader("{}"))
	req3.Header.Set("X-HL-Key", ui.key)
	req3.Header.Set("X-HL-Agent", "1")
	resp3, err := http.DefaultClient.Do(req3)
	if err != nil {
		t.Fatal(err)
	}
	resp3.Body.Close()
	if a.PendingPair() != nil {
		t.Fatalf("pending_pair should be nil after clear")
	}
}

func TestAgentStopsPollingOn401AndBacksOffOn429(t *testing.T) {
	tmpDirs(t)
	var mode atomic.Int32 // 200, 401, 429
	mode.Store(200)
	var reqCount atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/pair" {
			_ = json.NewEncoder(w).Encode(M{
				"ok":     true,
				"token":  "hld_tok_123",
				"device": M{"id": "d1", "name": "PC", "kind": "linux", "host": "pc1", "scopes": []string{"activity", "music", "stats", "aw"}},
				"server": M{"name": "test", "report_sec": 30, "writer": true},
			})
			return
		}
		reqCount.Add(1)
		switch mode.Load() {
		case 401:
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"ok":false,"error":"revoked"}`))
		case 429:
			w.Header().Set("Retry-After", "120")
			w.WriteHeader(429)
			_, _ = w.Write([]byte(`{"ok":false,"error":"rate limited"}`))
		default:
			_ = json.NewEncoder(w).Encode(M{
				"ok":      true,
				"results": M{"activity": M{"ok": true, "label": "ok"}, "stats": M{"ok": true}},
				"server":  M{"name": "test", "report_sec": 30, "writer": true},
			})
		}
	}))
	defer srv.Close()

	p := &fakePlat{win: WinInfo{App: "code", Title: "main.go"}}
	a := newAgent(p)
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.Local)
	a.now = func() time.Time { return now }
	if err := a.Pair(srv.URL, "ABCD-EFGH", "PC"); err != nil {
		t.Fatal(err)
	}

	// 1. 收到 401 后，所有循环都必须彻底停止再发请求，防止 2 分钟触发同 IP 429 封禁
	mode.Store(401)
	a.statsOnce()
	if got := reqCount.Load(); got != 1 {
		t.Fatalf("expected 1 request triggering 401, got %d", got)
	}
	_, st := a.snapshot()
	if !st.NeedPair {
		t.Fatal("expected NeedPair=true after 401")
	}
	a.statsOnce()
	a.reportOnce()
	a.awOnce()
	a.refreshDevice()
	if got := reqCount.Load(); got != 1 {
		t.Fatalf("agent kept polling after 401: reqCount=%d, want 1", got)
	}

	// 2. 重新配对后恢复正常；遇到 429 后必须按 Retry-After=120s 退避
	if err := a.Pair(srv.URL, "ABCD-EFGH", "PC"); err != nil {
		t.Fatal(err)
	}
	mode.Store(429)
	a.reportOnce()
	after429 := reqCount.Load()
	if after429 != 2 {
		t.Fatalf("expected reqCount=2 after 429, got %d", after429)
	}
	// 退避窗口内不发请求
	a.reportOnce()
	a.statsOnce()
	a.awOnce()
	if reqCount.Load() != after429 {
		t.Fatalf("agent ignored 429 backoff: reqCount=%d, want %d", reqCount.Load(), after429)
	}
	// 超过 120s 后恢复上报
	now = now.Add(121 * time.Second)
	mode.Store(200)
	a.reportOnce()
	if reqCount.Load() != after429+1 {
		t.Fatalf("agent did not resume after 429 backoff expired")
	}

	// 3. 本地口令无法解密时，绝不发空 Authorization 请求，直接标 NeedPair
	a.mu.Lock()
	a.cfg.TokenEnc = "dpapi:!!!corrupted-not-base64!!!"
	a.mu.Unlock()
	beforeBadTok := reqCount.Load()
	a.reportOnce()
	a.statsOnce()
	if reqCount.Load() != beforeBadTok {
		t.Fatalf("agent sent unauthenticated request when token failed to decrypt")
	}
	_, st = a.snapshot()
	if !st.NeedPair {
		t.Fatal("expected NeedPair=true when token fails to decrypt")
	}
}
