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

func TestGeminiChatJSONAndProviderSwitch(t *testing.T) {
	setupDL(t, false)
	var calls int32
	var gotPath, gotKey string
	var bodies []M
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotKey = r.Header.Get("x-goog-api-key")
		var b M
		_ = json.NewDecoder(r.Body).Decode(&b)
		bodies = append(bodies, b)
		n := atomic.AddInt32(&calls, 1)
		if n == 1 {
			// 第一次模拟 503 抖动
			w.WriteHeader(503)
			_, _ = w.Write([]byte("unavailable"))
			return
		}
		if n == 2 {
			// 第二次返回带 thought 的截断输出，测试过滤 thought 与 JSON 修复
			_ = json.NewEncoder(w).Encode(M{
				"candidates": []any{M{
					"content": M{"parts": []any{
						M{"text": "先思考一下今天的数据", "thought": true},
						M{"text": `{"headline": "Gemini 写完了喵~", "narrative": "第一段`},
					}},
					"finishReason": "MAX_TOKENS",
				}},
				"usageMetadata": M{"totalTokenCount": 4321},
			})
			return
		}
	}))
	t.Cleanup(srv.Close)

	llmSleep = func(time.Duration) {}
	t.Cleanup(func() { llmSleep = time.Sleep })

	// 通过统一配置 patch 切换到 gemini，并同时保存 openai 与 gemini 密钥
	c := cloneConfig(conf())
	var p configPatch
	rawPatch := `{
	  "config": {
	    "analysis": {
	      "enabled": true,
	      "provider": "gemini",
	      "api_base": "https://api.openai.com/v1",
	      "model": "gpt-4o-mini",
	      "gemini_api_base": "` + srv.URL + `",
	      "gemini_model": "models/gemini-2.5-flash",
	      "max_output_tokens": 8000,
	      "temperature": 0.4,
	      "daily_time": "00:10",
	      "weekly_time": "Mon 00:40"
	    }
	  },
	  "secrets": {
	    "analysis.api_key": "sk-openai-keep",
	    "analysis.gemini_api_key": "gem-secret-key"
	  }
	}`
	if err := json.Unmarshal([]byte(rawPatch), &p); err != nil {
		t.Fatal(err)
	}
	if err := applyPatch(c, &p); err != nil {
		t.Fatal(err)
	}
	setConfig(c)

	// 脱敏视图应隐藏两套密钥，并报告均已配置
	view := redactedConfig()
	anView := asM(view["analysis"])
	setView := asM(view["secrets_set"])
	eq(t, "provider 为 gemini", dStr(anView, "provider"), "gemini")
	eq(t, "openai key 脱敏", dStr(anView, "api_key"), "")
	eq(t, "gemini key 脱敏", dStr(anView, "gemini_api_key"), "")
	eq(t, "secrets_set openai", setView["analysis.api_key"], true)
	eq(t, "secrets_set gemini", setView["analysis.gemini_api_key"], true)

	// 调用 Gemini 接口
	t.Setenv("GEMINI_API_KEY", "")
	o, err := chatJSON(dlCfg(), "你是分析师", "分析今天")
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "调用次数（含 503 重试）", atomic.LoadInt32(&calls), int32(2))
	eq(t, "Gemini 路径去除了重复 models/", gotPath, "/v1beta/models/gemini-2.5-flash:generateContent")
	eq(t, "Gemini 使用 x-goog-api-key 请求头", gotKey, "gem-secret-key")
	eq(t, "跳过 thought 并修复截断 JSON", pyStr(o.G("headline")), "Gemini 写完了喵~")
	genCfg := asM(bodies[0]["generationConfig"])
	eq(t, "Gemini responseMimeType", toStr(genCfg["responseMimeType"]), "application/json")
	eq(t, "Gemini maxOutputTokens", toNum(genCfg["maxOutputTokens"]), 8000.0)

	// 检查 endpoint 拼接工具（不重复拼 /v1beta 与 /chat/completions）
	eq(t, "openai 已有后缀不重复拼", openaiEndpoint("https://x.test/v1/chat/completions"), "https://x.test/v1/chat/completions")
	eq(t, "gemini 已有 /v1beta 不重复拼", geminiEndpoint("https://x.test/v1beta", "gemini-2.5-pro"), "https://x.test/v1beta/models/gemini-2.5-pro:generateContent")

	// 切回 openai 时，gemini 配置依然保留
	var p2 configPatch
	if err := json.Unmarshal([]byte(`{"config":{"analysis":{"enabled":true,"provider":"openai","api_base":"https://api.openai.com/v1","model":"gpt-4o-mini","max_output_tokens":8000,"temperature":0.5,"daily_time":"00:10","weekly_time":"Mon 00:40"}}}`), &p2); err != nil {
		t.Fatal(err)
	}
	c2 := cloneConfig(conf())
	if err := applyPatch(c2, &p2); err != nil {
		t.Fatal(err)
	}
	eq(t, "切回 openai 后保留 gemini_api_key", dStr(c2.Analysis, "gemini_api_key"), "gem-secret-key")
	eq(t, "切回 openai 后保留 gemini_api_base", dStr(c2.Analysis, "gemini_api_base"), srv.URL)
	eq(t, "切回 openai 后保留 openai api_key", dStr(c2.Analysis, "api_key"), "sk-openai-keep")
}

func TestRetryUnsentTelegram(t *testing.T) {
	setupRoot(t)
	now := time.Now().In(loc)
	yesterday := now.AddDate(0, 0, -1).Format("2006-01-02")
	twoDaysAgo := now.AddDate(0, 0, -2).Format("2006-01-02")
	oldDay := now.AddDate(0, 0, -10).Format("2006-01-02")
	today := now.Format("2006-01-02")

	statsOf := func(d string) *OM {
		return NewOM("date", d, "totals", NewOM("active_sec", 3600.0, "longest_focus_sec", 1800.0, "switches", int64(5)))
	}
	// 昨天：有分析、未发 → 应补推
	_ = saveReport(yesterday, statsOf(yesterday), NewOM("headline", "昨天的日报喵~"), "# y")
	// 前天：有分析、但已发送 → 不应补推
	_ = saveReport(twoDaysAgo, statsOf(twoDaysAgo), NewOM("headline", "前天已发喵~"), "# 2")
	markTelegram(twoDaysAgo, true)
	// 10 天前：超出 3 天窗口 → 不应补推
	_ = saveReport(oldDay, statsOf(oldDay), NewOM("headline", "太久以前喵~"), "# old")
	// 今天：未结束 → 不应补推
	_ = saveReport(today, statsOf(today), NewOM("headline", "今天喵~"), "# today")

	unsent := listUnsentDailyReports(3)
	eq(t, "最近 3 天仅 1 篇未推日报", len(unsent), 1)
	eq(t, "未推日期为昨天", unsent[0], yesterday)

	var attempts int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&attempts, 1)
		if !strings.HasSuffix(r.URL.Path, "/sendMessage") {
			w.WriteHeader(404)
			return
		}
		if n == 1 {
			w.WriteHeader(502)
			_, _ = w.Write([]byte("bad gateway"))
			return
		}
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)

	origBase, origSleep := tgAPIBase, tgSleep
	tgAPIBase = srv.URL
	tgSleep = func(time.Duration) {}
	t.Cleanup(func() { tgAPIBase, tgSleep = origBase, origSleep })

	c := cloneConfig(conf())
	c.Telegram = deepMerge(c.Telegram, M{"enabled": true, "send_daily": true, "bot_token": "123:test", "chat_id": "456"})
	setConfig(c)

	sent := retryUnsentTelegram(3)
	eq(t, "补推成功 1 篇", sent, 1)
	eq(t, "经历 1 次失败重试后成功", atomic.LoadInt32(&attempts), int32(2))
	eq(t, "补推后标记 telegram_sent=true", getReport(yesterday).TGSent, true)
	eq(t, "补推后无剩余未推", len(listUnsentDailyReports(3)), 0)
}
