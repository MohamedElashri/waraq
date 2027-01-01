package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
)

const labelScopePrefix = "label:"

type articleLabelsState struct {
	catalog     freshrss.ArticleLabels
	byArticle   map[string][]string
	busy, again bool
	loadFailed  bool
}

func (s *shell) resetArticleLabels(catalog freshrss.ArticleLabels) {
	s.labels = articleLabelsState{}
	s.setArticleLabels(catalog)
}

func (s *shell) setArticleLabels(catalog freshrss.ArticleLabels) {
	s.labels.catalog = catalog
	s.labels.byArticle = make(map[string][]string)
	for name, members := range catalog {
		for id := range members {
			s.labels.byArticle[id] = append(s.labels.byArticle[id], name)
		}
	}
}

func (s *shell) addLabelSidebar(section func(string), add func(*qt.QTreeWidgetItem, string, string, func(*article) bool) *qt.QTreeWidgetItem) {
	if len(s.labels.catalog) == 0 {
		return
	}
	section("Labels")
	for _, name := range slices.Sorted(maps.Keys(s.labels.catalog)) {
		add(nil, labelScopePrefix+name, name, func(a *article) bool { return s.labels.catalog[name][a.id] })
	}
}

func (s *shell) countArticleLabels(counts map[string]int, id string) {
	for _, name := range s.labels.byArticle[id] {
		counts[labelScopePrefix+name]++
	}
}

func (s *shell) refreshArticleLabels() {
	c := s.session
	if c == nil || !c.canLoadRemote() || s.db == nil {
		return
	}
	if s.labels.busy {
		s.labels.again = true
		return
	}
	client, db := c.client, s.db
	previous := s.labels.catalog
	ids := make([]string, 0, len(s.items))
	for _, a := range s.items {
		ids = append(ids, a.id)
	}
	s.labels.busy = true
	backgroundTask(c.ctx, func(ctx context.Context) (freshrss.ArticleLabels, error) {
		labels, err := client.ArticleLabels(ctx, ids)
		if err == nil && !sameArticleLabels(previous, labels) {
			err = db.SaveArticleLabels(ctx, c.account, labels)
		}
		return labels, err
	}, func(labels freshrss.ArticleLabels, err error) {
		if c.client != client {
			s.labels.again = true
			s.finishArticleLabels(c, nil)
			return
		}
		if err == nil {
			s.showArticleLabels(labels)
		}
		s.labels.loadFailed = err != nil
		s.finishArticleLabels(c, err)
	})
}

func sameArticleLabels(a, b freshrss.ArticleLabels) bool {
	return maps.EqualFunc(a, b, maps.Equal[map[string]bool, map[string]bool])
}

func (s *shell) showArticleLabels(labels freshrss.ArticleLabels) {
	previous := s.labels.catalog
	if sameArticleLabels(previous, labels) {
		return
	}
	s.setArticleLabels(labels)
	if !maps.EqualFunc(previous, labels, func(_, _ map[string]bool) bool { return true }) {
		s.refreshTree(s.session.subs)
	}
	s.update(true)
}

func (s *shell) finishArticleLabels(c *session, err error) {
	s.labels.busy = false
	if errors.Is(err, freshrss.ErrAuth) {
		c.syncFailure = err
		s.stopExpiredRequests(err)
		s.runNext()
		return
	}
	if s.labels.again {
		s.labels.again = false
		s.refreshArticleLabels()
	}
}

func (s *shell) labelTargets(group bool) []string {
	if group {
		return slices.Sorted(maps.Keys(s.bulk.selected))
	}
	if s.current == nil {
		return nil
	}
	return []string{s.current.id}
}

func (s *shell) addArticleLabelMenu(parent *qt.QMenu, group bool) {
	menu := parent.AddMenuWithTitle("Labels")
	menu.OnAboutToShow(func() {
		menu.Clear()
		c, ids := s.session, s.labelTargets(group)
		disabled := ""
		switch {
		case len(ids) == 0:
			disabled = "Select articles to edit labels"
		case c == nil || !c.canLoadRemote() || s.db == nil:
			disabled = "Connect to FreshRSS to edit labels"
		case s.labels.busy:
			disabled = "Updating labels..."
		}
		if disabled != "" {
			menu.AddActionWithText(disabled).SetEnabled(false)
			return
		}
		if s.labels.loadFailed {
			menu.AddActionWithText("Retry Loading Labels").OnTriggered(s.refreshArticleLabels)
			menu.AddSeparator()
		}
		names := slices.Sorted(maps.Keys(s.labels.catalog))
		if len(names) != 0 {
			apply := menu.AddMenuWithTitle("Apply Label")
			remove := menu.AddMenuWithTitle("Remove Label")
			for _, name := range names {
				members := s.labels.catalog[name]
				applied := 0
				for _, id := range ids {
					if members[id] {
						applied++
					}
				}
				text := strings.ReplaceAll(name, "&", "&&")
				if applied < len(ids) {
					apply.AddActionWithText(text).OnTriggered(func() { s.changeArticleLabel(c, ids, name, true, false) })
				}
				if applied > 0 {
					remove.AddActionWithText(text).OnTriggered(func() { s.changeArticleLabel(c, ids, name, false, false) })
				}
			}
			apply.SetEnabled(len(apply.Actions()) > 0)
			remove.SetEnabled(len(remove.Actions()) > 0)
			menu.AddSeparator()
		}
		menu.AddActionWithText("New Label...").OnTriggered(func() {
			var ok bool
			name := qt.QInputDialog_GetText4(s.QWidget, "New Label", "Label name", qt.QLineEdit__Normal, "", &ok)
			if name = strings.TrimSpace(name); ok && name != "" {
				s.changeArticleLabel(c, ids, name, true, true)
			}
		})
	})
}

func (s *shell) changeArticleLabel(c *session, ids []string, name string, apply, create bool) {
	if c == nil || s.session != c || !c.canLoadRemote() || s.db == nil {
		return
	}
	if s.labels.busy {
		s.StatusBar().ShowMessage2("Labels are updating. Try the change again in a moment.", 3500)
		return
	}
	client, db, previous := c.client, s.db, s.labels.catalog
	s.labels.busy = true
	s.StatusBar().ShowMessage2("Saving labels to FreshRSS...", 3500)
	backgroundTask(c.ctx, func(ctx context.Context) (freshrss.ArticleLabels, error) {
		if err := client.SetArticleLabel(ctx, ids, name, apply, create); err != nil {
			return nil, err
		}
		labels := make(freshrss.ArticleLabels, len(previous)+1)
		maps.Copy(labels, previous)
		members := make(map[string]bool, len(labels[name])+len(ids))
		maps.Copy(members, labels[name])
		for _, id := range ids {
			if apply {
				members[id] = true
			} else {
				delete(members, id)
			}
		}
		labels[name] = members
		return labels, db.SaveArticleLabels(ctx, c.account, labels)
	}, func(labels freshrss.ArticleLabels, err error) {
		switch {
		case errors.Is(err, freshrss.ErrLabelFolderName):
			s.StatusBar().ShowMessage2("FreshRSS already uses that name for a feed folder. Choose a different label name.", 6000)
		case errors.Is(err, freshrss.ErrLabelNameLength):
			s.StatusBar().ShowMessage2("FreshRSS label name is too long. Enter a shorter label name.", 6000)
		case err != nil:
			s.labels.again = true
			s.StatusBar().ShowMessage2("Could not confirm all label changes. Try again or sync to refresh labels.", 6000)
		default:
			s.showArticleLabels(labels)
			change := "applied to"
			if !apply {
				change = "removed from"
			}
			unit := "articles"
			if len(ids) == 1 {
				unit = "article"
			}
			s.StatusBar().ShowMessage2(fmt.Sprintf("Label %s %d %s.", change, len(ids), unit), 2500)
		}
		if c.client != client {
			s.labels.again = true
			err = nil
		}
		s.finishArticleLabels(c, err)
	})
}
