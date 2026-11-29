package sessionwatch

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestEventOf(t *testing.T) {
	for _, c := range []struct {
		msg  uint32
		w    uintptr
		want Event
	}{
		{wmWTSSessionChange, wtsSessionLock, Lock},
		{wmWTSSessionChange, wtsSessionUnlock, Unlock},
		{wmWTSSessionChange, wtsSessionLogoff, Shutdown},
		{wmPowerBroadcast, pbtAPMSuspend, Sleep},
		{wmPowerBroadcast, pbtAPMResumeAutomatic, Resume},
		{wmEndSession, 1, Shutdown},
		{wmEndSession, 0, ""}, // the shutdown was cancelled
		{wmWTSSessionChange, 1, ""},
		{wmPowerBroadcast, 18 + 1, ""},
		{wmPowerBroadcast, 0x7, ""}, // PBT_APMRESUMESUSPEND: not reported
		{wmClose, wtsSessionLock, ""},
	} {
		got, ok := eventOf(c.msg, c.w)
		if got != c.want || ok != (c.want != "") {
			t.Errorf("eventOf(%#x,%d) = %q,%v, want %q", c.msg, c.w, got, ok, c.want)
		}
	}
}

type fakeWindow struct {
	regErr  error
	pumpErr error
	handle  func(uint32, uintptr)
	stop    chan struct{}
	once    sync.Once

	mu        sync.Mutex
	destroyed bool
}

func (f *fakeWindow) Register() error { return f.regErr }
func (f *fakeWindow) Pump() error {
	if f.pumpErr != nil {
		return f.pumpErr
	}
	<-f.stop
	return nil
}
func (f *fakeWindow) Stop() { f.once.Do(func() { close(f.stop) }) }
func (f *fakeWindow) Destroy() {
	f.mu.Lock()
	f.destroyed = true
	f.mu.Unlock()
}

func recv(t *testing.T, ch <-chan Event) Event {
	t.Helper()
	select {
	case e, ok := <-ch:
		if !ok {
			t.Fatal("channel closed")
		}
		return e
	case <-time.After(5 * time.Second):
		t.Fatal("no event")
	}
	return ""
}

func TestWatchWindowDelivers(t *testing.T) {
	var fw *fakeWindow
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch, err := watchWindow(ctx, func(h func(uint32, uintptr)) (nativeWindow, error) {
		fw = &fakeWindow{handle: h, stop: make(chan struct{})}
		return fw, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	fw.handle(wmClose, 0) // ignored
	fw.handle(wmWTSSessionChange, wtsSessionLock)
	fw.handle(wmWTSSessionChange, wtsSessionUnlock)
	fw.handle(wmPowerBroadcast, pbtAPMSuspend)
	fw.handle(wmPowerBroadcast, pbtAPMResumeAutomatic)
	fw.handle(wmWTSSessionChange, wtsSessionLogoff)
	for _, want := range []Event{Lock, Unlock, Sleep, Resume, Shutdown} {
		if got := recv(t, ch); got != want {
			t.Errorf("event = %q, want %q", got, want)
		}
	}
	cancel()
	select {
	case _, ok := <-ch:
		if ok {
			t.Error("an extra event arrived")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("channel not closed")
	}
	fw.mu.Lock()
	defer fw.mu.Unlock()
	if !fw.destroyed {
		t.Error("window not destroyed")
	}
}

// A reader that never reads must not block the window procedure.
func TestWatchWindowNeverBlocks(t *testing.T) {
	var fw *fakeWindow
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch, err := watchWindow(ctx, func(h func(uint32, uintptr)) (nativeWindow, error) {
		fw = &fakeWindow{handle: h, stop: make(chan struct{})}
		return fw, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		for i := 0; i < 3*eventBuffer; i++ {
			fw.handle(wmWTSSessionChange, wtsSessionLock)
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the handler blocked on a full channel")
	}
	if len(ch) != eventBuffer {
		t.Errorf("buffered = %d, want %d", len(ch), eventBuffer)
	}
}

func TestWatchWindowErrors(t *testing.T) {
	boom := errors.New("boom")
	if _, err := watchWindow(context.Background(), func(func(uint32, uintptr)) (nativeWindow, error) {
		// A usable window beside the error: only the guard stops the watch.
		return &fakeWindow{stop: make(chan struct{})}, boom
	}); !errors.Is(err, boom) {
		t.Errorf("create error: %v", err)
	}
	if _, err := watchWindow(context.Background(), func(func(uint32, uintptr)) (nativeWindow, error) {
		return &fakeWindow{regErr: boom, stop: make(chan struct{})}, nil
	}); !errors.Is(err, boom) {
		t.Errorf("register error: %v", err)
	}
}

func TestWatchWindowPumpEnds(t *testing.T) {
	ch, err := watchWindow(context.Background(), func(func(uint32, uintptr)) (nativeWindow, error) {
		return &fakeWindow{pumpErr: errors.New("loop"), stop: make(chan struct{})}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case _, ok := <-ch:
		if ok {
			t.Error("event from a dead loop")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("channel not closed after the loop ended")
	}
}
