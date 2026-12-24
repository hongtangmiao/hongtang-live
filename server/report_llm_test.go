package main

import (
	"encoding/json"
	"fmt"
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

func TestCustomPromptsAndTestGenerateAPI(t *testing.T) {
	setupRoot(t)
	h, err := hashPassword("test-admin-pw")
	if err != nil {
		t.Fatal(err)
	}
	var gotSys, gotUsr string
	llmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b M
		_ = json.NewDecoder(r.Body).Decode(&b)
		msgs := asA(b["messages"])
		if len(msgs) >= 2 {
			gotSys = toStr(asM(msgs[0])["content"])
			gotUsr = toStr(asM(msgs[1])["content"])
		}
		_ = json.NewEncoder(w).Encode(M{
			"choices": []any{M{
				"message":       M{"content": `{"headline":"冷静日报测试","narrative":"结构清晰。","trends":[{"title":"稳定","detail":"连续专注"}],"next_week":["保持节奏"],"question":"下周目标？"}`},
				"finish_reason": "stop",
			}},
			"usage": M{"total_tokens": 321},
		})
	}))
	t.Cleanup(llmSrv.Close)

	llmSleep = func(time.Duration) {}
	t.Cleanup(func() { llmSleep = time.Sleep })
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("DEEPSEEK_API_KEY", "")

	c := cloneConfig(conf())
	c.Admin.PasswordHash = h
	c.Admin.Secret = "unit-test-secret-0123456789"
	cfgPath = dataPath("config.json")
	var p configPatch
	patchJSON := `{
	  "config": {
	    "analysis": {
	      "enabled": true,
	      "provider": "openai",
	      "api_base": "` + llmSrv.URL + `",
	      "model": "gpt-test",
	      "daily_system_prompt": "你是冷静客观的效率顾问。只输出 JSON。",
	      "daily_user_prompt": "分析 {date} 的记录",
	      "weekly_system_prompt": "你是周度复盘助手。只输出 JSON。",
	      "weekly_user_prompt": "总结本周数据：{payload}",
	      "max_output_tokens": 4000,
	      "temperature": 0.3,
	      "daily_time": "00:15",
	      "weekly_time": "Sun 23:30"
	    }
	  },
	  "secrets": {"analysis.api_key": "sk-custom-test"}
	}`
	if err := json.Unmarshal([]byte(patchJSON), &p); err != nil {
		t.Fatal(err)
	}
	if err := applyPatch(c, &p); err != nil {
		t.Fatal(err)
	}
	if err := commitConfig(c); err != nil {
		t.Fatal(err)
	}

	exp := time.Now().Add(time.Hour).Unix()
	cookie := adminCookie + "=" + fmt.Sprintf("%d.%d.%s", exp, c.Admin.Epoch, adminSig(exp, c.Admin.Epoch))
	hdr := map[string]string{"Cookie": cookie, "X-HL-Admin": "1"}

	// 测试生成日报（无历史数据时应使用示例数据且不写入 reports 表）
	code, out := call(t, "POST", "/api/admin/report/test", "", M{"kind": "daily", "send_tg": false}, hdr)
	eq(t, "测试日报 200", code, 200)
	eq(t, "测试日报 headline", toStr(out["headline"]), "冷静日报测试")
	eq(t, "使用自定义日报人设", gotSys, "你是冷静客观的效率顾问。只输出 JSON。")
	if !strings.Contains(gotUsr, "活动数据（JSON）") {
		t.Errorf("省略 {payload} 时应自动附加数据: %q", gotUsr)
	}
	eq(t, "测试日报不写库", len(listReports(10)), 0)

	// 测试生成周报
	code, out = call(t, "POST", "/api/admin/report/test", "", M{"kind": "weekly", "send_tg": false}, hdr)
	eq(t, "测试周报 200", code, 200)
	eq(t, "使用自定义周报人设", gotSys, "你是周度复盘助手。只输出 JSON。")
	if !strings.Contains(toStr(out["markdown"]), "## 趋势观察") {
		t.Errorf("周报预览应包含趋势观察: %q", toStr(out["markdown"]))
	}
}

func TestTelegramFullTextAndSplitting(t *testing.T) {
	setupDL(t, false)
	// 1) 超长消息按段落分片且保留全文
	p1 := strings.Repeat("甲", 2200)
	p2 := strings.Repeat("乙", 2200)
	p3 := strings.Repeat("丙", 1000)
	full := p1 + "\n\n" + p2 + "\n\n" + p3
	chunks := splitTGMessage(full, 3900)
	eq(t, "超过 3900 字自动拆成 2 段", len(chunks), 2)
	eq(t, "第一段完整", chunks[0], p1)
	eq(t, "第二段合并剩余两段", chunks[1], p2+"\n\n"+p3)

	// 2) tgSend 连续发送所有分片
	var sentTexts []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		sentTexts = append(sentTexts, r.FormValue("text"))
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)
	origBase, origSleep := tgAPIBase, tgSleep
	tgAPIBase = srv.URL
	tgSleep = func(time.Duration) {}
	t.Cleanup(func() { tgAPIBase, tgSleep = origBase, origSleep })

	cfg := M{"telegram": M{"bot_token": "123:tok", "chat_id": "999"}}
	eq(t, "分段发送全部成功", tgSend(cfg, full), true)
	eq(t, "实际发送 2 条消息", len(sentTexts), 2)
	eq(t, "拼接后与全文一致", strings.Join(sentTexts, "\n\n"), full)

	// 3) 兼容老字段与周报详情
	day := NewOM("date", "2026-10-28", "totals", NewOM("active_sec", 3600.0),
		"health", NewOM("睡眠时长(分钟)", 420.0), "apps", []any{NewOM("name", "VS Code", "sec", 3600.0)})
	an := NewOM("headline", "标题", "narrative", "正文内容",
		"timeline_notes", []any{NewOM("time", "09:00", "what", "编码", "note", "专心")},
		"patterns", []any{NewOM("pattern", "早起", "evidence", "9点开机")},
		"leaks", []any{NewOM("target", "x.com", "minutes", 30, "why", "摸鱼")},
		"music", NewOM("summary", "听了很多二次元", "styles", []any{"ACG"}, "obsession", "春日影"),
		"data_quality", "正常")
	daily := tgDailyMessage(dlCfg(), day, an)
	for _, want := range []string{"正文内容", "身体：睡眠时长(分钟) 420.0", "应用：VS Code 1h00m", "时间线解读", "时间黑洞", "今天在听什么", "最上头：春日影", "数据说明：正常"} {
		if !strings.Contains(daily, want) {
			t.Errorf("tgDailyMessage 缺少 %q:\n%s", want, daily)
		}
	}
	wk := tgWeeklyMessage(NewOM("headline", "周标题", "narrative", "周正文 **重点**",
		"trends", []any{NewOM("title", "趋势A", "detail", "连续3天")}, "question", "下周呢？"))
	for _, want := range []string{"周正文 <b>重点</b>", "<b>趋势A</b>：连续3天", "<i>下周呢？</i>"} {
		if !strings.Contains(wk, want) {
			t.Errorf("tgWeeklyMessage 缺少 %q:\n%s", want, wk)
		}
	}
}

func TestPersonaPresetSwitching(t *testing.T) {
	setupDL(t, false)
	// 默认预设为 whale
	sys, usr := dailyPrompts(dlCfg(), "2026-12-24", `{"a":1}`)
	if !strings.Contains(sys, "鲸鱼娘") || !strings.Contains(usr, "鲸鱼娘") {
		t.Errorf("默认日报应为鲸鱼娘人设: %q", sys)
	}
	// 通过配置 patch 切到 gemini_neko
	c := cloneConfig(conf())
	var p configPatch
	if err := json.Unmarshal([]byte(`{"config":{"analysis":{"enabled":true,"provider":"gemini","persona":"gemini_neko","api_base":"https://api.deepseek.com","model":"deepseek-chat","max_output_tokens":8000,"temperature":0.7,"daily_time":"00:10","weekly_time":"Mon 00:40"}}}`), &p); err != nil {
		t.Fatal(err)
	}
	if err := applyPatch(c, &p); err != nil {
		t.Fatal(err)
	}
	setConfig(c)
	eq(t, "配置保存 persona", dStr(dlCfg(), "analysis", "persona"), "gemini_neko")

	dSys, dUsr := dailyPrompts(dlCfg(), "2026-12-24", `{"a":1}`)
	if !strings.Contains(dSys, "Gemini 猫猫") || !strings.Contains(dUsr, "Gemini 猫猫") {
		t.Errorf("切换后日报应为 Gemini 猫猫: %q", dSys)
	}
	wSys, wUsr := weeklyPrompts(dlCfg(), `{"days":[]}`)
	if !strings.Contains(wSys, "Gemini 猫猫") || !strings.Contains(wUsr, "Gemini 猫猫") {
		t.Errorf("切换后周报应为 Gemini 猫猫: %q", wSys)
	}

	// 自定义提示词仍优先覆盖预设
	cfgCustom := deepCopyM(dlCfg()).(map[string]any)
	setPath(cfgCustom, []string{"analysis", "daily_system_prompt"}, "自定义覆盖人设")
	ovSys, _ := dailyPrompts(cfgCustom, "2026-12-24", `{}`)
	eq(t, "自定义提示词覆盖预设", ovSys, "自定义覆盖人设")

	// reportStatus 下发完整预设列表
	presets := asA(reportStatus()["prompt_presets"])
	eq(t, "内置预设数量", len(presets), 2)
	eq(t, "第二个预设为 gemini_neko", toStr(asM(presets[1])["id"]), "gemini_neko")

	// 非法 persona 应报错
	var bad configPatch
	_ = json.Unmarshal([]byte(`{"config":{"analysis":{"enabled":true,"provider":"openai","persona":"unknown_cat","api_base":"https://api.deepseek.com","model":"deepseek-chat","max_output_tokens":8000,"temperature":0.5,"daily_time":"00:10","weekly_time":"Mon 00:40"}}}`), &bad)
	if err := applyPatch(cloneConfig(conf()), &bad); err == nil {
		t.Error("非法 persona 应返回错误")
	}
}
