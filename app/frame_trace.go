package app

import "github.com/vivaui/viva/internal/frametrace"

// TraceFrameRetry records a frame retry in the current process's frame trace.
func TraceFrameRetry() { frametrace.Retry() }
