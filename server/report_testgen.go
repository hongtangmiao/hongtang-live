package main

import (
	"fmt"
	"strings"
	"time"
)

/* ---------------- 设置页测试生成日报 / 周报（不入库、不覆盖历史数据） ---------------- */

func activeModelName(cfg M) (provider, model string) {
	provider = analysisProvider(cfg)
	if provider == "gemini" {
		model = or(strings.TrimSpace(dStr(cfg, "analysis", "gemini_model")), defaultGeminiModel)
	} else {
		model = or(strings.TrimSpace(dStr(cfg, "analysis", "model")), defaultOpenAIModel)
	}
	return provider, model
}

func sampleTestDay(cfg M) *OM {
	d := time.Now().In(loc).AddDate(0, 0, -1)
	dayStr := d.Format("2006-01-02")
	base := time.Date(d.Year(), d.Month(), d.Day(), 9, 30, 0, 0, loc)
	ts := func(min int) string {
		return base.Add(time.Duration(min) * time.Minute).UTC().Format("2006-01-02T15:04:05+00:00")
	}
	win := []any{
		M{"timestamp": ts(0), "duration": 5400.0, "data": M{"app": "Code.exe", "title": "hongtang-live - Visual Studio Code"}},
		M{"timestamp": ts(90), "duration": 1800.0, "data": M{"app": "chrome.exe", "title": "GitHub - Pull Requests"}},
		M{"timestamp": ts(180), "duration": 3600.0, "data": M{"app": "Code.exe", "title": "server/report_llm.go - Visual Studio Code"}},
		M{"timestamp": ts(270), "duration": 2400.0, "data": M{"app": "chrome.exe", "title": "哔哩哔哩 (゜-゜)つロ 干杯~-bilibili"}},
		M{"timestamp": ts(360), "duration": 3600.0, "data": M{"app": "StarRail.exe", "title": "崩坏：星穹铁道"}},
	}
	export := M{
		"date": dayStr, "hostname": "sample-pc",
		"buckets": M{
			"window": win,
			"afk":    []any{M{"timestamp": ts(0), "duration": 16800.0, "data": M{"status": "not-afk"}}},
			"input":  []any{M{"timestamp": ts(0), "duration": 60.0, "data": M{"presses": 4200.0, "clicks": 680.0}}},
			"web": []any{
				M{"timestamp": ts(90), "duration": 1800.0, "data": M{"url": "https://github.com/trending"}},
				M{"timestamp": ts(270), "duration": 2400.0, "data": M{"url": "https://www.bilibili.com/video/BV1test"}},
			},
		},
	}
	day := buildDay(export, cfg, nil)
	day.Set("listened", []any{
		NewOM("title", "春日影", "artist", "MyGO!!!!!", "plays", int64(3), "minutes", int64(12)),
		NewOM("title", "迷星叫", "artist", "MyGO!!!!!", "plays", int64(2), "minutes", int64(8)),
	})
	return day
}

func sampleTestWeeklyPayload() *OM {
	now := time.Now().In(loc)
	days := []any{}
	samples := []struct {
		offset int
		hours  float64
		code   float64
		game   float64
		sw     float64
		head   string
	}{
		{-3, 7.5, 4.2, 1.5, 48.0, "专注写代码 4.2 小时"},
		{-2, 6.2, 2.8, 2.1, 62.5, "切换偏多的一天"},
		{-1, 8.1, 4.9, 1.2, 41.2, "效率回升，连续开发近 5 小时"},
	}
	for _, s := range samples {
		d := now.AddDate(0, 0, s.offset).Format("2006-01-02")
		days = append(days, NewOM(
			"date", d, "active_h", s.hours,
			"categories", NewOM("写代码", s.code, "游戏", s.game),
			"switches_per_hour", s.sw, "headline", s.head,
		))
	}
	return NewOM("days", days)
}

func weeklyToMarkdown(analysis *OM) string {
	L := []string{"# 周报测试预览", ""}
	if h := pyStrip(pyStr(getOr(analysis, "headline", ""))); h != "" {
		L = append(L, "**"+h+"**", "")
	}
	if narr := pyStrip(pyStr(getOr(analysis, "narrative", ""))); narr != "" {
		for _, p := range strings.Split(narr, "\n\n") {
			if p = pyStrip(p); p != "" {
				L = append(L, p, "")
			}
		}
	}
	if trends := omList(analysis.G("trends")); len(trends) > 0 {
		L = append(L, "## 趋势观察", "")
		for _, tr := range trends {
			L = append(L, "- **"+pyStr(getOr(tr, "title", ""))+"**："+pyStr(getOr(tr, "detail", "")))
		}
		L = append(L, "")
	}
	if nw := asA(analysis.G("next_week")); len(nw) > 0 {
		L = append(L, "## 下周建议", "")
		for _, x := range nw {
			L = append(L, "- "+pyStr(x))
		}
		L = append(L, "")
	}
	if q := pyStrip(pyStr(getOr(analysis, "question", ""))); q != "" {
		L = append(L, "> "+q, "")
	}
	return strings.Join(L, "\n")
}

func testGenerateReport(kind string, sendTG bool) (*OM, error) {
	cfg := dlCfg()
	provider, model := activeModelName(cfg)
	start := time.Now()

	if kind == "daily" {
		var day *OM
		source := ""
		if rows := listReports(1); len(rows) > 0 {
			if rep := getReport(rows[0].Day); rep != nil && rep.Stats != nil && rep.Stats.G("totals") != nil {
				day = rep.Stats
				source = rep.Day + "（历史数据）"
			}
		}
		if day == nil {
			day = sampleTestDay(cfg)
			source = "内置示例数据（暂无历史日报）"
		}
		d := pyStr(day.G("date"))
		ctx := buildContext(day, cfg)
		if listened := omList(day.G("listened")); len(listened) > 0 {
			ls := []any{}
			for i, o := range listened {
				if i >= 40 {
					break
				}
				ls = append(ls, NewOM("title", o.G("title"), "artist", o.G("artist"), "plays", o.G("plays"), "minutes", o.G("minutes")))
			}
			ctx.Set("listened", ls)
		}
		if h, ok := day.G("health").(*OM); ok && h != nil && h.Len() > 0 {
			ctx.Set("health", h)
		}
		dlLog(fmt.Sprintf("测试生成日报：接口=%s/%s，数据源=%s", provider, model, source))
		analysis, err := analyzeDay(cfg, d, ctx)
		if err == errFakeLLM {
			analysis, err = fakeAnalysis(day), nil
		}
		if err != nil {
			dlLog("测试生成日报失败：" + err.Error())
			return nil, err
		}
		md := toMarkdown(day, analysis)
		tgSent := false
		if sendTG {
			tgSent = tgSend(cfg, "<b>[测试生成]</b>\n"+tgDailyMessage(cfg, day, analysis))
		}
		return NewOM(
			"ok", true, "kind", "daily", "source", source,
			"provider", provider, "model", model,
			"elapsed_ms", time.Since(start).Milliseconds(),
			"tg_sent", tgSent, "headline", pyStr(getOr(analysis, "headline", "")),
			"markdown", md, "analysis", analysis,
		), nil
	}

	payload, n := buildWeeklyPayload()
	source := fmt.Sprintf("最近 %d 天历史日报", n)
	if n == 0 {
		payload = sampleTestWeeklyPayload()
		source = "内置示例数据（暂无历史日报）"
	}
	dlLog(fmt.Sprintf("测试生成周报：接口=%s/%s，数据源=%s", provider, model, source))
	analysis, err := analyzeWeekly(cfg, payload)
	if err == errFakeLLM {
		analysis = NewOM(
			"headline", "本周活跃与专注趋势示例（HL_FAKE_LLM=1）",
			"narrative", "这是本地模拟周报输出，用于验证接口与预览流程。",
			"trends", []any{NewOM("title", "示例趋势", "detail", "真实分析会在关闭 HL_FAKE_LLM 并配置 API Key 后生成。")},
			"next_week", []any{"保持上午首段 90 分钟连续专注。"},
			"question", "下周最想优先推进哪件事？",
		)
		err = nil
	}
	if err != nil {
		dlLog("测试生成周报失败：" + err.Error())
		return nil, err
	}
	tgSent := false
	if sendTG {
		tgSent = tgSend(cfg, "<b>[测试生成]</b>\n"+tgWeeklyMessage(analysis))
	}
	return NewOM(
		"ok", true, "kind", "weekly", "source", source,
		"provider", provider, "model", model,
		"elapsed_ms", time.Since(start).Milliseconds(),
		"tg_sent", tgSent, "headline", pyStr(getOr(analysis, "headline", "")),
		"markdown", weeklyToMarkdown(analysis), "analysis", analysis,
	), nil
}
