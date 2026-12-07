package main

import (
	"sync"
	"testing"
	"time"
)

func TestStateCloneConcurrentSave(t *testing.T) {
	origData := dataDirFn
	dir := t.TempDir()
	dataDirFn = func() string { return dir }
	defer func() { dataDirFn = origData }()

	st := &State{AWDone: map[string]string{"2026-12-05": "ok"}}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				mu.Lock()
				st.AWDone["2026-12-06"] = time.Now().Format(time.RFC3339Nano)
				cp := st.clone()
				mu.Unlock()
				saveState(cp)
			}
		}(i)
	}
	wg.Wait()
}
