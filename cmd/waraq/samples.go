package main

import (
	"time"

	"waraq/internal/reader"
	"waraq/internal/store"
)

const apiGuide = "https://freshrss.github.io/FreshRSS/en/developers/06_GoogleReader_API.html"

func demoLibrary() []article {
	items := []article{
		{id: "offline", name: "Taking your feeds offline", folder: "Technology", feed: "FreshRSS", original: apiGuide, html: `
			<p>The train goes into a tunnel just as you open the morning news. Which parts of your feed reader should still work?</p>
			<p>With a local copy of each article, you can keep reading, search yesterday's posts, and star a story for the trip home.</p>
			<h2>Before the connection drops</h2>
			<p>FreshRSS exposes a Google Reader-compatible API. A client can request subscriptions and article content separately, then keep the results on the device.</p>
			<blockquote>Try closing the reader and opening it again while offline. Can you pick up where you left off?</blockquote>
			<h2>On the other side</h2>
			<p>When the signal returns, the reader can send your changes and collect new articles. The story on screen should stay put.</p>
			<p>See the <a href="` + apiGuide + `">FreshRSS API guide</a> for the request format.</p>`},
		{id: "lake", name: "Listening to the lake", author: "Mira Bell", folder: "Outdoors", feed: "Field Notes", html: `
		<p>At six the lake was still. From the pier, we could hear a bicycle
		bell on the far bank. Then the first ferry turned the corner.</p>
		<blockquote>A wave reaches the shore long after the boat has gone.</blockquote>
		<h2>From the pier</h2>
		<p>We marked the waterline in chalk and waited for the next crossing.
		With each pass, the water climbed a little higher up the steps.</p>
		<table><tr><th>Time</th><th>Height</th></tr>
		<tr><td>06:15</td><td>11 cm</td></tr>
		<tr><td>06:45</td><td>14 cm</td></tr></table>
		<h2>Logbook</h2>
		<p>Back at the boathouse, we compared the morning readings with last week's.
		The same ferry had passed at the same hour. Only the wind had changed.</p>`},
		{id: "paging", name: "Paging through a feed", folder: "Technology", feed: "Workshop", original: apiGuide, starred: true, html: `
		<p>Keep the continuation value from each page. Stop when the server
		leaves it out.</p>
		<pre><code>page, err := client.ReadingList(ctx, 100, continuation)
if err != nil {
    return err
}</code></pre>
		<p>See the <a href="https://freshrss.github.io/FreshRSS/en/developers/06_GoogleReader_API.html">FreshRSS API guide</a>.</p>`},
		{id: "arabic", name: "Two ways to read", folder: "Writing", feed: "Notebook", read: true, html: `
		<p dir="rtl">على ضفاف البحيرة، نقرأ أخبار الصباح في Waraq قبل وصول العبارة.</p>
		<p dir="ltr">The Arabic word <b>ورق</b> can refer to paper or leaves.</p>`},
		{id: "ferry", name: "Last boat of the day", folder: "Outdoors", feed: "Lake Bulletin", html: `
		<p>The return trip leaves at <strong>18:30</strong> from the south pier.</p>
		<p>Bring <em>a warm jacket</em> for the crossing.</p>`},
		{id: "type", name: "Choosing a reading size", folder: "Writing", feed: "Notebook", starred: true, read: true, html: `
			<p>Start with the longest paragraph. Read it once at your usual size and once a little larger.</p>
			<p>Then move the divider until you can find the next line without losing your place.</p>`},
		{id: "html", name: "Rich text in Qt", folder: "Technology", feed: "Workshop", original: "https://doc.qt.io/qt-6/richtext-html-subset.html", html: `
			<p>Qt can display headings, lists, and tables in a text widget. A small subset of HTML is enough for many articles.</p>
			<p>Keep the original link nearby for pages with interactive figures.</p>`},
		{id: "pier", name: "A quieter crossing", folder: "Outdoors", feed: "Field Notes", read: true, html: `
			<p>By November the boats carry fewer passengers. The upper deck was empty except for a small grey bird perched on the rail.</p>`},
	}
	now := time.Now()
	for i := range items {
		items[i].published = now.AddDate(0, 0, -i/3).Add(-time.Duration(i%3) * 36 * time.Minute)
		items[i].text = reader.Text(items[i].html)
	}
	return items
}

func (s *shell) startDemo() {
	s.requestedSubscription = ""
	s.Show()
	s.signIn.Accept()
	s.setStatus("Offline samples", false)
	s.refresh.DefaultAction().SetEnabled(true)
	s.setRefreshCommand("Load new sample", "Insert a newer article (Ctrl+R)")
	s.resetLibrary(nil, demoLibrary(), store.View{})
}

func (s *shell) loadDemoArticle() {
	a := article{id: "arrival", name: "A letter from the north shore", feed: "Field Notes", folder: "Outdoors", published: time.Now(),
		html: "<p>The first boat came back with a letter from the weather station across the lake.</p>"}
	a.text = reader.Text(a.html)
	s.load(append([]article{a}, s.ordered(s.items)...))
	s.refresh.DefaultAction().SetText("Sample loaded")
	s.refresh.DefaultAction().SetEnabled(false)
}
