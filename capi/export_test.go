//go:build darwin || linux || windows

package capi

// LiveBorrowPinsForTest reports how many C-visible snapshots and callback
// event structs are currently pinned. Tests use it to prove every exit path
// releases what it acquired.
func LiveBorrowPinsForTest() int64 { return liveBorrowPins.Load() }
