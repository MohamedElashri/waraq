package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
	"waraq/internal/opml"
	"waraq/internal/reader"
)

func encodeArticleEnclosures(entries []freshrss.Enclosure) string {
	if len(entries) == 0 {
		return ""
	}
	links := make([]reader.MediaLink, 0, len(entries))
	for _, entry := range entries {
		if raw := strings.TrimSpace(entry.Href); opml.URLKey(raw) != "" {
			links = append(links, reader.MediaLink{URL: raw, Kind: entry.Type})
		}
	}
	links = reader.ArticleMedia("", "", links)
	if len(links) == 0 {
		return ""
	}
	// MediaLink contains only strings.
	data, _ := json.Marshal(links)
	return string(data)
}

type articleMediaKey struct {
	id, enclosures, html, original string
}

type mediaControls struct {
	bar    *qt.QWidget
	button *qt.QToolButton
	menu   *qt.QMenu
	key    articleMediaKey
	links  []reader.MediaLink
	open   func(*qt.QUrl) bool
}

func (s *shell) setupArticleMedia(layout *qt.QVBoxLayout, open func(*qt.QUrl) bool) {
	m := &s.media
	m.open = open
	m.bar = qt.NewQWidget2()
	line := qt.NewQHBoxLayout(m.bar)
	unit := m.bar.FontMetrics().Height()
	line.SetContentsMargins(unit/2, unit/4, unit/2, unit/4)
	line.SetSpacing(unit / 2)
	label := qt.NewQLabel3("Media")
	line.AddWidget(label.QWidget)
	m.button = qt.NewQToolButton(m.bar)
	m.button.SetFocusPolicy(qt.TabFocus)
	m.button.SetToolButtonStyle(qt.ToolButtonTextOnly)
	m.button.SetMinimumHeight(2 * unit)
	m.button.OnClicked(func() {
		if len(m.links) == 1 {
			s.openArticleMedia(m.links[0].URL)
		}
	})
	m.menu = qt.NewQMenu(m.button.QWidget)
	line.AddWidget(m.button.QWidget)
	line.AddStretch()
	layout.AddWidget(m.bar)
	m.bar.Hide()
}

func (s *shell) updateArticleMedia(a *article) {
	m := &s.media
	var key articleMediaKey
	if a != nil {
		key = articleMediaKey{a.id, a.enclosures, a.html, a.original}
	}
	if m.key == key {
		return
	}
	m.key = key
	m.menu.Hide()
	m.menu.Clear()

	var enclosures []reader.MediaLink
	if key.enclosures != "" {
		_ = json.Unmarshal([]byte(key.enclosures), &enclosures)
	}
	m.links = slices.DeleteFunc(reader.ArticleMedia(key.html, key.original, enclosures), func(link reader.MediaLink) bool {
		return opml.URLKey(link.URL) == ""
	})
	if len(m.links) == 0 {
		if m.button.HasFocus() {
			s.view.SetFocus()
		}
		m.bar.Hide()
		return
	}

	name := func(link reader.MediaLink) string {
		if link.Kind == "video" {
			return "Open Video"
		}
		return "Open Audio"
	}
	tip := func(link reader.MediaLink) string {
		u, _ := url.Parse(link.URL)
		return "Open in your browser (" + u.Hostname() + ")"
	}
	if len(m.links) == 1 {
		link := m.links[0]
		m.button.SetMenu(nil)
		m.button.SetText(name(link))
		m.button.SetToolTip(tip(link))
		m.button.SetAccessibleName(name(link) + " in Browser")
	} else {
		counts := make(map[string]int)
		for _, link := range m.links {
			counts[link.Kind]++
		}
		number := make(map[string]int)
		for _, link := range m.links {
			text := name(link)
			if counts[link.Kind] > 1 {
				number[link.Kind]++
				text = fmt.Sprintf("%s %d", text, number[link.Kind])
			}
			action := qt.NewQAction5(text, m.menu.QObject)
			action.SetToolTip(tip(link))
			action.OnTriggered(func() { s.openArticleMedia(link.URL) })
			m.menu.AddAction(action)
		}
		m.menu.SetToolTipsVisible(true)
		m.button.SetMenu(m.menu)
		m.button.SetPopupMode(qt.QToolButton__InstantPopup)
		m.button.SetText("Open in Browser")
		m.button.SetToolTip("Choose audio or video to open in your browser")
		m.button.SetAccessibleName("Open Media in Browser")
	}
	m.bar.Show()
}

func (s *shell) openArticleMedia(raw string) {
	if opml.URLKey(raw) == "" {
		return
	}
	link := qt.NewQUrl4(raw, qt.QUrl__StrictMode)
	defer link.Delete()
	if link.IsValid() && link.Host() != "" && link.UserName() == "" && link.Password() == "" &&
		(link.Scheme() == "https" || link.Scheme() == "http") && !s.media.open(link) {
		s.StatusBar().ShowMessage2("Could not open media in your browser", 3000)
	}
}
