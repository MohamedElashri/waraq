package main

import (
	"math"
	"time"

	qt "github.com/mappu/miqt/qt6"
)

const (
	defaultSyncMinutes = 15
	manualSync         = -1
)

var syncIntervals = []struct {
	label   string
	minutes int
}{
	{"Manual only", manualSync},
	{"Every 5 minutes", 5},
	{"Every 10 minutes", 10},
	{"Every 15 minutes", 0},
	{"Every 30 minutes", 30},
	{"Every hour", 60},
}

func syncInterval(value int) int {
	for _, entry := range syncIntervals {
		if entry.minutes == value {
			return value
		}
	}
	return 0
}

func notificationMinimum(value int) int {
	if value <= 1 {
		return 0
	}
	return min(value, math.MaxInt32)
}

func (s *shell) applySyncPreferences(minutes, minimum int) {
	s.syncMinutes, s.notificationMin = syncInterval(minutes), notificationMinimum(minimum)
	s.updateSyncTimer()
}

func (s *shell) updateSyncTimer() {
	minutes := s.syncMinutes
	if minutes <= 0 {
		minutes = defaultSyncMinutes
	}
	duration := time.Duration(minutes) * time.Minute
	wakeInterval := duration
	if s.syncMinutes == manualSync {
		wakeInterval = 0
	}
	now := time.Now()
	s.wake.configure(s.session, wakeInterval, now)
	if s.session == nil || s.session.client == nil {
		s.syncTimer.Stop()
		return
	}
	interval := int(duration.Milliseconds())
	if !s.syncTimer.IsActive() || s.syncTimer.Interval() != interval {
		s.syncTimer.Start(interval)
		s.wake.schedule(now)
	}
}

// Keep application update checks independent of the FreshRSS refresh choice.
func (s *shell) periodicRefresh() {
	s.periodicRefreshAt(time.Now())
}

func (s *shell) periodicRefreshAt(now time.Time) {
	if s.syncMinutes != manualSync && !now.Before(s.wake.timerNotBefore) {
		s.wake.timerNotBefore = time.Time{}
		if c := s.session; c != nil && c.canLoadRemote() {
			s.wake.schedule(now)
		}
		s.syncNow()
	}
	s.checkUpdates(false)
}

func (s *shell) syncPreferenceFields(form *qt.QFormLayout, notify *qt.QCheckBox, changed func()) func() (int, int) {
	labels := make([]string, len(syncIntervals))
	current := syncInterval(s.syncMinutes)
	var selected string
	for i, entry := range syncIntervals {
		labels[i] = entry.label
		if entry.minutes == current {
			selected = entry.label
		}
	}
	interval := settingsChoice(form, "Automatic &refresh", labels, selected)
	interval.SetEnabled(notify.IsEnabled())
	interval.OnCurrentIndexChanged(func(int) { changed() })

	minimum := qt.NewQSpinBox2()
	minimum.SetRange(1, math.MaxInt32)
	minimum.SetValue(max(1, s.notificationMin))
	minimum.SetAccessibleName("Minimum new unread articles")
	minimum.SetToolTip("Minimum number of new unread articles in a refresh before showing a notification.")
	form.AddRow3("Minimum new &unread articles", minimum.QWidget)
	updateMinimum := func(on bool) { minimum.SetEnabled(notify.IsEnabled() && on) }
	updateMinimum(notify.IsChecked())
	notify.OnToggled(updateMinimum)
	minimum.OnValueChanged(func(int) { changed() })
	return func() (int, int) {
		return syncIntervals[interval.CurrentIndex()].minutes, notificationMinimum(minimum.Value())
	}
}
