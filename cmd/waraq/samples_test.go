package main

import (
	"strings"

	"waraq/internal/reader"
)

// Exercise malformed markup, blocked resources and long scrolling documents.
var samples = []article{
	{id: "lake", name: "Listening to the lake", author: "Mira Bell", folder: "Outdoors", feed: "Field Notes", html: `
		<p>At six the lake was still. From the pier, we could hear a bicycle
		bell on the far bank. Then the first ferry turned the corner.</p>
		<blockquote>A wave reaches the shore long after the boat has gone.</blockquote>
		<p><img width="4096" src="https://example.invalid/lake.jpg"
			alt="Ferry wake crossing the lake at dawn"></p>
		<h2>From the pier</h2>
		<p>We marked the waterline in chalk and waited for the next crossing.
		With each pass, the water climbed a little higher up the steps.</p>
		<table><tr><th>Time</th><th>Height</th></tr>
		<tr><td>06:15</td><td>11 cm</td></tr>
		<tr><td>06:45</td><td>14 cm</td></tr></table>
		<h2>Logbook</h2>
		<p>Back at the boathouse, we compared the morning readings with last week's.
		The same ferry had passed at the same hour. Only the wind had changed.</p>` + strings.Repeat(`
		<p>We took turns on the lower step. One of us called out the height
		while the other noted the time and direction of the wind.</p>`, 60) +
		`<p>Last entry at sunset.</p>`},
	{id: "paging", name: "Paging through a feed", folder: "Technology", feed: "Workshop", original: apiGuide, starred: true, html: `
		<p>Keep the continuation value from each page. Stop when the server
		leaves it out.</p>
		<pre><code>page, err := client.ReadingList(ctx, 100, continuation)
if err != nil {
    return err
}</code></pre>
		<p>See the <a href="https://freshrss.github.io/FreshRSS/en/developers/06_GoogleReader_API.html">FreshRSS API guide</a>.</p>
		<p>A <a href="file:///example.invalid">local file</a> stays plain text.</p>`},
	{id: "arabic", name: "Two ways to read", folder: "Writing", feed: "Notebook", read: true, html: `
		<p dir="rtl">على ضفاف البحيرة، نقرأ أخبار الصباح في Waraq قبل وصول العبارة.</p>
		<p dir="ltr">The Arabic word <b>ورق</b> can refer to paper or leaves.</p>`},
	{id: "ferry", name: "Last boat of the day", folder: "Outdoors", feed: "Lake Bulletin", html: `
		<p><img src="missing.png"></p>
		<p>The return trip leaves at <strong>18:30</strong> from the south pier.
		<p>Bring <em>a warm jacket and`},
}

func sampleLibrary() []article {
	items := demoLibrary()
	for i, fixture := range samples {
		fixture.published = items[i+1].published
		fixture.text = reader.Text(fixture.html)
		items[i+1] = fixture
	}
	return items
}
