package httpapi

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/VasyliskG/lumen-stream/backend/internal/subtitle"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

// say stores the subtitles of a video. Every phrase starts ten seconds after the
// previous one and becomes a line.
func (a *testApp) say(t *testing.T, videoID uuid.UUID, phrases ...string) {
	t.Helper()
	excerpt := subtitle.Excerpt{}
	for i, phrase := range phrases {
		words := []subtitle.Word{}
		for j, word := range strings.Fields(phrase) {
			start := int32(i*10_000 + j*300) //nolint:gosec // a few words
			words = append(words, subtitle.Word{Text: word, StartMs: start, EndMs: start + 300})
		}
		excerpt.Phrases = append(excerpt.Phrases, words)
	}
	err := pgx.BeginFunc(t.Context(), a.pool, func(tx pgx.Tx) error {
		_, err := subtitle.Save(t.Context(), tx, subtitle.Recognized{VideoID: videoID, VideoVersion: 1, Excerpts: []subtitle.Excerpt{excerpt}})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func subtitlesPath(videoID uuid.UUID) string {
	return "/studio/videos/" + videoID.String() + "/subtitles"
}

func (c *client) correct(status int, videoID uuid.UUID, version int32, startMs int, text string) subtitlesBody {
	c.t.Helper()
	var out any
	var saved subtitlesBody
	if status == http.StatusOK {
		out = &saved
	}
	c.want(status, "PUT", subtitlesPath(videoID),
		object{"version": version, "lines": []object{{"startMs": startMs, "text": text}}}, out)
	return saved
}

func TestWhoSeesSubtitles(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	stranger, _ := app.author(t)
	moderator, _ := app.moderator(t)
	guest := app.client(t)
	id := app.newVideo(t, owner).ID
	app.say(t, id, "Добрий день", "до побачення")

	const ok, hidden = http.StatusOK, http.StatusNotFound
	for _, tc := range []struct {
		status           video.Status
		insider, visitor int
	}{
		{video.StatusProcessing, hidden, hidden},
		{video.StatusReview, ok, hidden},
		{video.StatusRejected, ok, hidden},
		{video.StatusPublished, ok, ok},
	} {
		app.setStatus(t, id, tc.status)
		for name, viewer := range map[string]struct {
			client *client
			want   int
		}{
			"owner": {owner, tc.insider}, "moderator": {moderator, tc.insider},
			"stranger": {stranger, tc.visitor}, "guest": {guest, tc.visitor},
		} {
			body := viewer.client.text(viewer.want, "/videos/"+id.String()+"/subtitles.vtt")
			if strings.Contains(body, "Добрий") != (viewer.want == ok) {
				t.Errorf("%s video for %s: %q", tc.status, name, body)
			}
		}
	}
	resp := guest.do("GET", "/videos/"+id.String()+"/subtitles.vtt", nil, nil)
	if got := resp.Header.Get("Content-Type"); got != "text/vtt; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}
	if got := resp.Header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q", got)
	}
}

func TestVideoTellsAboutSubtitles(t *testing.T) {
	app := newTestApp(t)
	author, _ := app.author(t)
	guest := app.client(t)
	file := func(id uuid.UUID) string { return "/videos/" + id.String() + "/subtitles.vtt" }
	shown := func(id uuid.UUID) string {
		t.Helper()
		var body videoBody
		guest.want(http.StatusOK, "GET", "/videos/"+id.String(), nil, &body)
		switch {
		case body.Subtitles == nil:
			guest.text(http.StatusNotFound, file(id))
			return "none"
		case body.Subtitles.IsAutomatic:
			return "automatic"
		}
		return "corrected"
	}

	unknown := app.publishedVideo(t, author)
	silent := app.publishedVideo(t, author)
	app.say(t, silent)
	id := app.publishedVideo(t, author)
	app.say(t, id, "пичемо білий хліб")
	for name, tc := range map[string]struct {
		id   uuid.UUID
		want string
	}{"unknown": {unknown, "none"}, "silent": {silent, "none"}, "speech": {id, "automatic"}} {
		if got := shown(tc.id); got != tc.want {
			t.Errorf("%s: subtitles = %s, want %s", name, got, tc.want)
		}
	}

	visibility := subtitlesPath(id) + "/visibility"
	author.want(http.StatusNoContent, "PUT", visibility, object{"isEnabled": false}, nil)
	if got := shown(id); got != "none" {
		t.Errorf("switched off: subtitles = %s", got)
	}
	author.want(http.StatusNoContent, "PUT", visibility, object{"isEnabled": true}, nil)
	author.want(http.StatusNotFound, "PUT", subtitlesPath(unknown)+"/visibility", object{"isEnabled": true}, nil)

	saved := author.correct(http.StatusOK, id, 1, 0, "Печемо білий хліб")
	if got := shown(id); got != "automatic" {
		t.Errorf("before the decision: subtitles = %s", got)
	}
	app.checkName(t, "subtitles", id, "allow")
	if got := shown(id); got != "corrected" {
		t.Errorf("after the decision: subtitles = %s", got)
	}
	// Removing the only line needs no check, and then there is nothing to turn on.
	removed := author.correct(http.StatusOK, id, saved.Version, 0, " ")
	if got := shown(id); got != "none" || removed.Status != subtitle.StatusPublished {
		t.Errorf("without lines: subtitles = %s, status = %s", got, removed.Status)
	}
}

func TestCorrectSubtitles(t *testing.T) {
	app := newTestApp(t)
	author, _ := app.author(t)
	guest := app.client(t)
	id := app.publishedVideo(t, author)
	seen := func() string { return guest.text(http.StatusOK, "/videos/"+id.String()+"/subtitles.vtt") }

	var before subtitlesBody
	author.want(http.StatusOK, "GET", subtitlesPath(id), nil, &before)
	if before.Status != subtitle.StatusMissing || len(before.Lines) != 0 {
		t.Errorf("before the recognition: %+v", before)
	}
	author.correct(http.StatusNotFound, id, 0, 0, "Рано")

	app.say(t, id, "пичемо білий хліб", "дякую")
	author.want(http.StatusOK, "GET", subtitlesPath(id), nil, &before)
	first := author.correct(http.StatusOK, id, before.Version, 0, "Печемо білий хліб")
	if first.Status != subtitle.StatusModeration || first.Version == before.Version ||
		first.Lines[0].DraftText == nil || *first.Lines[0].DraftText != "Печемо білий хліб" || first.Lines[1].DraftText != nil {
		t.Errorf("saved = %+v", first)
	}
	if again := author.correct(http.StatusOK, id, before.Version, 0, "Печемо білий хліб"); again.Version != first.Version {
		t.Errorf("a repeated request makes version %d from %d", again.Version, first.Version)
	}
	author.correct(http.StatusConflict, id, before.Version, 0, "З іншої вкладки")
	author.correct(http.StatusConflict, id, first.Version, 5, "Такого рядка немає")
	if strings.Contains(seen(), "Печемо") || !strings.Contains(seen(), "пичемо") {
		t.Errorf("viewers see the text that is not approved: %s", seen())
	}

	for name, text := range map[string]string{
		"three rows": strings.Repeat("слово ", 20), "one long word": strings.Repeat("ї", 43), "a control character": "а\u0007б",
	} {
		var failed errorBody
		author.want(http.StatusBadRequest, "PUT", subtitlesPath(id),
			object{"version": first.Version, "lines": []object{{"startMs": 10_000, "text": text}}}, &failed)
		if failed.Fields["lines.10000"] == "" {
			t.Errorf("%s: error = %+v", name, failed)
		}
	}

	app.checkName(t, "subtitles", id, "reject")
	var rejected subtitlesBody
	author.want(http.StatusOK, "GET", subtitlesPath(id), nil, &rejected)
	if rejected.Status != subtitle.StatusRejected || rejected.Reason == nil || *rejected.Reason != "subtitles_violation" {
		t.Errorf("rejected = %+v", rejected)
	}
	if !strings.Contains(seen(), "пичемо") {
		t.Errorf("after the rejection viewers see %s", seen())
	}
	restored := author.correct(http.StatusOK, id, rejected.Version, 0, "пичемо білий хліб")
	if restored.Status != subtitle.StatusPublished || restored.Lines[0].DraftText != nil {
		t.Errorf("restored = %+v", restored)
	}
}

func TestModeratorDecidesAboutSubtitles(t *testing.T) {
	app := newTestApp(t)
	author, _ := app.author(t)
	moderator, _ := app.moderator(t)
	admin, _ := app.admin(t)
	guest := app.client(t)
	for _, outcome := range []string{"allow", "reject"} {
		id := app.publishedVideo(t, author)
		app.say(t, id, "пичемо білий хліб")
		author.correct(http.StatusOK, id, 1, 0, "Печемо білий хліб")
		q := app.queuedName(t, "subtitles", id)

		items := moderator.queue("").Items
		if len(items) != 1 || items[0].ContentType != "subtitles" || items[0].ContentID != id ||
			items[0].VideoID == nil || *items[0].VideoID != id || !items[0].CanDecide {
			t.Fatalf("queue = %+v", items)
		}
		// The service does not answer, so the text comes from the platform.
		app.moderation.set(func() { app.moderation.status = http.StatusInternalServerError })
		if texts := moderator.queue("").Items[0].Texts; len(texts) != 1 || texts[0] != (labeledTextBody{"subtitles", "Печемо білий хліб"}) {
			t.Errorf("texts = %+v", texts)
		}
		app.moderation.set(func() { app.moderation.status = 0 })

		moderator.decide(http.StatusNoContent, q, outcome, "Причина")
		moderator.decide(http.StatusConflict, q, outcome, "Ще раз")
		if n := len(moderator.queue("").Items); n != 0 {
			t.Errorf("%s: %d items are left in the queue", outcome, n)
		}
		file := guest.text(http.StatusOK, "/videos/"+id.String()+"/subtitles.vtt")
		if strings.Contains(file, "Печемо") != (outcome == "allow") {
			t.Errorf("%s: viewers see %s", outcome, file)
		}
		var found subtitlesBody
		author.want(http.StatusOK, "GET", subtitlesPath(id), nil, &found)
		if outcome == "reject" && (found.Reason == nil || *found.Reason != "Причина") {
			t.Errorf("reason = %v", found.Reason)
		}
	}
	if log := admin.raw("/admin/audit-log"); !strings.Contains(log, `"targetType":"subtitles"`) || !strings.Contains(log, `"targetName":"Відео"`) {
		t.Errorf("audit log = %s", log)
	}
}

func TestSearchFindsSpeech(t *testing.T) {
	app := newTestApp(t)
	author, _ := app.author(t)
	guest := app.client(t)
	category, now := app.categoryID(t), time.Now().UTC()
	add := func(title, description string, age time.Duration, phrases ...string) uuid.UUID {
		id := app.publish(t, author, published{title: title, description: description, category: category, at: now.Add(-age)})
		app.say(t, id, phrases...)
		return id
	}
	add("Борщ", "", 4*time.Hour, "сьогодні говоримо про інше")
	add("Кухня", "Рецепт: борщ", 3*time.Hour)
	spoken := add("Розмова", "", 2*time.Hour, "добрий день", "смачний український", "борщ варимо разом", "борщ і ще раз борщ")
	hidden := add("Вимкнені", "", time.Hour, "борщ")
	author.want(http.StatusNoContent, "PUT", subtitlesPath(hidden)+"/visibility", object{"isEnabled": false}, nil)
	private := app.newVideo(t, author).ID
	app.say(t, private, "борщ")

	for _, tc := range []struct {
		name  string
		query url.Values
		want  []string
	}{
		{"speech comes last", url.Values{"q": {"борщ"}, "sort": {"relevance"}}, []string{"Борщ", "Кухня", "Розмова"}},
		{"newest", url.Values{"q": {"борщу"}}, []string{"Розмова", "Кухня", "Борщ"}},
		{"popular", url.Values{"q": {"борщ"}, "sort": {"popular"}}, []string{"Розмова", "Кухня", "Борщ"}},
		{"a phrase on the border of two lines", url.Values{"q": {"український борщ"}, "sort": {"relevance"}}, []string{"Розмова"}},
		{"words far from each other", url.Values{"q": {"добрий борщ"}, "sort": {"relevance"}}, []string{}},
	} {
		for _, limit := range []string{"1", "20"} {
			tc.query.Set("limit", limit)
			tc.query.Del("cursor")
			if got := guest.titles("/videos", tc.query); !slices.Equal(got, tc.want) {
				t.Errorf("%s, limit %s: got %q, want %q", tc.name, limit, got, tc.want)
			}
		}
	}

	moment := func(query string) momentBody {
		t.Helper()
		var page pageBody[videoCardBody]
		guest.want(http.StatusOK, "GET", "/videos?"+query, nil, &page)
		for _, card := range page.Items {
			if card.ID == spoken && card.Moment != nil {
				return *card.Moment
			}
		}
		return momentBody{}
	}
	for query, want := range map[string]momentBody{
		"q=" + url.QueryEscape("борщ"):             {"борщ варимо разом", 20_000},
		"q=" + url.QueryEscape("український борщ"): {"смачний український борщ варимо разом", 10_000},
		"q=" + url.QueryEscape("розмова"):          {},
		"sort=newest":                              {},
	} {
		if got := moment(query); got != want {
			t.Errorf("%s: moment = %+v, want %+v", query, got, want)
		}
	}

	// The search follows the approved text.
	author.correct(http.StatusOK, spoken, 1, 20_000, "вареники варимо разом")
	if got := guest.titles("/videos", url.Values{"q": {"вареники"}}); len(got) != 0 {
		t.Errorf("the search finds the text that is not approved: %q", got)
	}
	app.checkName(t, "subtitles", spoken, "allow")
	if got := guest.titles("/videos", url.Values{"q": {"український вареники"}}); len(got) != 1 {
		t.Errorf("the search does not find the approved text: %q", got)
	}
	if got := moment("q=" + url.QueryEscape("борщ")); got.StartMs != 30_000 {
		t.Errorf("moment = %+v, want the line that is left", got)
	}
}
