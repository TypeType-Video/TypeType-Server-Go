package api

import (
	"net/http/httptest"
	"strings"
	"testing"

	"typetype.dev/server/internal/sabr"
)

func TestNumberedSabrDashKeepsTheTimeline(t *testing.T) {
	tracks := []sabrTrack{{f: &sabr.Format{Itag: 140, MimeType: `audio/mp4; codecs="mp4a.40.2"`}, index: []sabr.SegTime{{StartMs: 0, DurMs: 9985}, {StartMs: 9985, DurMs: 9984}}, first: 1, last: 2}}
	rec := httptest.NewRecorder()
	writeSabrDash(rec, "../vid", "?session=s1", tracks, true)
	body := rec.Body.String()
	for _, want := range []string{
		`<SegmentTemplate timescale="1000" initialization="../vid/140/init?session=s1" media="../vid/140/segment/$Number$?session=s1" startNumber="1">`,
		`<S t="9985" d="9984"/>`,
		"</SegmentTemplate>",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in\n%s", want, body)
		}
	}
	if strings.Contains(body, "SegmentList") {
		t.Fatal("a numbered manifest has no segment list")
	}
}
