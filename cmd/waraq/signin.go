package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	qt "github.com/mappu/miqt/qt6"
	"github.com/mappu/miqt/qt6/mainthread"
	"github.com/zalando/go-keyring"

	"waraq/internal/freshrss"
)

// Only the GUI thread touches widgets or session state. Discard results from
// cancelled sign-ins and disconnected accounts, including already queued ones.
func background[T any](ctx context.Context, work func(context.Context) (T, error), done func(T, error)) {
	backgroundTask(ctx, func(ctx context.Context) (T, error) {
		request, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		return work(request)
	}, done)
}

// Use the session lifetime for paged work with per-request deadlines.
func backgroundTask[T any](ctx context.Context, work func(context.Context) (T, error), done func(T, error)) {
	go func() {
		result, err := work(ctx)
		if ctx.Err() == nil {
			mainthread.Start(func() {
				if ctx.Err() == nil {
					done(result, err)
				}
			})
		}
	}()
}

const keyringService = "waraq"
const keyringAccount = "FreshRSS"

type credentials struct {
	Endpoint, Username, Password string
}

type signIn struct {
	*qt.QDialog
	address, user, password              *qt.QLineEdit
	remember                             *qt.QCheckBox
	message                              *qt.QLabel
	submit, saved, forget, demo, history *qt.QPushButton
	cancel                               context.CancelFunc
}

func (s *shell) newSignIn() *signIn {
	d := &signIn{QDialog: qt.NewQDialog(s.QWidget)}
	d.SetWindowTitle("Connect to FreshRSS")
	layout := qt.NewQVBoxLayout(d.QWidget)
	layout.SetSpacing(d.FontMetrics().LineSpacing())
	intro := qt.NewQHBoxLayout2()
	logo := qt.NewQLabel2()
	extent := d.Style().PixelMetric(qt.QStyle__PM_MessageBoxIconSize, nil, d.QWidget)
	size := qt.NewQSize2(extent, extent)
	defer size.Delete()
	logo.SetPixmap(s.WindowIcon().Pixmap3(size, d.DevicePixelRatioF()))
	intro.AddWidget(logo.QWidget)
	info := qt.NewQLabel3("Enable API access in FreshRSS and use your API password. Articles are cached locally without encryption. Read and star changes sync after one minute while signed in.")
	info.SetWordWrap(true)
	intro.AddWidget2(info.QWidget, 1)
	layout.AddLayout(intro.QLayout)

	form := qt.NewQFormLayout2()
	form.SetFieldGrowthPolicy(qt.QFormLayout__AllNonFixedFieldsGrow)
	form.SetRowWrapPolicy(qt.QFormLayout__WrapLongRows)
	field := func(name, hint string) *qt.QLineEdit {
		input := qt.NewQLineEdit2()
		input.SetPlaceholderText(hint)
		input.SetAccessibleName(name)
		form.AddRow3("&"+name, input.QWidget)
		return input
	}
	d.address = field("Server URL", "https://example.org/freshrss")
	d.address.SetMinimumWidth(d.address.FontMetrics().HorizontalAdvance("https://example.org/freshrss/api/greader.php"))
	d.user = field("Username", "FreshRSS username")
	d.password = field("API password", "")
	d.password.SetEchoMode(qt.QLineEdit__Password)
	d.remember = qt.NewQCheckBox3("Save sign-in in the desktop keyring")
	form.AddRow(nil, d.remember.QWidget)

	button := func(label string, action func()) *qt.QPushButton {
		b := qt.NewQPushButton3(label)
		b.SetAutoDefault(false)
		b.OnClicked(action)
		return b
	}
	d.history = button(historySummary(s.historyLimit)+"...", s.showHistorySettings)
	form.AddRow3("Article &history", d.history.QWidget)
	row := qt.NewQHBoxLayout2()
	d.saved = button("Use saved sign-in", func() { s.login(true) })
	d.saved.SetIcon(qt.QIcon_FromTheme("dialog-password"))
	d.forget = button("Forget saved sign-in", func() {
		ctx := d.start("Removing saved sign-in...")
		background(ctx, func(context.Context) (bool, error) { return false, keyring.Delete(keyringService, keyringAccount) }, func(_ bool, err error) {
			d.busy(false)
			if err != nil && !errors.Is(err, keyring.ErrNotFound) {
				d.message.SetText("Could not access the desktop keyring.")
				return
			}
			s.autoConnect.SetChecked(false)
			d.message.SetText("No saved sign-in.")
		})
	})
	d.forget.SetFlat(true)
	d.forget.SetToolTip("Remove the saved sign-in from the desktop keyring")
	row.AddWidget(d.saved.QWidget)
	row.AddWidget(d.forget.QWidget)
	row.AddStretch()
	form.AddRow2(nil, row.QLayout)
	layout.AddLayout(form.QLayout)

	d.message = qt.NewQLabel2()
	d.message.SetTextFormat(qt.PlainText)
	d.message.SetWordWrap(true)
	layout.AddWidget(d.message.QWidget)
	layout.AddStretch()
	actions := qt.NewQDialogButtonBox4(qt.QDialogButtonBox__Cancel)
	actions.OnRejected(d.Reject)
	d.demo = actions.AddButton2("Try &Demo", qt.QDialogButtonBox__ActionRole)
	d.demo.SetToolTip("Explore sample articles without signing in")
	d.demo.OnClicked(s.startDemo)
	d.submit = actions.AddButton2("Sign in", qt.QDialogButtonBox__AcceptRole)
	d.submit.SetIcon(qt.QIcon_FromTheme("network-connect"))
	actions.OnAccepted(func() { s.login(false) })
	layout.AddWidget(actions.QWidget)
	d.OnFinished(func(int) {
		if d.cancel != nil {
			d.cancel()
		}
		d.password.Clear()
		d.address.Clear()
		d.user.Clear()
		d.remember.SetChecked(false)
	})
	d.OnRejected(func() { s.requestedSubscription = "" })
	return d
}

func (d *signIn) busy(b bool) {
	for _, widget := range []*qt.QWidget{d.address.QWidget, d.user.QWidget, d.password.QWidget, d.remember.QWidget, d.submit.QWidget, d.saved.QWidget, d.forget.QWidget, d.history.QWidget, d.demo.QWidget} {
		widget.SetEnabled(!b)
	}
}

func (d *signIn) start(message string) context.Context {
	if d.cancel != nil {
		d.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.cancel = cancel
	d.busy(true)
	d.message.SetText(message)
	return ctx
}

func (s *shell) showLogin() {
	s.stopReconnect()
	if s.bulk.saving {
		s.StatusBar().ShowMessage2("Saving changes locally. Try again in a moment.", 2500)
		return
	}
	d := s.signIn
	d.busy(false)
	d.history.SetText(historySummary(s.historyLimit) + "...")
	d.demo.SetVisible(!s.IsVisible() && s.session == nil)
	d.message.SetText("")
	d.submit.SetText("Sign in")
	again := s.session != nil
	d.address.SetReadOnly(again)
	d.user.SetReadOnly(again)
	if again {
		d.address.SetText(s.session.endpoint)
		d.user.SetText(s.session.user)
		if s.session.client == nil {
			s.offlineStatus(len(s.items))
			d.message.SetText("Reconnect to update your library.")
		} else {
			d.message.SetText("Your session expired. Sign in again to retry.")
		}
		d.password.SetFocus()
	} else {
		d.address.SetFocus()
	}
	if s.requestedSubscription != "" {
		d.message.SetText("Sign in to review the requested feed.")
	}
	d.Open()
	d.submit.SetDefault(true)
}

var errSaved = errors.New("no saved sign-in available")

func (s *shell) login(saved bool) {
	d := s.signIn
	var input credentials
	remember := !saved && d.remember.IsChecked()
	if !saved {
		input = credentials{strings.TrimSpace(d.address.Text()), strings.TrimSpace(d.user.Text()), d.password.Text()}
		if _, err := freshrss.Endpoint(input.Endpoint); err != nil {
			d.message.SetText(err.Error())
			d.address.SetFocus()
			return
		}
		if input.Username == "" || input.Password == "" {
			d.message.SetText("Enter your username and API password.")
			if input.Username == "" {
				d.user.SetFocus()
			} else {
				d.password.SetFocus()
			}
			return
		}
	}
	ctx := d.start("Connecting...")
	limit := s.historyLimit
	previous := s.session
	transport := s.transport
	background(ctx, func(ctx context.Context) (*session, error) {
		if saved {
			var err error
			input, err = savedCredentials()
			if err != nil {
				return nil, err
			}
		}
		endpoint, err := freshrss.Endpoint(input.Endpoint)
		if err != nil {
			return nil, err
		}
		if previous != nil && (previous.endpoint != endpoint || previous.user != input.Username) {
			return nil, errors.New("saved sign-in belongs to a different account")
		}
		client, err := freshrss.Login(ctx, transport, endpoint, input.Username, input.Password)
		if err != nil {
			return nil, err
		}
		next := &session{client: client}
		if previous == nil || previous.client == nil {
			subs, err := client.Subscriptions(ctx)
			if err != nil {
				return nil, err
			}
			d := newDownload(limit)
			first, err := d.fetch(ctx, client)
			if err != nil {
				return nil, err
			}
			next.initial, err = s.db.Import(ctx, endpoint, input.Username, subs, first.items)
			if err != nil {
				return nil, errors.New("could not save the local library")
			}
			d.stopAt = next.initial.View.FullHistoryHead
			d.reconcile = len(next.initial.Articles) > len(first.items)
			d.advance(first)
			next.download = d
		}
		if remember && ctx.Err() == nil {
			input.Endpoint = endpoint
			data, err := json.Marshal(input)
			next.unsaved = err != nil || keyring.Set(keyringService, keyringAccount, string(data)) != nil
		}
		return next, nil
	}, func(next *session, err error) {
		d.busy(false)
		if err != nil {
			d.message.SetText(err.Error())
			d.submit.SetText("Retry")
			d.submit.SetFocus()
			if saved {
				d.submit.SetText("Sign in")
			}
			if errors.Is(err, errSaved) {
				d.message.SetText("No saved sign-in available. Enter your details to sign in for this session.")
				if d.address.IsReadOnly() {
					d.password.SetFocus()
				} else {
					d.address.SetFocus()
				}
			}
			if errors.Is(err, freshrss.ErrAuth) {
				d.password.Clear()
				d.password.SetFocus()
				d.submit.SetText("Sign in")
				d.message.SetText("Sign-in failed. Check API access, username and API password.")
			}
			return
		}
		if next.initial.ID != 0 && s.db.Activate(next.initial.ID) != nil {
			d.message.SetText("Could not activate the local library.")
			return
		}
		if previous != nil {
			previous.reauthTried = false
		}
		s.connected(next)
		d.Accept()
		s.showRequestedSubscription()
	})
}

func savedCredentials() (credentials, error) {
	var input credentials
	raw, err := keyring.Get(keyringService, keyringAccount)
	if err != nil || json.Unmarshal([]byte(raw), &input) != nil || input.Username == "" || input.Password == "" {
		return credentials{}, errSaved
	}
	return input, nil
}

func (s *shell) stopReconnect() {
	s.retryConnect.Stop()
	if s.stopConnect != nil {
		s.stopConnect()
		s.stopConnect = nil
	}
}

// Keep the restored session alive. Edits made while the keyring or network
// is slow must still belong to the same upload queue when login finishes.
func (s *shell) reconnectSaved() {
	c := s.session
	if c == nil || c.canLoadRemote() || !s.autoConnect.IsChecked() || s.stopConnect != nil || s.signIn.IsVisible() {
		return
	}
	recovering := c.client != nil
	if recovering {
		if c.reauthTried || c.busy || c.syncing != nil || c.editing {
			return
		}
		c.reauthTried = true
	}
	s.stopReconnect()
	ctx, cancel := context.WithCancel(c.ctx)
	s.stopConnect = cancel
	transport := s.transport
	s.offlineStatus(len(s.items))
	if recovering {
		s.refresh.DefaultAction().SetEnabled(false)
	}
	background(ctx, func(ctx context.Context) (*freshrss.Client, error) {
		input, err := savedCredentials()
		if err != nil {
			return nil, err
		}
		endpoint, err := freshrss.Endpoint(input.Endpoint)
		if err != nil || endpoint != c.endpoint || input.Username != c.user {
			return nil, errSaved
		}
		return freshrss.Login(ctx, transport, endpoint, c.user, input.Password)
	}, func(client *freshrss.Client, err error) {
		s.stopReconnect()
		if recovering {
			if err != nil {
				s.runNext()
			} else {
				s.connected(&session{client: client, unsaved: c.unsaved})
			}
			return
		}
		if err != nil {
			if s.requestedSubscription != "" && !s.signIn.IsVisible() {
				s.showLogin()
				return
			}
			if errors.Is(err, freshrss.ErrUnavailable) || errors.Is(err, context.DeadlineExceeded) {
				s.retryConnect.Start(int(time.Minute.Milliseconds()))
				s.offlineStatus(len(s.items))
			} else {
				s.setStatus("Offline. Reconnect to check your saved sign-in. "+s.cachedReading(), true)
			}
			return
		}
		c.client = client
		s.connected(&session{client: client})
		s.syncNow()
		if c.syncing != nil {
			c.syncing.resume = c.fullHead == ""
		}
	})
}
