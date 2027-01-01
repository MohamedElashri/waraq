package main

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"runtime"
	"strings"

	qt "github.com/mappu/miqt/qt6"
	"github.com/mappu/miqt/qt6/mainthread"

	"waraq/internal/reader"
	"waraq/internal/store"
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
	args, subscription, err := subscriptionArgs(os.Args)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	qt.NewQApplication(args)
	configureDesktop()
	qt.QCoreApplication_SetApplicationVersion(version)
	window := newShell(nil, qt.QDesktopServices_OpenUrl)
	window.requestedSubscription = subscription
	window.fitWorkspace()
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
	stopWake := window.watchWakeRefresh()
	qt.QApplication_Exec()
	stopWake()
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
	styleScrollBar(view.VerticalScrollBar())
	styleScrollBar(view.HorizontalScrollBar())
	view.SetOpenLinks(false)
	view.SetOpenExternalLinks(false)
	view.SetAcceptDrops(false)
	setReaderHoverCursor(view)
	setReaderWordSelection(view)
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

func setReaderHoverCursor(view *qt.QTextBrowser) {
	viewport := view.Viewport()
	viewport.SetMouseTracking(true)
	update := func(point *qt.QPointF) {
		runtime.SetFinalizer(point, nil)
		defer point.Delete()
		next := readerCursorAt(view, point)
		current := viewport.Cursor()
		runtime.SetFinalizer(current, nil)
		shape := current.Shape()
		current.Delete()
		if next != shape {
			cursor := qt.NewQCursor2(next)
			defer cursor.Delete()
			viewport.SetCursor(cursor)
		}
	}
	onMouse := func(super func(*qt.QMouseEvent), event *qt.QMouseEvent) {
		super(event)
		if event.Buttons() == qt.NoButton {
			update(event.Position())
		}
	}
	view.OnMouseMoveEvent(onMouse)
	view.OnMouseReleaseEvent(onMouse)

	// Scrolling or replacing an article can move different content under a
	// stationary pointer without sending a mouse move event.
	refresh := func() {
		if viewport.UnderMouse() && qt.QGuiApplication_MouseButtons() == qt.NoButton {
			point := viewport.MapFromGlobalWithQPoint(qt.QCursor_Pos())
			update(qt.NewQPointF2(point))
		}
	}
	view.OnScrollContentsBy(func(super func(int, int), dx, dy int) {
		super(dx, dy)
		refresh()
	})
	view.OnTextChanged(refresh)
}

func readerDocumentOffset(view *qt.QTextBrowser) (float64, float64) {
	horizontal := view.HorizontalScrollBar()
	x := horizontal.Value()
	if view.IsRightToLeft() {
		x = horizontal.Maximum() - x
	}
	return float64(x), float64(view.VerticalScrollBar().Value())
}

func readerCursorAt(view *qt.QTextBrowser, point *qt.QPointF) qt.CursorShape {
	x, y := readerDocumentOffset(view)
	point.SetX(point.X() + x)
	point.SetY(point.Y() + y)
	doc := view.Document()
	layout := doc.DocumentLayout()
	flags := view.TextInteractionFlags()
	if flags&qt.LinksAccessibleByMouse != 0 && layout.AnchorAt(point) != "" {
		return qt.PointingHandCursor
	}
	if flags&qt.TextSelectableByMouse == 0 {
		return qt.ArrowCursor
	}
	pos := layout.HitTest(point, qt.ExactHit)
	if pos < 0 {
		return qt.ArrowCursor
	}
	character := doc.CharacterAt(pos)
	defer character.Delete()
	runtime.SetFinalizer(character, nil)
	// ExactHit limits the cursor to a laid-out line, including gaps
	// between words. Ignore inline objects and line or paragraph ends.
	switch rune(character.Row())<<8 | rune(character.Cell()) {
	case 0, '\ufffc', '\u2028', '\u2029':
		return qt.ArrowCursor
	default:
		return qt.IBeamCursor
	}
}

func showArticle(view *qt.QTextBrowser, a *article) {
	renderArticle(view, a, store.Appearance{}, 0, nil)
}

func renderArticle(view *qt.QTextBrowser, a *article, appearance store.Appearance, iconSize int, inline reader.InlineImage) {
	header := reader.Header{
		Feed: a.feed, Author: a.author, Title: a.name, IconSize: iconSize,
		WebsiteURL: a.websiteURL, ArticleURL: a.original,
		Date: a.published.Local().Format("2 Jan 2006, 15:04"), BodyAlignment: appearance.TextAlignment,
		HideArticleDetails: appearance.HideArticleDetails,
	}
	renderReaderHTML(view, a.html, header, appearance.ArabicFontFamily, inline)
}

func renderReaderHTML(view *qt.QTextBrowser, source string, header reader.Header, arabicFont string, inline reader.InlineImage) {
	body, err := reader.RenderArticle(source, header, inline)
	if err != nil {
		view.SetPlainText("This article could not be displayed.")
		return
	}
	view.SetHtml("<body>" + body + "</body>")
	applyArabicReaderFont(view.Document(), arabicFont)
	wrapToViewport(view)
}

// Qt can lay out the document before applying column margins, leaving a
// horizontal scrollbar that shifts the reading position on the next redraw.
func wrapToViewport(view *qt.QTextBrowser) {
	if width := view.Viewport().Width(); width > 0 && view.Document().TextWidth() > float64(width) {
		view.Document().SetTextWidth(float64(width))
	}
}
