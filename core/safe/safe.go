// Package safe provides panic containment for background goroutines.
//
// ForgeADE runs as a single desktop process. A panic in any goroutine that is
// not recovered will terminate the whole process, losing every terminal
// session, editor buffer and in-flight agent turn. Subsystems that talk to
// external CLIs (core/acp, core/agentsession) are especially exposed: a
// malformed wire message or a closed pipe can panic a long-lived read loop.
//
// This package is the shared home for that guard so `core/**` packages can use
// it without importing anything from the UI layer.
package safe

import (
	"log"
	"runtime"
)

// Go runs fn in a new goroutine and recovers panics so a single misbehaving
// background task cannot crash the process. The panic is logged with its stack
// under the supplied name so failures stay diagnosable.
//
// Use this instead of a bare `go func(){...}()` for any long-lived or
// fire-and-forget background work.
func Go(name string, fn func()) {
	go func() {
		defer Recover(name)
		fn()
	}()
}

// Recover returns a deferred function that recovers a panic and logs it with
// the goroutine stack. Call it at the top of a goroutine body:
//
//	go func() {
//		defer safe.Recover("acp-read-loop")
//		// ...
//	}()
//
// It is a no-op when no panic is in flight, so it is safe to use
// unconditionally.
func Recover(name string) {
	if r := recover(); r != nil {
		log.Printf("[safe] %s panicked: %v\n%s", name, r, stack())
	}
}

// stack returns the current goroutine's stack for panic logs.
func stack() string {
	buf := make([]byte, 8192)
	n := runtime.Stack(buf, false)
	return string(buf[:n])
}
