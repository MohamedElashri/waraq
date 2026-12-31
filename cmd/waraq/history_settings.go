package main

import (
	"context"
	"fmt"
	"math"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/store"
)

func historySummary(limit store.HistoryLimit) string {
	switch {
	case limit.Count == 1:
		return "Latest read article"
	case limit.Count > 1:
		return fmt.Sprintf("Latest %d read articles", limit.Count)
	case limit.Days == 1:
		return "Today"
	case limit.Days > 1:
		return fmt.Sprintf("Last %d days", limit.Days)
	default:
		return "Everything in FreshRSS"
	}
}

func (s *shell) showHistorySettings() {
	parent := s.QWidget
	if s.signIn.IsVisible() {
		parent = s.signIn.QWidget
	}
	d := qt.NewQDialog(parent)
	d.SetAttribute(qt.WA_DeleteOnClose)
	d.SetWindowTitle("Article History")
	layout := qt.NewQVBoxLayout(d.QWidget)
	unit := d.FontMetrics().LineSpacing()
	layout.SetSpacing(unit)
	layout.SetSizeConstraint(qt.QLayout__SetFixedSize)
	form := qt.NewQFormLayout2()
	fields := newHistoryFields(form, s.historyLimit)
	layout.AddLayout(form.QLayout)
	fields.info.SetFixedWidth(23 * unit)
	layout.AddWidget(fields.info.QWidget)
	buttons := qt.NewQDialogButtonBox4(qt.QDialogButtonBox__Ok | qt.QDialogButtonBox__Cancel)
	buttons.OnRejected(d.Reject)
	buttons.OnAccepted(func() {
		if err := s.applyHistoryLimit(fields.limit()); err != nil {
			fields.info.SetText("Could not save article history settings. Check the local library and try again.")
			return
		}
		d.Accept()
	})
	layout.AddWidget(buttons.QWidget)
	d.Open()
}

type historyFields struct {
	mode   *qt.QComboBox
	amount *qt.QSpinBox
	info   *qt.QLabel
}

func newHistoryFields(form *qt.QFormLayout, current store.HistoryLimit) historyFields {
	mode := qt.NewQComboBox2()
	mode.SetAccessibleName("Article history")
	mode.AddItems([]string{"Everything in FreshRSS", "By read article count", "By publication date"})
	form.AddRow3("Article &history", mode.QWidget)
	amount := qt.NewQSpinBox2()
	amount.SetRange(1, math.MaxInt32)
	amount.SetAccessibleName("History limit")
	form.AddRow(nil, amount.QWidget)
	info := qt.NewQLabel2()
	info.SetWordWrap(true)
	count, days := current.Count, current.Days
	if count == 0 {
		count = 1000
	}
	if days == 0 {
		days = 30
	}
	amount.OnValueChanged(func(value int) {
		if mode.CurrentIndex() == 1 {
			count = value
		} else if mode.CurrentIndex() == 2 {
			days = value
		}
	})
	change := func(index int) {
		amount.SetVisible(index != 0)
		detail := "Download and keep all available articles for offline reading. Large libraries can take time and disk space."
		if index != 0 {
			detail = "Older read articles are removed from this device on sync or restart. Unread, starred and unsynced articles are always kept."
			if index == 1 {
				amount.SetSuffix(" articles")
				amount.SetValue(count)
			} else {
				amount.SetSuffix(" days")
				amount.SetValue(days)
				detail = "Includes today in local time. " + detail
			}
		}
		info.SetText(detail + " This setting applies to all accounts.")
	}
	if current.Count != 0 {
		mode.SetCurrentIndex(1)
	}
	if current.Days != 0 {
		mode.SetCurrentIndex(2)
	}
	change(mode.CurrentIndex())
	mode.OnCurrentIndexChanged(change)
	return historyFields{mode, amount, info}
}

func (f historyFields) limit() store.HistoryLimit {
	switch f.mode.CurrentIndex() {
	case 1:
		return store.HistoryLimit{Count: f.amount.Value()}
	case 2:
		return store.HistoryLimit{Days: f.amount.Value()}
	default:
		return store.HistoryLimit{}
	}
}

func (s *shell) applyHistoryLimit(limit store.HistoryLimit) error {
	if s.historyLimit == limit {
		return nil
	}
	if s.db != nil {
		if err := s.db.SetHistoryLimit(context.Background(), limit); err != nil {
			return err
		}
	}
	s.changeHistoryLimit(limit)
	return nil
}

func (s *shell) changeHistoryLimit(limit store.HistoryLimit) {
	if s.historyLimit == limit {
		return
	}
	s.historyLimit = limit
	s.signIn.history.SetText(historySummary(limit) + "...")
	if c := s.session; c != nil {
		c.fullHead = ""
		if c.client != nil {
			c.download = newDownload(limit)
			c.download.reconcile = true
			s.runNext()
		}
	}
}
