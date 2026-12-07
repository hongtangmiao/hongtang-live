//go:build windows

package main

func statfsUsage(path string) (total, free float64, ok bool) {
	return 0, 0, false
}
