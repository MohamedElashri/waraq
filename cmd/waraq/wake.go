package main

import (
	"context"
	"time"

	"github.com/godbus/dbus/v5"
	qt "github.com/mappu/miqt/qt6"
	"github.com/mappu/miqt/qt6/mainthread"
)

const (
	logindService = "org.freedesktop.login1"
	logindManager = logindService + ".Manager"
	logindPath    = "/org/freedesktop/login1"
)

type wakeRefresh struct {
	account        *session
	interval       time.Duration
	next           time.Time
	timerNotBefore time.Time
}

func (w *wakeRefresh) configure(c *session, interval time.Duration, now time.Time) {
	if c == nil || interval == 0 {
		*w = wakeRefresh{}
		return
	}
	if w.account == c && w.interval == interval {
		return
	}
	*w = wakeRefresh{account: c, interval: interval}
	if c.client == nil && c.lastSync > 0 {
		if last := time.Unix(c.lastSync, 0); last.Before(now) {
			now = last
		}
	}
	w.schedule(now)
}

func (w *wakeRefresh) schedule(now time.Time) {
	if w.interval > 0 {
		// The wall clock includes time spent asleep, unlike the timer's
		// monotonic clock on Linux.
		w.next = now.Round(0).Add(w.interval)
	}
}

func (s *shell) refreshAfterWake(now time.Time) {
	c, w := s.session, &s.wake
	if c == nil || c != w.account || c.ctx == nil || c.ctx.Err() != nil || s.syncMinutes == manualSync || w.next.IsZero() || now.Before(w.next) {
		return
	}
	w.schedule(now)
	if s.syncTimer.IsActive() {
		// A posted timeout from before the restart can have the same ID
		// as the new timer. Ignore it until this precise timer is due.
		w.timerNotBefore = time.Now().Add(w.interval)
		s.syncTimer.SetTimerType(qt.PreciseTimer)
		s.syncTimer.Start(int(w.interval.Milliseconds()))
	}
	age := now.Sub(time.Unix(c.lastSync, 0))
	if c.syncing != nil || c.editing || (c.lastSync > 0 && age >= 0 && age < w.interval) {
		return
	}
	if c.canLoadRemote() {
		s.syncNow()
	} else if !s.signIn.IsVisible() {
		s.reconnectSaved()
	}
}

func isWakeSignal(signal *dbus.Signal) bool {
	if signal == nil || signal.Path != logindPath || signal.Name != logindManager+".PrepareForSleep" || len(signal.Body) != 1 {
		return false
	}
	preparing, ok := signal.Body[0].(bool)
	return ok && !preparing
}

// Missing logind or access to the system bus leaves periodic refresh intact.
// The private connection is owned by this watcher and closes on cancellation.
func (s *shell) watchWakeRefresh() context.CancelFunc {
	ctx, stop := context.WithCancel(context.Background())
	go func() {
		conn, err := dbus.ConnectSystemBus(dbus.WithContext(ctx))
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		signals := make(chan *dbus.Signal, 4)
		conn.Signal(signals)
		matchCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err = conn.AddMatchSignalContext(matchCtx,
			dbus.WithMatchSender(logindService),
			dbus.WithMatchObjectPath(logindPath),
			dbus.WithMatchInterface(logindManager),
			dbus.WithMatchMember("PrepareForSleep"))
		cancel()
		if err != nil {
			return
		}
		for {
			select {
			case <-ctx.Done():
				return
			case signal, open := <-signals:
				if !open {
					return
				}
				if isWakeSignal(signal) {
					mainthread.Start(func() {
						if ctx.Err() == nil {
							s.refreshAfterWake(time.Now())
						}
					})
				}
			}
		}
	}()
	return stop
}
