package main

import (
	"sync"
	"testing"
	"time"
)

// 验证真实 Agent 多协程并发上报、切暂停、改设置、拉快照与存状态无数据竞争
func TestAgentConcurrentOperationsNoRace(t *testing.T) {
	a, _, _, _ := pairedAgent(t)
	var wg sync.WaitGroup

	wg.Add(4)
	go func() {
		defer wg.Done()
		for i := 0; i < 15; i++ {
			a.reportOnce()
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 15; i++ {
			a.statsOnce()
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 15; i++ {
			if i%2 == 0 {
				a.setPause(time.Now().Add(time.Minute))
			} else {
				a.setPause(time.Time{})
			}
			a.SetPendingPair("https://example.com", "ABCD-EFGH")
			a.ClearPendingPair()
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 15; i++ {
			cfg, st := a.snapshot()
			if cfg == nil || st.Kind == "" {
				t.Errorf("unexpected empty snapshot: cfg=%v kind=%q", cfg, st.Kind)
			}
			_ = a.updateConfig(func(c *Config) { c.Report.IdleMin = 10 + (i % 5) })
		}
	}()

	wg.Wait()
	_, st := a.snapshot()
	if !st.Paired {
		t.Fatal("agent lost paired status during concurrent operations")
	}
}
