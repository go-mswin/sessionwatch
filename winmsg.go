package sessionwatch

import (
	"context"
	"fmt"
	"runtime"
)

// The Windows watcher, minus the Win32 calls (sessionwatch_windows.go): which
// message means what, and the life of the thread that owns the window. It is
// plain Go so that every system tests it.
//
// A window receives WM_WTSSESSION_CHANGE once it has called
// WTSRegisterSessionNotification, and WM_POWERBROADCAST once it has called
// RegisterSuspendResumeNotification with a window handle. Both are sent to the
// registered window, not broadcast, so a message-only window gets them.
// Whether a message-only window is also sent WM_ENDSESSION is not documented
// (learn.microsoft.com, WM_ENDSESSION); Shutdown is therefore expected from
// WTS_SESSION_LOGOFF, and the WM_ENDSESSION mapping is a bonus, not relied upon.

// Window messages and their wParam values (winuser.h, wtsapi32.h).
const (
	wmClose            = 0x0010
	wmDestroy          = 0x0002
	wmEndSession       = 0x0016
	wmPowerBroadcast   = 0x0218
	wmWTSSessionChange = 0x02B1

	wtsSessionLogoff = 0x6
	wtsSessionLock   = 0x7
	wtsSessionUnlock = 0x8

	pbtAPMSuspend         = 0x4
	pbtAPMResumeAutomatic = 0x12
)

// eventOf says what a window message means, or false for anything else.
// PBT_APMRESUMESUSPEND is ignored on purpose: it follows RESUMEAUTOMATIC only
// when the user acts, so reporting both would report one wake twice.
func eventOf(msg uint32, wParam uintptr) (Event, bool) {
	switch {
	case msg == wmWTSSessionChange && wParam == wtsSessionLock:
		return Lock, true
	case msg == wmWTSSessionChange && wParam == wtsSessionUnlock:
		return Unlock, true
	case msg == wmWTSSessionChange && wParam == wtsSessionLogoff:
		return Shutdown, true
	case msg == wmPowerBroadcast && wParam == pbtAPMSuspend:
		return Sleep, true
	case msg == wmPowerBroadcast && wParam == pbtAPMResumeAutomatic:
		return Resume, true
	case msg == wmEndSession && uint32(wParam) != 0: // BOOL: the session is really ending
		return Shutdown, true
	}
	return "", false
}

// nativeWindow is a hidden message-only window, as the Win32 calls make it. All
// its methods run on the thread that created it, except Stop.
type nativeWindow interface {
	// Register subscribes the window to the session and the power
	// notifications.
	Register() error
	// Pump runs the message loop until Stop.
	Pump() error
	// Stop ends the loop; any thread may call it.
	Stop()
	// Destroy releases the window.
	Destroy()
}

// createWindow makes a window whose messages go to handle.
type createWindow func(handle func(msg uint32, wParam uintptr)) (nativeWindow, error)

// eventBuffer is the capacity of the channel Watch returns.
const eventBuffer = 16

// watchWindow runs the window and its message loop on a goroutine locked to one
// OS thread (a window belongs to the thread that made it), and returns once the
// subscriptions are in place. The returned channel is closed when ctx ends.
func watchWindow(ctx context.Context, create createWindow) (<-chan Event, error) {
	out := make(chan Event, eventBuffer)
	var w nativeWindow
	ready := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(out)
		var err error
		w, err = create(func(msg uint32, wParam uintptr) {
			if e, ok := eventOf(msg, wParam); ok {
				select {
				case out <- e:
				default: // the reader is 16 events behind: never block the window
				}
			}
		})
		if err != nil {
			ready <- fmt.Errorf("window: %w", err)
			return
		}
		defer w.Destroy()
		if err := w.Register(); err != nil {
			ready <- fmt.Errorf("register: %w", err)
			return
		}
		ready <- nil
		if err := w.Pump(); err != nil {
			Logf("sessionwatch: message loop ended: %v", err)
		}
	}()
	if err := <-ready; err != nil {
		return nil, err
	}
	Logf("sessionwatch: Windows session and power notifications")
	go func() {
		<-ctx.Done()
		w.Stop()
	}()
	return out, nil
}
