package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	qt "github.com/mappu/miqt/qt6"
	"github.com/mappu/miqt/qt6/mainthread"

	"waraq/internal/freshrss"
	"waraq/internal/opml"
)

type opmlPreview struct {
	feeds                        []opml.Feed
	duplicates, invalid, unknown int
}

func loadOPMLPreview(ctx context.Context, client *freshrss.Client, path string) (opmlPreview, error) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return opmlPreview{}, errors.New("choose a local OPML file")
	}
	file, err := os.Open(path)
	if err != nil {
		return opmlPreview{}, errors.New("could not open the OPML file")
	}
	defer func() { _ = file.Close() }()
	feeds, invalid, err := opml.Read(file)
	if err != nil {
		return opmlPreview{}, err
	}
	subs, err := client.Subscriptions(ctx)
	if err != nil {
		return opmlPreview{}, fmt.Errorf("could not check the FreshRSS subscription list: %w", err)
	}
	known, unknown := subscriptionAddresses(subs)
	p := opmlPreview{invalid: invalid, unknown: unknown}
	for _, feed := range feeds {
		key := opml.URLKey(feed.URL)
		if known[key] {
			p.duplicates++
			continue
		}
		known[key] = true
		p.feeds = append(p.feeds, feed)
	}
	return p, nil
}

func subscriptionAddresses(subs []freshrss.Subscription) (map[string]bool, int) {
	known := make(map[string]bool, len(subs))
	unknown := 0
	for _, sub := range subs {
		if key := opml.URLKey(subscriptionAddress(sub)); key != "" {
			known[key] = true
		} else {
			unknown++
		}
	}
	return known, unknown
}

func (s *shell) previewOPML(c *session, path string) *qt.QDialog {
	dialog := qt.NewQDialog(s.QWidget)
	dialog.SetAttribute(qt.WA_DeleteOnClose)
	dialog.SetWindowTitle("Import OPML")
	layout := qt.NewQVBoxLayout(dialog.QWidget)
	status := qt.NewQLabel3("Checking the file and your FreshRSS subscriptions...")
	status.SetTextFormat(qt.PlainText)
	status.SetWordWrap(true)
	layout.AddWidget(status.QWidget)
	list := qt.NewQTreeWidget2()
	list.SetAccessibleName("Feeds to import")
	list.SetHeaderLabels([]string{"Feed", "Folder", "URL"})
	list.SetRootIsDecorated(false)
	list.SetUniformRowHeights(true)
	list.SetAllColumnsShowFocus(true)
	list.Header().SetStretchLastSection(true)
	unit := dialog.FontMetrics().Height()
	list.SetColumnWidth(0, 12*unit)
	list.SetColumnWidth(1, 10*unit)
	layout.AddWidget(list.QWidget)
	buttons := qt.NewQDialogButtonBox4(qt.QDialogButtonBox__Cancel)
	confirm := buttons.AddButton2("&Import", qt.QDialogButtonBox__AcceptRole)
	confirm.SetAutoDefault(false)
	confirm.SetEnabled(false)
	stopButton := buttons.Button(qt.QDialogButtonBox__Cancel)
	stopButton.SetDefault(true)
	buttons.OnRejected(dialog.Reject)
	layout.AddWidget(buttons.QWidget)
	dialog.Resize(45*unit, 22*unit)

	client := c.client
	ctx, cancel := context.WithCancel(c.ctx)
	closed := false
	var stopImport context.CancelFunc
	disconnect := context.AfterFunc(c.ctx, func() {
		mainthread.Start(func() {
			if !closed {
				dialog.Done(int(qt.QDialog__Rejected))
			}
		})
	})
	closeDialog := func() {
		closed = true
		disconnect()
		cancel()
		if stopImport != nil {
			stopImport()
		}
	}
	dialog.OnFinished(func(int) { closeDialog() })
	dialog.OnDestroyed(closeDialog)
	dialog.OnReject(func(reject func()) {
		if stopImport == nil {
			reject()
			return
		}
		stopImport()
		stopButton.SetEnabled(false)
		status.SetText("Stopping the import...")
	})
	var preview opmlPreview
	background(ctx, func(ctx context.Context) (opmlPreview, error) {
		return loadOPMLPreview(ctx, client, path)
	}, func(result opmlPreview, err error) {
		if s.session != c {
			dialog.Reject()
			return
		}
		if err != nil {
			s.checkOPMLAuth(c, err)
			status.SetText("Unable to preview OPML\n" + err.Error())
			return
		}
		preview = result
		message := fmt.Sprintf("Ready to add %d. Duplicates (%d) and unusable URLs (%d) will be skipped.", len(preview.feeds), preview.duplicates, preview.invalid)
		if preview.unknown > 0 {
			message += fmt.Sprintf(" Existing subscriptions without a comparable URL (%d).", preview.unknown)
		}
		showOPMLFeeds(list, preview.feeds)
		status.SetText(message)
		confirm.SetEnabled(len(preview.feeds) != 0)
	})
	buttons.OnAccepted(func() {
		if len(preview.feeds) == 0 || !confirm.IsEnabled() {
			return
		}
		if problem := s.subscriptionReadiness(c); problem != "" {
			status.SetText(problem)
			return
		}
		var importCtx context.Context
		importCtx, stopImport = context.WithCancel(ctx)
		confirm.SetEnabled(false)
		stopButton.SetText("Stop Import")
		status.SetText("Adding feeds to FreshRSS...")
		c.editing = true
		s.setStatus("Importing subscriptions...", true)
		s.syncButton.DefaultAction().SetEnabled(false)
		client := c.client
		backgroundTask(c.ctx, func(context.Context) (opmlImportResult, error) {
			return importOPMLFeeds(importCtx, client, preview.feeds)
		}, func(result opmlImportResult, err error) {
			c.editing = false
			if s.session != c {
				return
			}
			s.checkOPMLAuth(c, err)
			if (result.attempted > 0 || result.duplicates > 0) && c.canLoadRemote() {
				s.syncNow()
			} else {
				s.runNext()
			}
			if closed {
				return
			}
			stopImport()
			stopImport = nil
			stopButton.SetEnabled(true)
			stopButton.SetText("&Close")
			showOPMLFeeds(list, result.failed)
			list.SetAccessibleName("Feeds with unconfirmed imports")
			message := fmt.Sprintf("Added %d. Skipped %d duplicates and %d unusable URLs. Could not confirm %d. Not attempted %d.",
				result.added, preview.duplicates+result.duplicates, preview.invalid, len(result.failed), result.remaining)
			if err != nil && !errors.Is(err, context.Canceled) {
				message += " " + err.Error()
			}
			status.SetText(message)
		})
	})
	dialog.Open()
	return dialog
}

func showOPMLFeeds(list *qt.QTreeWidget, feeds []opml.Feed) {
	list.Clear()
	list.SetUpdatesEnabled(false)
	defer list.SetUpdatesEnabled(true)
	for _, feed := range feeds {
		title := feed.Title
		if title == "" {
			title = feed.URL
		}
		folder := feed.Folder
		if folder == "" {
			folder = "Default folder"
		}
		qt.NewQTreeWidgetItem4(list, []string{title, folder, feed.URL})
	}
}

type opmlImportResult struct {
	added, duplicates, attempted, remaining int
	failed                                  []opml.Feed
}

func importOPMLFeeds(ctx context.Context, client *freshrss.Client, feeds []opml.Feed) (opmlImportResult, error) {
	result := opmlImportResult{remaining: len(feeds)}
	subs, err := client.Subscriptions(ctx)
	if err != nil {
		return result, fmt.Errorf("could not refresh the FreshRSS subscription list: %w", err)
	}
	known, _ := subscriptionAddresses(subs)
	for _, feed := range feeds {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		result.remaining--
		key := opml.URLKey(feed.URL)
		if known[key] {
			result.duplicates++
			continue
		}
		known[key] = true
		result.attempted++
		err := client.ChangeSubscription(ctx, "subscribe", freshrss.Subscription{
			ID: "feed/" + feed.URL, Title: feed.Title, Folder: feed.Folder,
		})
		if err == nil {
			result.added++
			continue
		}
		result.failed = append(result.failed, feed)
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if errors.Is(err, freshrss.ErrAuth) || errors.Is(err, freshrss.ErrUnavailable) {
			return result, err
		}
	}
	return result, nil
}
