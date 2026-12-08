package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

/* ---------------- 流水线（daily.process_file / run_pending / run_weekly） ---------------- */

func readBlocklist() []string {
	b, err := os.ReadFile(dataPath("blocklist.txt"))
	if err != nil {
		return nil
	}
	var out []string
	for _, line := range strings.Split(strings.TrimPrefix(string(b), "\ufeff"), "\n") {
		line = pyStrip(strings.TrimRight(line, "\r"))
		if line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	return out
}

func loadExport(path string) (M, []byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	b := raw
	if strings.HasSuffix(path, ".gz") {
		zr, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			return nil, nil, err
		}
		defer zr.Close()
		b, err = io.ReadAll(io.LimitReader(zr, 512<<20))
		if err != nil {
			return nil, nil, err
		}
	}
	var m M
	if err := json.Unmarshal(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")), &m); err != nil {
		return nil, nil, err
	}
	if m == nil || !reDay.MatchString(toStr(m["date"])) {
		return nil, nil, errors.New("不是 ActivityWatch 导出（缺 date）")
	}
	return m, b, nil
}

func processFile(path string, cfg M, useLLM bool) (*OM, error) {
	export, rawJSON, err := loadExport(path)
	if err != nil {
		return nil, err
	}
	day := buildDay(export, cfg, readBlocklist())
	d := pyStr(day.G("date"))
	t := day.G("totals").(*OM)
	dlLog(fmt.Sprintf("处理 %s：活跃 %s，%d 格，%s 张截图", d, pyFmtHMS(pyF(t.G("active_sec"))), len(asA(day.G("slots"))), pyStr(t.G("screens"))))

	listened := musicOfDay(d)
	if len(listened) > 0 {
		day.Set("listened", listened)
	}
	health := healthBrief(d)
	if health.Len() > 0 {
		day.Set("health", health)
	}

	var analysis *OM
	if useLLM && dBoolDef(cfg, true, "analysis", "enabled") {
		ctx := buildContext(day, cfg)
		if len(listened) > 0 {
			ls := []any{}
			for i, x := range listened {
				if i >= 40 {
					break
				}
				o := x.(*OM)
				ls = append(ls, NewOM("title", o.G("title"), "artist", o.G("artist"), "plays", o.G("plays"), "minutes", o.G("minutes")))
			}
			ctx.Set("listened", ls)
		}
		if health.Len() > 0 {
			ctx.Set("health", health)
		}
		a, err := analyzeDay(cfg, d, ctx)
		if err != nil {
			if err == errFakeLLM {
				a = fakeAnalysis(day)
			} else {
				dlLog(d + " 分析失败：" + err.Error())
			}
		}
		analysis = a
	}
	md := toMarkdown(day, orEmptyOM(analysis))
	if err := saveReport(d, day, analysis, md); err != nil {
		return nil, err
	}
	if dataDir != "" {
		_ = os.MkdirAll(dataPath("reports"), 0o755)
		_ = os.WriteFile(dataPath("reports", d+".md"), []byte(md), 0o644)
	}
	tgOnDaily(cfg, day, orEmptyOM(analysis))

	// 原始数据归档到 raw/；分析成功才从 inbox 删掉（失败的留着，下次再试）
	if dataDir != "" {
		if err := writeGzip(dataPath("raw", d+".json.gz"), rawJSON); err != nil {
			dlLog("归档 raw 失败：" + err.Error())
		} else if pyTruthy(analysis) {
			_ = os.Remove(path)
		}
	}
	return day, nil
}

func writeGzip(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, 6)
	_, _ = zw.Write(data)
	if err := zw.Close(); err != nil {
		return err
	}
	return writeFileAtomic(path, buf.Bytes(), 0o644)
}

// runPending：处理 inbox。已有（带分析的）日报的日期直接跳过；处理失败的改名 .json.failed
func runPending(force, useLLM bool) int {
	cfg := dlCfg()
	if dataDir == "" {
		dlLog("没有配置数据目录（DATA_DIR），跳过")
		return 1
	}
	files, _ := filepath.Glob(dataPath("inbox", "*.json"))
	sort.Strings(files)
	if len(files) == 0 {
		dlLog("inbox 是空的")
		return 0
	}
	today := todayKey()
	failed, skipped := 0, 0
	analysisOn := dBoolDef(cfg, true, "analysis", "enabled") && useLLM
	for _, f := range files {
		day := strings.TrimSuffix(filepath.Base(f), ".json")
		if !force && day >= today {
			dlLog(day + " 还没结束，先跳过")
			skipped++
			continue
		}
		if !force {
			if r := getReport(day); r != nil && (pyTruthy(r.Analysis) || !analysisOn) {
				skipped++
				dlLog(day + " 已有日报，跳过")
				_ = os.Remove(f)
				continue
			}
		}
		if _, err := processFile(f, cfg, useLLM); err != nil {
			failed++
			dlLog("处理 " + filepath.Base(f) + " 失败：" + err.Error())
			_ = os.Rename(f, strings.TrimSuffix(f, ".json")+".json.failed")
		}
	}
	if skipped > 0 {
		dlLog(fmt.Sprintf("本次跳过 %d 天（已有日报）", skipped))
	}
	if failed > 0 {
		return 1
	}
	return 0
}

func buildWeeklyPayload() (*OM, int) {
	rows := listReports(8)
	days := []any{}
	for i, r := range rows {
		if i >= 7 {
			break
		}
		rep := getReport(r.Day)
		if rep == nil {
			continue
		}
		t, _ := rep.Stats.G("totals").(*OM)
		if t == nil {
			continue
		}
		cats := NewOM()
		for _, c := range omList(rep.Stats.G("categories")) {
			cats.Set(pyStr(c.G("name")), pyRoundN(pyF(c.G("sec"))/3600, 2))
		}
		days = append(days, NewOM("date", rep.Day, "active_h", pyRoundN(pyF(t.G("active_sec"))/3600, 2), "categories", cats,
			"switches_per_hour", pyRoundN(t.G("switches_per_hour"), 1), "headline", getOr(rep.Analysis, "headline", "")))
	}
	return NewOM("days", days), len(days)
}

func analyzeWeekly(cfg M, payload *OM) (*OM, error) {
	sys, usr := weeklyPrompts(cfg, pyDumps(payload, 1))
	return chatJSON(cfg, sys, usr)
}

func runWeekly() {
	cfg := dlCfg()
	payload, n := buildWeeklyPayload()
	if n == 0 {
		dlLog("周报：没有数据")
		return
	}
	analysis, err := analyzeWeekly(cfg, payload)
	if err != nil {
		dlLog("周报分析失败：" + err.Error())
		return
	}
	tgOnWeekly(cfg, analysis)
	dlLog("周报：" + pyStr(getOr(analysis, "headline", "")))
}

func fakeAnalysis(day *OM) *OM {
	t := day.G("totals").(*OM)
	var cats []string
	for i, c := range omList(day.G("categories")) {
		if i >= 3 {
			break
		}
		cats = append(cats, pyStr(c.G("name")))
	}
	c := strings.Join(cats, "、")
	if c == "" {
		c = "其他"
	}
	notes := []any{}
	for i, s := range omList(day.G("sessions")) {
		if i >= 4 {
			break
		}
		notes = append(notes, NewOM("time", pyStr(s.G("start"))+"–"+pyStr(s.G("end")), "what", pyStr(s.G("app"))+"（"+pyStr(s.G("cat"))+"）",
			"note", "连续 "+pyStr(int64(pyFloorDiv(pyF(s.G("sec")), 60)))+" 分钟"))
	}
	return NewOM(
		"headline", fmt.Sprintf("在电脑前 %.1f 小时，主要在 %s。", pyF(t.G("active_sec"))/3600, c),
		"narrative", "这是本地假分析（HL_FAKE_LLM=1），用来在没有模型 key 时把页面跑通。\n\n真实分析会在填了 key 之后生成。",
		"timeline_notes", notes,
		"patterns", []any{NewOM("pattern", "示例模式", "evidence", "假数据")},
		"leaks", []any{}, "tomorrow", []any{"把最想做的事放到上午第一个 90 分钟。"},
		"question", "今天哪一段时间最不想被打断？", "data_quality", "假分析，不看质量。",
	)
}

func analyzeDay(cfg M, date string, ctx *OM) (*OM, error) {
	sys, usr := dailyPrompts(cfg, date, pyDumps(ctx, 1))
	return chatJSON(cfg, sys, usr)
}
