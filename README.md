# sessionwatch

Pure-Go (`CGO_ENABLED=0`) Windows session lock/unlock and power
(suspend/resume/logoff) notifications, as a channel of events. Extracted from
theca's `internal/lockwatch`; peer of
[go-macos/sessionwatch](https://github.com/go-macos/sessionwatch).

```go
ch, err := sessionwatch.Watch(ctx)
if errors.Is(err, sessionwatch.ErrUnsupported) { /* not Windows */ }
for e := range ch {
    switch e {
    case sessionwatch.Lock, sessionwatch.Sleep, sessionwatch.Shutdown:
        closeTheVault()
    }
}
```

| Event | Source |
| --- | --- |
| `Lock` / `Unlock` | `WM_WTSSESSION_CHANGE`, `WTS_SESSION_LOCK` / `WTS_SESSION_UNLOCK` |
| `Shutdown` | `WTS_SESSION_LOGOFF`; also `WM_ENDSESSION` with `wParam` TRUE if the window is sent it |
| `Sleep` | `WM_POWERBROADCAST`, `PBT_APMSUSPEND` |
| `Resume` | `PBT_APMRESUMEAUTOMATIC` (sent on every resume; `PBT_APMRESUMESUSPEND` is ignored so one wake is one event) |

A hidden message-only window (via [go-mswin/win32](https://github.com/go-mswin/win32))
is registered with `WTSRegisterSessionNotification(NOTIFY_FOR_THIS_SESSION)` and
`RegisterSuspendResumeNotification`. `Watch` returns once both subscriptions are
in place; a failure is an error (a caller guarding a secret fails closed). The
channel holds 16 events, never blocks the window procedure, and is closed when
`ctx` ends. Every symbol exists on every platform; elsewhere (and on 32-bit
Windows) `Watch` returns `ErrUnsupported`.

## References (opened)

- [WTSRegisterSessionNotification](https://learn.microsoft.com/en-us/windows/win32/api/wtsapi32/nf-wtsapi32-wtsregistersessionnotification): notifications go only to windows that registered; unregister before destroying the window.
- [WM_POWERBROADCAST](https://learn.microsoft.com/en-us/windows/win32/power/wm-powerbroadcast): `PBT_APMSUSPEND` 0x4, `PBT_APMRESUMEAUTOMATIC` 0x12 (every resume), `PBT_APMRESUMESUSPEND` 0x7.
- [WM_ENDSESSION](https://learn.microsoft.com/en-us/windows/win32/shutdown/wm-endsession): `wParam` TRUE when the session is ending.
- `WM_WTSSESSION_CHANGE` values (`WTS_SESSION_LOGOFF` 0x6, `LOCK` 0x7, `UNLOCK` 0x8) are taken from theca's tested source (wtsapi32.h).

## Tested

The portable half (message mapping, thread/loop lifecycle, non-blocking
delivery) is gated at 100 % coverage on Linux. On `windows-latest` CI the real
window and both real subscriptions are created and the messages are posted to
it. Not tested: the system itself sending the messages when a real session
locks or suspends; that needs an interactive session.

BSD-3-Clause.
