package gui

import (
	"runtime"
)

// leastAlloc is the least TotalAlloc of five calls of measure, each read
// on its own after prep: TotalAlloc is the whole process's, so another
// goroutine's burst lands in one round, not in all five (#5244). A cost
// in every round, like a copy of os.Environ, still counts (#8886).
func leastAlloc(prep, measure func()) uint64 {
	least := ^uint64(0)
	for range 5 {
		prep()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		measure()
		runtime.ReadMemStats(&after)
		least = min(least, after.TotalAlloc-before.TotalAlloc)
	}
	return least
}
