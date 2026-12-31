package reader

import (
	"testing"
	"time"
)

func TestPreviewMetadata(t *testing.T) {
	published := time.Date(2026, 11, 4, 12, 0, 0, 0, time.Local)
	for _, sample := range []struct{ input, want string }{
		{"Paper Title By Mira Bell 4 Nov 2026 Snow", "Snow"},
		{"Title Mira Bell 2026-11-04 Snow", "Snow"},
		{"Mira Bell November 4, 2026 Snow", "Snow"},
		{"Mira Bell returned home.", "Mira Bell returned home."},
		{"Title Mira Bell 4 November 2025 Snow", "Mira Bell 4 November 2025 Snow"},
		{"By Mira Bell 4 November 20260", "By Mira Bell 4 November 20260"},
		{"A story by Mira Bell 4 Nov 2026", "A story by Mira Bell 4 Nov 2026"},
	} {
		if got := Preview(sample.input, "Paper", "Title", "Mira Bell", published); got != sample.want {
			t.Errorf("Preview(%q) = %q, want %q", sample.input, got, sample.want)
		}
	}
}

func TestText(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"empty", " \t\n", ""},
		{"inline", `Fresh<b>RSS</b> <a href="https://example.org">guide</a>.`, "FreshRSS guide."},
		{"blocks", "<h1>A</h1><p>B<br>C</p><p>D</p>E", "A B C D E"},
		{"table", "<table><tr><td>red<td>blue</table>", "red blue"},
		{"entities", " \n A&nbsp; &amp;\t&lt;B&gt;  ", "A & <B>"},
		{"malformed", "<p>before<p>after <i>now", "before after now"},
		{"mixed direction", `<p dir="rtl">أخبار Waraq</p><p>Today</p>`, "أخبار Waraq Today"},
		{"hidden content", `<title>title</title><style>css</style><p title="tip">body</p><!-- comment --><script>code</script><iframe>frame</iframe><template>hidden</template><svg><text>icon</text></svg>`, "body"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Text(tc.src); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
