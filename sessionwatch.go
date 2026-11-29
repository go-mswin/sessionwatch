// Package sessionwatch tells a process when the person at a Windows machine has
// stepped away or come back: the session was locked or unlocked, the machine is
// going to sleep or has woken, or the session is ending. A program that holds
// something unlocked (a decrypted container, an open vault, a mounted volume)
// closes it on Lock, Sleep or Shutdown.
//
// It owns a hidden message-only window and subscribes it, through go-mswin/win32,
// to WTSRegisterSessionNotification (WM_WTSSESSION_CHANGE) and
// RegisterSuspendResumeNotification (WM_POWERBROADCAST). Pure Go, CGO_ENABLED=0.
//
// Every symbol exists on every platform; where there is no Windows source
// (any other system, or 32-bit Windows) Watch returns ErrUnsupported, so a
// cross-platform consumer needs no build tags.
package sessionwatch

import (
	"context"
	"errors"
	"fmt"
	"io"
)

// Event is what happened to the session.
type Event string

// The events Watch delivers.
const (
	// Lock: the session was locked (WTS_SESSION_LOCK).
	Lock Event = "lock"
	// Unlock: the session was unlocked (WTS_SESSION_UNLOCK).
	Unlock Event = "unlock"
	// Sleep: the machine is about to suspend (PBT_APMSUSPEND).
	Sleep Event = "sleep"
	// Resume: the machine woke (PBT_APMRESUMEAUTOMATIC).
	Resume Event = "resume"
	// Shutdown: the session is ending (WTS_SESSION_LOGOFF, or WM_ENDSESSION
	// with its wParam TRUE if the window is sent it).
	Shutdown Event = "shutdown"
)

// ErrUnsupported is returned where no session or power source is implemented.
var ErrUnsupported = errors.New("sessionwatch: no session or power notification on this system")

// Logf says which source is active. It is silent by default.
var Logf = func(format string, args ...any) {}

// LogTo makes Logf write one line per message to w.
func LogTo(w io.Writer) {
	Logf = func(format string, args ...any) {
		fmt.Fprintf(w, format+"\n", args...)
	}
}

// Watch returns a channel that receives an Event for every lock, unlock, sleep,
// resume and session end, and is closed when ctx ends (or if the message loop
// dies). It returns once the subscriptions are in place: a window that could not
// be made or registered is an error, which a caller that guards a secret treats
// as "no detection" and fails closed on.
//
// The channel holds 16 events. The window procedure never blocks (a blocked one
// freezes the session's notifications), so a reader that falls further behind
// than that loses the newest events.
func Watch(ctx context.Context) (<-chan Event, error) { return watch(ctx) }
