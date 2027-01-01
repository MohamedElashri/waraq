package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
	"waraq/internal/opml"
)

func (s *shell) opmlCommands(menu *qt.QMenu) {
	load := qt.NewQAction5("Import &OPML...", menu.QObject)
	load.OnTriggered(func() { s.chooseOPML(false) })
	save := qt.NewQAction5("&Export OPML...", menu.QObject)
	save.OnTriggered(func() { s.chooseOPML(true) })
	menu.AddAction(load)
	menu.AddAction(save)
	menu.OnAboutToShow(func() {
		c := s.session
		save.SetEnabled(c != nil && c.canLoadRemote())
		load.SetEnabled(s.subscriptionReadiness(c) == "")
	})
}

func (s *shell) chooseOPML(export bool) {
	c := s.session
	if c == nil || !c.canLoadRemote() {
		return
	}
	dialog := qt.NewQFileDialog6(s.QWidget, "Import OPML", "", "OPML files (*.opml *.xml);;All files (*)")
	dialog.SetAttribute(qt.WA_DeleteOnClose)
	dialog.SetSupportedSchemes([]string{"file"})
	dialog.SetFileMode(qt.QFileDialog__ExistingFile)
	if export {
		dialog.SetWindowTitle("Export OPML")
		dialog.SetAcceptMode(qt.QFileDialog__AcceptSave)
		dialog.SetFileMode(qt.QFileDialog__AnyFile)
		dialog.SetDefaultSuffix("opml")
		dialog.SelectFile("subscriptions.opml")
	}
	dialog.OnAccepted(func() {
		files := dialog.SelectedFiles()
		if len(files) != 1 || s.session != c || !c.canLoadRemote() {
			return
		}
		if export {
			s.exportOPML(c, files[0])
		} else {
			s.previewOPML(c, files[0])
		}
	})
	dialog.Open()
}

func subscriptionAddress(sub freshrss.Subscription) string {
	address := strings.TrimSpace(sub.FeedURL)
	if address == "" {
		address, _ = strings.CutPrefix(sub.ID, "feed/")
	}
	return address
}

func (s *shell) exportOPML(c *session, path string) {
	client := c.client
	s.StatusBar().ShowMessage("Exporting subscriptions...")
	background(c.ctx, func(ctx context.Context) (string, error) {
		subs, err := client.Subscriptions(ctx)
		if err != nil {
			return "", err
		}
		feeds := make([]opml.Feed, 0, len(subs))
		for _, sub := range subs {
			feeds = append(feeds, opml.Feed{Title: sub.Title, URL: subscriptionAddress(sub), Website: sub.WebsiteURL, Folder: sub.Folder})
		}
		skipped, err := saveOPML(ctx, path, feeds)
		if err != nil {
			return "", err
		}
		if skipped > 0 && skipped == len(feeds) {
			return fmt.Sprintf("No file saved. Subscriptions without a portable URL (%d).", skipped), nil
		}
		message := fmt.Sprintf("Exported %d feeds.", len(feeds)-skipped)
		if skipped > 0 {
			message += fmt.Sprintf(" Skipped subscriptions without a portable URL (%d).", skipped)
		}
		return message, nil
	}, func(message string, err error) {
		if s.session != c {
			return
		}
		if err != nil {
			s.checkOPMLAuth(c, err)
			message = "Could not export subscriptions. Check the FreshRSS connection and file location."
		}
		s.StatusBar().ShowMessage2(message, 8500)
	})
}

func saveOPML(ctx context.Context, path string, feeds []opml.Feed) (int, error) {
	file, err := os.CreateTemp(filepath.Dir(path), ".waraq-opml-*")
	if err != nil {
		return 0, err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	skipped, err := opml.Write(file, feeds)
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		return skipped, errors.Join(err, closeErr)
	}
	if skipped > 0 && skipped == len(feeds) {
		return skipped, nil
	}
	if err := ctx.Err(); err != nil {
		return skipped, err
	}
	return skipped, os.Rename(file.Name(), path)
}

func (s *shell) checkOPMLAuth(c *session, err error) {
	if errors.Is(err, freshrss.ErrAuth) {
		c.syncFailure = err
		s.stopExpiredRequests(err)
	}
}
