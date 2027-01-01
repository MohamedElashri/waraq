package main

import (
	"context"
	"errors"
	"runtime"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/reader"
)

const articlePrintStyle = `
body { color: #141414; }
h1 { font-size: 23pt; margin-top: 6px; margin-bottom: 5px; }
p { margin-top: 0px; margin-bottom: 9px; }
p.publisher, p.published { color: #383838; font-size: 10pt; margin: 0px; }
p.publisher { font-weight: bold; }
p.original-url { font-size: 9pt; margin-top: 2px; margin-bottom: 16px; }
a { color: #192f4a; text-decoration: underline; }
h1 a, p.publisher a { color: #141414; text-decoration: none; }
pre, code { font-size: 10pt; }
`

func (s *shell) articlePDFCommand() *qt.QAction {
	return s.articleFileCommand("PDF", "pdf", "PDF documents (*.pdf)", saveArticlePDF)
}

func saveArticlePDF(ctx context.Context, path string, a article, lookup exportImageLookup) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	// Qt's font and paint code uses timers, which need a Qt-managed thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	thread := qt.NewQThread()
	defer thread.Delete()
	type result struct {
		incomplete bool
		err        error
	}
	done := make(chan result, 1)
	write := func() (bool, error) { return writeArticlePDF(ctx, path, a, lookup) }
	thread.OnRun(func(func()) {
		incomplete, err := write()
		done <- result{incomplete, err}
	})
	thread.Start()
	thread.Wait()
	select {
	case finished := <-done:
		write = nil
		return finished.incomplete, finished.err
	default:
		write = nil
		return false, errors.New("could not start the PDF renderer")
	}
}

func writeArticlePDF(ctx context.Context, path string, a article, lookup exportImageLookup) (bool, error) {
	file := qt.NewQSaveFile(path)
	defer file.Delete()
	file.SetDirectWriteFallback(false)
	if !file.Open(qt.QIODeviceBase__WriteOnly) {
		return false, errors.New("could not open the PDF destination")
	}
	writer := qt.NewQPdfWriter2(file.QIODevice)
	defer writer.Delete()
	writer.SetCreator("Waraq")
	writer.SetTitle(a.name)
	writer.SetResolution(96)
	page := qt.NewQPageSize2(qt.QPageSize__A4)
	defer page.Delete()
	margins := qt.NewQMarginsF2(18, 18, 18, 18)
	defer margins.Delete()
	if !writer.SetPageSize(page) || !writer.SetPageMargins(margins, qt.QPageLayout__Millimeter) {
		return false, errors.New("could not set the PDF page dimensions")
	}
	width, height := writer.Width(), writer.Height()
	body, incomplete, err := renderArticleFile(ctx, a, lookup, func(source string, header reader.Header, image func(string) []byte) (string, error) {
		return reader.PrintHTML(source, header, image, width-6, height*3/4)
	})
	if err != nil {
		return incomplete, err
	}

	doc := qt.NewQTextDocument()
	defer doc.Delete()
	doc.SetUndoRedoEnabled(false)
	doc.SetDocumentMargin(0)
	doc.DocumentLayout().SetPaintDevice(writer.QPaintDevice)
	size := qt.NewQSizeF3(float64(width), float64(height))
	defer size.Delete()
	doc.SetPageSize(size)
	font := qt.NewQFont6("Sans Serif", 11)
	defer font.Delete()
	doc.SetDefaultFont(font)
	option := doc.DefaultTextOption()
	runtime.SetFinalizer(option, nil)
	defer option.Delete()
	option.SetWrapMode(qt.QTextOption__WrapAtWordBoundaryOrAnywhere)
	doc.SetDefaultTextOption(option)
	doc.SetDefaultStyleSheet(articlePrintStyle)
	doc.SetHtml("<body>" + body + "</body>")
	doc.Print(writer.QPagedPaintDevice)
	if err := ctx.Err(); err != nil {
		return incomplete, err
	}
	if file.Pos() <= 0 || !file.Commit() {
		return incomplete, errors.New("could not write the PDF")
	}
	return incomplete, nil
}
