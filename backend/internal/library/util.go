// @file util.go
// @description Small helpers of the library package: free disk space under a root and the calendar's order.
// Used by: routes.go.
package library

import (
	"sort"
	"syscall"
)

// freeBytes is the space left on the file system holding path.
func freeBytes(path string) (uint64, bool) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, false
	}
	return st.Bavail * uint64(st.Bsize), true
}

// sortCalendar orders items by date, then title, then episode.
func sortCalendar(items []CalendarItem) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Date != items[j].Date {
			return items[i].Date < items[j].Date
		}
		if items[i].Title != items[j].Title {
			return items[i].Title < items[j].Title
		}
		return items[i].Code < items[j].Code
	})
}
