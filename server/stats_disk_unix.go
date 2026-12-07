//go:build !windows

package main

import "syscall"

func statfsUsage(path string) (total, free float64, ok bool) {
	var st syscall.Statfs_t
	if syscall.Statfs(path, &st) != nil {
		return 0, 0, false
	}
	total = float64(st.Blocks) * float64(st.Bsize)
	free = float64(st.Bavail) * float64(st.Bsize)
	return total, free, total > 0
}
