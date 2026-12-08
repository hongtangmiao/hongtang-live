package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

/* ---------------- Intervals.icu ---------------- */

func icuSync() int {
	cfg := dlCfg()
	if !dTruthy(cfg, "health", "icu", "enabled") {
		return 0
	}
	key, athlete := pyStrip(dStr(cfg, "health", "icu", "api_key")), pyStrip(dStr(cfg, "health", "icu", "athlete_id"))
	if key == "" || athlete == "" {
		return 0
	}
	days := dInt(cfg, 14, "health", "icu", "days")
	if days == 0 {
		days = 14
	}
	tz := loc
	newest := time.Now().In(tz)
	oldest := newest.AddDate(0, 0, -days)
	u := "https://intervals.icu/api/v1/athlete/" + url.PathEscape(athlete) + "/wellness?oldest=" + oldest.Format("2006-01-02") +
		"&newest=" + newest.Format("2006-01-02")
	var resp *http.Response
	var b []byte
	for attempt := 0; attempt < 2; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
		if err != nil {
			cancel()
			dlLog("Intervals.icu 请求构造失败：" + err.Error())
			return 0
		}
		req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("API_KEY:"+key)))
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", browserUA)
		req.Close = true
		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			cancel()
			if attempt == 0 {
				time.Sleep(2 * time.Second)
				continue
			}
			dlLog("Intervals.icu 拉取失败：" + err.Error())
			return 0
		}
		b, _ = io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		cancel()
		break
	}
	if resp == nil {
		return 0
	}
	if resp.StatusCode != 200 {
		dlLog(fmt.Sprintf("Intervals.icu 拉取失败：HTTP %d", resp.StatusCode))
		return 0
	}
	var recs []any
	if json.Unmarshal(b, &recs) != nil {
		dlLog("Intervals.icu 拉取失败：返回不是列表")
		return 0
	}
	written := 0
	for _, x := range recs {
		rec := asM(x)
		day := toStr(rec["id"])
		if !reDay.MatchString(day) {
			continue
		}
		d, _ := time.Parse("2006-01-02", day)
		ts := isoSec(time.Date(d.Year(), d.Month(), d.Day(), 8, 0, 0, 0, tz))
		for metric, v := range icuToMetrics(rec) {
			if addHealth(metric, ts, v, "") == nil {
				written++
			}
		}
	}
	if written > 0 {
		dlLog(fmt.Sprintf("Intervals.icu 同步：%d 条指标", written))
	}
	return written
}

/* ---------------- 清理 ---------------- */

func pruneLive(keepDays int) {
	db, err := requireDB()
	if err != nil {
		return
	}
	cutoff := time.Now().In(loc).AddDate(0, 0, -keepDays).Format("2006-01-02")
	dlWriteMu.Lock()
	defer dlWriteMu.Unlock()
	_, _ = db.Exec("DELETE FROM live WHERE day < ?", cutoff)
}

func pruneHealthLive(keepDays int) {
	db, err := requireDB()
	if err != nil {
		return
	}
	cutoff := isoSec(time.Now().In(loc).AddDate(0, 0, -keepDays))
	dlWriteMu.Lock()
	defer dlWriteMu.Unlock()
	_, _ = db.Exec("DELETE FROM health_metrics WHERE metric = 'heart_rate_live' AND ts < ?", cutoff)
}

func pruneViewers(keepHours int) {
	db, err := requireDB()
	if err != nil {
		return
	}
	cutoff := time.Now().In(loc).Add(-time.Duration(keepHours) * time.Hour).Format("2006-01-02T15:04:05")
	dlWriteMu.Lock()
	defer dlWriteMu.Unlock()
	_, _ = db.Exec("DELETE FROM viewers WHERE ts < ?", cutoff)
}

/* ---------------- 定时任务（scheduler_loop） ---------------- */

var weekdayAbbr = []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}

// pyWeekNum：strftime("%W")（以周一为一周开始，第一个周一之前是第 0 周）
func pyWeekNum(t time.Time) int {
	yd := t.YearDay() - 1
	wd := (int(t.Weekday()) + 6) % 7
	return (yd + 7 - wd) / 7
}

// hasPendingInbox：inbox 里有没有已经结束的日期（昨天及以前）等着生成日报
func hasPendingInbox() bool {
	if dataDir == "" {
		return false
	}
	files, _ := filepath.Glob(dataPath("inbox", "*.json"))
	today := todayKey()
	for _, f := range files {
		day := strings.TrimSuffix(filepath.Base(f), ".json")
		if reDay.MatchString(day) && day < today {
			return true
		}
	}
	return false
}

var (
	inboxWake  = make(chan struct{}, 1)
	icuRunning atomic.Bool
)

// wakeInbox：收到已结束日期的 ActivityWatch 导出后，立即唤醒调度器（无需干等 10 分钟）
func wakeInbox() {
	select {
	case inboxWake <- struct{}{}:
	default:
	}
}

func startScheduler() {
	go func() {
		done := map[string]bool{}
		var icuLast, inboxLast, tgRetryLast time.Time
		inboxSignal := false
		for {
			func() {
				defer func() {
					if r := recover(); r != nil {
						dlLog(fmt.Sprintf("调度线程出错：%v", r))
					}
				}()
				reloadStatusTextsIfChanged()
				cfg := dlCfg()
				now := time.Now().In(loc)
				hm := now.Format("15:04")
				dailyTime := or(dStr(cfg, "analysis", "daily_time"), "00:10")
				k := "d:" + now.Format("2006-01-02")
				if hm >= dailyTime && !done[k] {
					done[k] = true
					inboxSignal = false
					inboxLast = time.Now()
					dlLog("定时任务：处理 inbox")
					runLock.Lock()
					runPending(false, true)
					runLock.Unlock()
					pruneLive(90)
					pruneHealthLive(30)
					pruneViewers(24)
				} else if hm >= dailyTime && (inboxSignal || time.Since(inboxLast) > 10*time.Minute) && hasPendingInbox() {
					// 电脑过点才开机上传昨天的数据时，收到导出立即触发，无需再等 10 分钟或 24 小时
					inboxSignal = false
					inboxLast = time.Now()
					dlLog("定时任务：发现待处理 inbox")
					runLock.Lock()
					runPending(false, true)
					runLock.Unlock()
				}
				if dTruthy(cfg, "telegram", "enabled") && dTruthy(cfg, "telegram", "send_daily") && time.Since(tgRetryLast) > 15*time.Minute {
					if len(listUnsentDailyReports(3)) > 0 {
						tgRetryLast = time.Now()
						runLock.Lock()
						retryUnsentTelegram(3)
						runLock.Unlock()
					}
				}
				if parts := strings.Fields(or(dStr(cfg, "analysis", "weekly_time"), "Mon 00:40")); len(parts) == 2 {
					if hm >= parts[1] && weekdayAbbr[now.Weekday()] == parts[0] {
						k := fmt.Sprintf("w:%d-%02d", now.Year(), pyWeekNum(now))
						if !done[k] {
							done[k] = true
							dlLog("定时任务：周报")
							runLock.Lock()
							runWeekly()
							runLock.Unlock()
						}
					}
				}
				if dTruthy(cfg, "health", "icu", "enabled") {
					every := time.Duration(maxInt(5, dInt(cfg, 30, "health", "icu", "poll_min"))) * time.Minute
					if time.Since(icuLast) > every && icuRunning.CompareAndSwap(false, true) {
						icuLast = time.Now()
						go func() {
							defer icuRunning.Store(false)
							defer func() {
								if r := recover(); r != nil {
									dlLog(fmt.Sprintf("Intervals.icu 同步出错：%v", r))
								}
							}()
							icuSync()
						}()
					}
				}
				if len(done) > 50 {
					done = map[string]bool{}
				}
			}()
			select {
			case <-inboxWake:
				inboxSignal = true
			case <-time.After(20 * time.Second):
			}
		}
	}()
}
