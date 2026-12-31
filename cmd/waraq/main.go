package main

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"strings"

	qt "github.com/mappu/miqt/qt6"
	"github.com/mappu/miqt/qt6/mainthread"

	"waraq/internal/reader"
	"waraq/internal/update"
)

//go:embed assets/waraq.svg
var appIcon []byte

// Qt installations without the SVG plugin need the same artwork as a PNG.
//
//go:generate rsvg-convert -w 256 -h 256 -o assets/waraq.png assets/waraq.svg
//go:embed assets/waraq.png
var appIconPNG []byte

func configureDesktop() {
	qt.QCoreApplication_SetApplicationName("waraq")
	qt.QGuiApplication_SetApplicationDisplayName("Waraq")
	qt.QGuiApplication_SetDesktopFileName("waraq")
	pixmap := qt.NewQPixmap()
	defer pixmap.Delete()
	if pixmap.LoadFromDataWithData(appIcon) || pixmap.LoadFromDataWithData(appIconPNG) {
		icon := qt.NewQIcon2(pixmap)
		defer icon.Delete()
		qt.QGuiApplication_SetWindowIcon(icon)
	}
}

var version = "dev"

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println("Waraq", version)
		return
	}
	qt.NewQApplication(os.Args)
	configureDesktop()
	qt.QCoreApplication_SetApplicationVersion(version)
	window := newShell(nil, qt.QDesktopServices_OpenUrl)
	fitWindow(window.QWidget, window.Width(), window.Height())
	window.signIn.OnRejected(func() {
		if !window.IsVisible() {
			qt.QCoreApplication_Quit()
		}
	})
	go func() {
		db, lib, err := openLibrary()
		mainthread.Start(func() {
			window.db = db
			if err != nil {
				qt.QMessageBox_Critical(window.QWidget, "Waraq", "Could not open the local library. Check its permissions and database version.")
				qt.QCoreApplication_Quit()
				return
			}
			window.showLibrary(lib)
		})
	}()
	qt.QApplication_Exec()
	if window.db != nil {
		if window.session != nil {
			if err := window.db.Trim(context.Background(), window.session.account); err != nil {
				fmt.Fprintln(os.Stderr, "Could not trim the local library.")
			}
		}
		if err := window.db.Close(); err != nil {
			fmt.Fprintln(os.Stderr, "Could not close the local library.")
		}
	}
	if window.updates.restart {
		if err := update.Restart(window.updates.installed); err != nil {
			qt.QMessageBox_Critical(nil, "Waraq Update", "Could not restart Waraq. Open it again from the application menu.")
		}
	}
}

func newReader(parent *qt.QWidget, open func(*qt.QUrl) bool) *qt.QTextBrowser {
	view := qt.NewQTextBrowser(parent)
	view.SetAccessibleName("Article")
	view.SetOpenLinks(false)
	view.SetOpenExternalLinks(false)
	view.SetAcceptDrops(false)
	// Keep display-only Unicode isolates out of copied commands and URLs.
	view.OnCreateMimeDataFromSelection(func(super func() *qt.QMimeData) *qt.QMimeData {
		data := super()
		if text := data.Text(); strings.ContainsFunc(text, isIsolate) {
			data.SetText(withoutIsolates(text))
			if data.HasHtml() {
				data.SetHtml(withoutIsolates(data.Html()))
			}
		}
		return data
	})
	view.OnAnchorClicked(func(link *qt.QUrl) {
		if link.IsValid() && reader.WebLink(link.ToString()) {
			open(link)
		}
	})
	// Never fall back to Qt's file loader, even if a resource survives filtering.
	blocked := qt.NewQVariant()
	view.OnDestroyed(blocked.Delete)
	view.OnLoadResource(func(_ func(int, *qt.QUrl) *qt.QVariant, _ int, _ *qt.QUrl) *qt.QVariant {
		return blocked
	})

	view.SetFrameShape(qt.QFrame__NoFrame)
	view.SetWordWrapMode(qt.QTextOption__WrapAtWordBoundaryOrAnywhere)
	view.SetBackgroundRole(qt.QPalette__Base)
	view.SetAutoFillBackground(true)
	setTypography(view, defaultAppearance())
	return view
}

func showArticle(view *qt.QTextBrowser, a *article) {
	renderArticle(view, a, 0, nil)
}

func renderArticle(view *qt.QTextBrowser, a *article, iconSize int, inline reader.InlineImage) {
	header := reader.Header{
		Feed: a.feed, Author: a.author, Title: a.name, IconSize: iconSize,
		Date: a.published.Local().Format("2 Jan 2006, 15:04"),
	}
	body, err := reader.RenderArticle(a.html, header, inline)
	if err != nil {
		view.SetPlainText("This article could not be displayed.")
		return
	}
	view.SetHtml("<body>" + body + "</body>")
	wrapToViewport(view)
}

// Qt can lay out the document before applying column margins, leaving a
// horizontal scrollbar that shifts the reading position on the next redraw.
func wrapToViewport(view *qt.QTextBrowser) {
	if width := view.Viewport().Width(); width > 0 && view.Document().TextWidth() > float64(width) {
		view.Document().SetTextWidth(float64(width))
	}
}
