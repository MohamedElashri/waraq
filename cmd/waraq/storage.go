package main

import (
	"context"
	"errors"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/store"
)

func (s *shell) showCacheStorage() {
	db := s.db
	if db == nil {
		return
	}
	d := qt.NewQDialog(s.settingsParent())
	d.SetAttribute(qt.WA_DeleteOnClose)
	d.SetWindowTitle("Cache Storage")
	d.SetWindowModality(qt.ApplicationModal)
	ctx, stop := context.WithCancel(context.Background())
	d.OnFinished(func(int) { stop() })
	d.OnDestroyed(stop)

	unit := d.FontMetrics().LineSpacing()
	layout := qt.NewQVBoxLayout(d.QWidget)
	layout.SetContentsMargins(unit, unit, unit, unit)
	layout.SetSpacing(unit / 2)
	intro := qt.NewQLabel3("Storage used by all accounts on this device.")
	intro.SetWordWrap(true)
	layout.AddWidget(intro.QWidget)
	form := settingsForm(layout, unit)
	sizeRow := func(label string) *qt.QLabel {
		value := qt.NewQLabel3("-")
		form.AddRow3(label, value.QWidget)
		return value
	}
	articles := sizeRow("Feed article content")
	reader := sizeRow("Full Reader View content")
	images := sizeRow("Cached images")
	database := sizeRow("Total database size")
	database.SetToolTip("Includes SQLite overhead and any journal files.")

	hint := qt.NewQLabel3("Compacting reclaims space freed by cache cleanup. It can temporarily use extra disk space.")
	hint.SetWordWrap(true)
	layout.AddWidget(hint.QWidget)
	status := qt.NewQLabel2()
	status.SetWordWrap(true)
	layout.AddWidget(status.QWidget)
	progress := qt.NewQProgressBar2()
	progress.SetRange(0, 0)
	progress.SetAccessibleName("Cache storage progress")
	layout.AddWidget(progress.QWidget)

	buttons := qt.NewQDialogButtonBox4(qt.QDialogButtonBox__Close)
	compact := buttons.AddButton2("&Compact Database", qt.QDialogButtonBox__ActionRole)
	cancel := buttons.AddButton2("Cancel Compaction", qt.QDialogButtonBox__ActionRole)
	closeButton := buttons.Button(qt.QDialogButtonBox__Close)
	buttons.OnRejected(d.Reject)
	layout.AddWidget(buttons.QWidget)

	var stopCompaction context.CancelFunc
	cancelCompaction := func() {
		if stopCompaction != nil {
			cancel.SetEnabled(false)
			status.SetText("Canceling compaction...")
			stopCompaction()
		}
	}
	cancel.OnClicked(cancelCompaction)
	d.OnReject(func(super func()) {
		if stopCompaction != nil {
			cancelCompaction()
			return
		}
		super()
	})
	d.OnCloseEvent(func(super func(*qt.QCloseEvent), event *qt.QCloseEvent) {
		if stopCompaction != nil {
			event.Ignore()
			cancelCompaction()
			return
		}
		super(event)
	})

	type result struct {
		usage      store.CacheUsage
		compactErr error
	}
	load := func(compacting bool) {
		jobCtx := ctx
		status.SetText("Measuring cache storage...")
		if compacting {
			jobCtx, stopCompaction = context.WithCancel(ctx)
			status.SetText("Compacting the database...")
		}
		progress.Show()
		compact.SetEnabled(false)
		closeButton.SetEnabled(!compacting)
		cancel.SetVisible(compacting)
		cancel.SetEnabled(compacting)
		if compacting {
			cancel.SetFocus()
		}
		backgroundTask(ctx, func(ctx context.Context) (result, error) {
			var data result
			if compacting {
				data.compactErr = db.Compact(jobCtx)
			}
			var err error
			data.usage, err = db.CacheUsage(ctx)
			return data, err
		}, func(data result, err error) {
			if stopCompaction != nil {
				stopCompaction()
				stopCompaction = nil
			}
			progress.Hide()
			cancel.Hide()
			compact.SetEnabled(true)
			closeButton.SetEnabled(true)
			if err == nil {
				locale := qt.NewQLocale()
				defer locale.Delete()
				articles.SetText(locale.FormattedDataSize(data.usage.ArticleBytes))
				reader.SetText(locale.FormattedDataSize(data.usage.ReaderBytes))
				images.SetText(locale.FormattedDataSize(data.usage.ImageBytes))
				database.SetText(locale.FormattedDataSize(data.usage.DatabaseBytes))
			}
			switch {
			case errors.Is(data.compactErr, context.Canceled):
				status.SetText("Compaction stopped.")
			case errors.Is(data.compactErr, store.ErrStorageBusy):
				status.SetText("The database is in use. Try compaction again in a moment.")
			case data.compactErr != nil:
				status.SetText("Could not compact the database. Check available disk space and try again.")
			case compacting && err != nil:
				status.SetText("Database compacted. Reopen this dialog to refresh storage sizes.")
			case err != nil:
				status.SetText("Could not measure cache storage. Reopen this dialog to try again.")
			case compacting:
				status.SetText("Database compacted.")
			default:
				status.Clear()
			}
		})
	}
	compact.OnClicked(func() { load(true) })
	load(false)
	d.Resize(unit*23, d.SizeHint().Height())
	d.Show()
}
