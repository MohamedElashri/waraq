package main

import (
	"errors"
	"strings"

	"waraq/internal/opml"
	"waraq/internal/publicweb"
)

// Leave Qt's own command-line options available to QApplication.
func subscriptionArgs(args []string) ([]string, string, error) {
	qtArgs := make([]string, 0, len(args))
	var address string
	for i := 0; i < len(args); i++ {
		name, value, hasValue := strings.Cut(args[i], "=")
		if i == 0 || name != "--subscribe" {
			qtArgs = append(qtArgs, args[i])
			continue
		}
		if address != "" {
			return nil, "", errors.New("use --subscribe once per launch")
		}
		if !hasValue && i+1 < len(args) {
			i++
			value = args[i]
		}
		address = strings.TrimSpace(value)
		if opml.URLKey(address) == "" {
			return nil, "", errors.New("--subscribe needs an HTTP or HTTPS URL without credentials")
		}
	}
	return qtArgs, address, nil
}

func (s *shell) showRequestedSubscription() {
	if s.requestedSubscription == "" || s.session == nil || !s.session.canLoadRemote() || s.signIn.IsVisible() {
		return
	}
	if s.feedDialog("", s.requestedSubscription, "", publicweb.FindFeeds) != nil {
		s.requestedSubscription = ""
	}
}
