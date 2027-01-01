package main

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/images"
	"waraq/internal/reader"
)

func (s *shell) articleExportCommand() *qt.QAction {
	return s.articleFileCommand("HTML", "html", "HTML documents (*.html *.htm)", saveArticleHTML)
}

type articleFileWriter func(context.Context, string, article, exportImageLookup) (bool, error)

func (s *shell) articleFileCommand(format, suffix, filter string, write articleFileWriter) *qt.QAction {
	caption := "Save Article as " + format
	action := qt.NewQAction5(caption+"...", s.QObject)
	action.SetIcon(qt.QIcon_FromTheme("document-save"))
	action.SetEnabled(false)
	ctx, cancel := context.WithCancel(context.Background())
	s.OnDestroyed(cancel)
	action.OnTriggered(func() { s.chooseArticleExport(ctx, caption, format, suffix, filter, write) })
	return action
}

func (s *shell) chooseArticleExport(lifetime context.Context, caption, format, suffix, filter string, write articleFileWriter) {
	if s.current == nil {
		return
	}
	a, c := *s.current, s.session
	if s.full.page.on {
		a.html = a.readerHTML
	}
	ctx := lifetime
	var lookup exportImageLookup
	if c != nil {
		ctx = c.ctx
		if db, account := s.db, c.account; db != nil {
			lookup = func(ctx context.Context, address string) ([]byte, error) {
				return db.Image(ctx, account, address)
			}
		}
	}
	dialog := qt.NewQFileDialog6(s.QWidget, caption, "", filter)
	dialog.SetAttribute(qt.WA_DeleteOnClose)
	dialog.SetSupportedSchemes([]string{"file"})
	dialog.SetAcceptMode(qt.QFileDialog__AcceptSave)
	dialog.SetFileMode(qt.QFileDialog__AnyFile)
	dialog.SetDefaultSuffix(suffix)
	dialog.SelectFile(articleExportName(a.name, suffix))
	dialog.OnAccepted(func() {
		if s.session != c || ctx.Err() != nil {
			s.StatusBar().ShowMessage2("The account changed. Open the save dialog again.", 6000)
			return
		}
		files := dialog.SelectedFiles()
		if len(files) != 1 || !filepath.IsAbs(files[0]) {
			s.StatusBar().ShowMessage2("Choose a local file for the article.", 6000)
			return
		}
		path := files[0]
		s.StatusBar().ShowMessage("Saving article...")
		background(ctx, func(ctx context.Context) (bool, error) {
			return write(ctx, path, a, lookup)
		}, func(incomplete bool, err error) {
			if s.session != c {
				return
			}
			message := "Article saved as " + format + "."
			if err != nil {
				message = "Could not save the article. Check the file location and available space."
			} else if incomplete {
				message += " Some cached images could not be included."
			}
			s.StatusBar().ShowMessage2(message, 6000)
		})
	})
	dialog.Open()
}

func articleExportName(title, suffix string) string {
	title = strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) || strings.ContainsRune(`/\:*?"<>|`, r) {
			return ' '
		}
		return r
	}, title)
	title = strings.Join(strings.Fields(title), " ")
	for i := range title {
		if i >= 180 {
			title = title[:i]
			break
		}
	}
	title = strings.Trim(title, " .")
	if title == "" {
		title = "Article"
	}
	return title + "." + suffix
}

type exportImageLookup func(context.Context, string) ([]byte, error)

func saveArticleHTML(ctx context.Context, path string, a article, lookup exportImageLookup) (bool, error) {
	document, incomplete, err := renderArticleFile(ctx, a, lookup, reader.ExportHTML)
	if err != nil {
		return incomplete, err
	}
	return incomplete, writeArticleHTML(ctx, path, document)
}

func renderArticleFile(ctx context.Context, a article, lookup exportImageLookup,
	render func(string, reader.Header, func(string) []byte) (string, error)) (string, bool, error) {
	header := reader.Header{Title: a.name, Feed: a.feed, Author: a.author, WebsiteURL: a.websiteURL, ArticleURL: a.original}
	if !a.published.IsZero() {
		header.Date = a.published.Local().Format("2 Jan 2006, 15:04")
	}
	remaining, candidates := 16_000_000, 12
	incomplete := false
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	document, err := render(a.html, header, func(src string) []byte {
		if lookup == nil || candidates == 0 || remaining <= 0 || ctx.Err() != nil {
			return nil
		}
		address := images.Source(src, a.original)
		if address == "" {
			return nil
		}
		candidates--
		data, err := lookup(ctx, address)
		if err != nil {
			incomplete = true
			return nil
		}
		picture := images.Decode(data, remaining)
		if picture == nil {
			incomplete = incomplete || len(data) > 0
			return nil
		}
		remaining -= picture.Bounds().Dx() * picture.Bounds().Dy()
		var buffer bytes.Buffer
		if err := encoder.Encode(&buffer, picture); err != nil {
			incomplete = true
			return nil
		}
		return buffer.Bytes()
	})
	if err != nil {
		return "", incomplete, err
	}
	return document, incomplete, ctx.Err()
}

func writeArticleHTML(ctx context.Context, path, document string) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".waraq-article-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	_, writeErr := io.WriteString(file, document)
	if err := errors.Join(writeErr, file.Close(), ctx.Err()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
