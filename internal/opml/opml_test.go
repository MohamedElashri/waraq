package opml

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

func TestRead(t *testing.T) {
	const input = `<?xml version="1.0"?><opml version="1.0"><head><title>Subscription list</title></head><body>
		<outline text="Weather" xmlUrl="http://weather.example/feed.xml"/>
		<outline text="Science &amp; Health">
			<outline text="Physics" type="rss" xmlUrl="https://physics.example/feed.xml" htmlUrl="https://physics.example/" />
			<outline title="Biology"><outline title="Journal" type="atom" xmlUrl="https://bio.example/feed" /></outline>
		</outline>
		<outline text="Missing address" type="rss" />
		<outline text="A bookmark" type="link" url="https://links.example" />
		<outline text="An unusable URL" type="rss" xmlUrl="file:///local.xml" />
	</body></opml>`
	feeds, skipped, err := Read(strings.NewReader(input))
	want := []Feed{
		{Title: "Weather", URL: "http://weather.example/feed.xml"},
		{Title: "Physics", URL: "https://physics.example/feed.xml", Website: "https://physics.example/", Folder: "Science & Health"},
		{Title: "Journal", URL: "https://bio.example/feed", Folder: "Biology"},
	}
	if err != nil || skipped != 2 || !slices.Equal(feeds, want) {
		t.Fatalf("read %v, %d skipped, error %v", feeds, skipped, err)
	}
	for _, text := range []string{"<rss/>", "<opml/>", "<opml><body></opml>", "<opml><body/></opml><extra/>", strings.Repeat(" ", maxBytes+1)} {
		if _, _, err := Read(strings.NewReader(text)); err == nil {
			t.Errorf("accepted invalid OPML document of %d bytes", len(text))
		}
	}
}

func TestWrite(t *testing.T) {
	want := []Feed{
		{Title: "Weather", URL: "http://weather.example/feed.xml"},
		{Title: "Physics", URL: "https://physics.example/feed.xml?one=1&two=2", Folder: "Science & Health"},
		{Title: "Medicine", URL: "https://medicine.example/feed.xml", Folder: "Science & Health"},
	}
	in := append(slices.Clone(want), Feed{Title: "Missing URL", Folder: "Science & Health"})
	var output bytes.Buffer
	skipped, err := Write(&output, in)
	if err != nil || skipped != 1 || strings.Count(output.String(), `<outline text="Science &amp; Health">`) != 1 {
		t.Fatalf("export had %d skipped, error %v", skipped, err)
	}
	got, skipped, err := Read(&output)
	if err != nil || skipped != 0 || !slices.Equal(got, want) {
		t.Fatalf("round trip got %v, %d skipped, error %v", got, skipped, err)
	}
}

func TestURLKey(t *testing.T) {
	for address, want := range map[string]string{
		"https://Lake.Example:443#top":              "https://lake.example/",
		"https://Lake.Example:8080/a%2Fb?view=full": "https://lake.example:8080/a%2Fb?view=full",
		"http://[::1]:80/feed":                      "http://[::1]/feed",
		"https://name@lake.example/feed.xml":        "",
		"https://lake.example/feed?api-key=":        "",
	} {
		if got := URLKey(address); got != want {
			t.Errorf("URLKey(%q) = %q, want %q", address, got, want)
		}
	}
}
