package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/comment"
	"github.com/VasyliskG/lumen-stream/backend/internal/moderation"
	"github.com/VasyliskG/lumen-stream/backend/internal/notification"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

func (a *testApp) viewer(t *testing.T) *client {
	t.Helper()
	c := a.client(t)
	c.register(newEmail())
	return c
}

// report expects success and returns whether the report is new.
func (c *client) report(kind string, id uuid.UUID, reason, details string) bool {
	c.t.Helper()
	var body struct{ IsNew bool }
	c.want(http.StatusOK, "POST", "/reports/"+kind+"/"+id.String(), object{"reason": reason, "details": details}, &body)
	return body.IsNew
}

func appealPath(kind string, id uuid.UUID) string {
	return "/rejections/" + kind + "/" + id.String() + "/appeal"
}

func (c *client) appeal(status int, kind string, id uuid.UUID, text string) {
	c.t.Helper()
	c.want(status, "POST", appealPath(kind, id), object{"text": text}, nil)
}

func (c *client) rejection(kind string, id uuid.UUID) rejectionBody {
	c.t.Helper()
	var found rejectionBody
	c.want(http.StatusOK, "GET", "/rejections/"+kind+"/"+id.String(), nil, &found)
	return found
}

func (c *client) onlyItem(query string) queueItemBody {
	c.t.Helper()
	items := c.queue(query).Items
	if len(items) != 1 {
		c.t.Fatalf("queue%s has %d items, want 1: %+v", query, len(items), items)
	}
	return items[0]
}

func (c *client) wantEmptyQueue() {
	c.t.Helper()
	if items := c.queue("").Items; len(items) != 0 {
		c.t.Errorf("queue = %+v, want nothing", items)
	}
}

func decisionPath(item queueItemBody) string {
	return "/moderation/queue/" + item.ID.String() + "/decision"
}

func (c *client) decideItem(status int, item queueItemBody, outcome, reason string) {
	c.t.Helper()
	c.want(status, "POST", decisionPath(item),
		object{"outcome": outcome, "reason": reason, "contentVersion": item.ContentVersion}, nil)
}

func (a *testApp) ownerID(t *testing.T, channelID uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := a.pool.QueryRow(t.Context(), "SELECT owner_id FROM channels WHERE id = $1", channelID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (a *testApp) contentStatus(t *testing.T, kind string, id uuid.UUID) string {
	t.Helper()
	var status string
	if err := a.pool.QueryRow(t.Context(), fmt.Sprintf("SELECT status FROM %ss WHERE id = $1", kind), id).Scan(&status); err != nil {
		t.Fatal(err)
	}
	return status
}

func (a *testApp) wantContent(t *testing.T, kind string, id uuid.UUID, want string) {
	t.Helper()
	if got := a.contentStatus(t, kind, id); got != want {
		t.Errorf("%s = %s, want %s", kind, got, want)
	}
}

// checkComment runs the worker for the current version.
func (a *testApp) checkComment(t *testing.T, id uuid.UUID, verdict string) uuid.UUID {
	t.Helper()
	external := uuid.New()
	items := []object{{"position": 0, "label": "comment", "kind": "text", "text": "Перевірений текст", "imageUrl": nil}}
	a.moderation.set(func() {
		a.moderation.next = &storedCheck{ID: external, Verdict: verdict, Findings: []object{}, Items: items}
		a.moderation.checks[external] = a.moderation.next
	})
	client, err := moderation.NewClient(a.moderation.url, "key")
	if err != nil {
		t.Fatal(err)
	}
	var version int32
	if err := a.pool.QueryRow(t.Context(), "SELECT content_version FROM comments WHERE id = $1", id).Scan(&version); err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(outbox.CommentEvent{CommentID: id, ContentVersion: version})
	if err != nil {
		t.Fatal(err)
	}
	if err := moderation.NewChecker(a.pool, a.files, client, a.logger).HandleComment(t.Context(), payload); err != nil {
		t.Fatal(err)
	}
	return external
}

func (a *testApp) newComment(t *testing.T, author *client, videoID uuid.UUID, verdict string) uuid.UUID {
	t.Helper()
	var created commentBody
	author.want(http.StatusAccepted, "POST", "/videos/"+videoID.String()+"/comments", object{"body": "Мій коментар"}, &created)
	a.checkComment(t, created.ID, verdict)
	return created.ID
}

// auditDetails returns the details of the newest entry with this action.
func (a *testApp) auditDetails(t *testing.T, action string) map[string]any {
	t.Helper()
	var raw []byte
	if err := a.pool.QueryRow(t.Context(),
		"SELECT details FROM audit_log WHERE action = $1 ORDER BY id DESC LIMIT 1", action).Scan(&raw); err != nil {
		t.Fatalf("audit entry %s: %v", action, err)
	}
	details := map[string]any{}
	if err := json.Unmarshal(raw, &details); err != nil {
		t.Fatal(err)
	}
	return details
}

// The whole way of a video: two reports, a rejection, an appeal and the return.
func TestReportedVideoReturnsAfterAppeal(t *testing.T) {
	app := newTestApp(t)
	owner, ch := app.author(t)
	app.approve(t, "channel", ch.ID)
	id := app.publishedVideo(t, owner)
	other := app.publishedVideo(t, owner)
	guest, first, second := app.client(t), app.viewer(t), app.viewer(t)
	moderator, modUser := app.moderator(t)
	videoPath := "/videos/" + id.String()
	first.want(http.StatusNoContent, "PUT", videoPath+"/like", nil, nil)
	list := first.newPlaylist(false)
	first.addToPlaylist(http.StatusNoContent, list.ID, id)
	first.watch(http.StatusNoContent, id, uuid.New(), "start", 0)

	seesVideo := func() []bool {
		inList := func(who *client, path string) bool { return strings.Contains(who.raw(path), id.String()) }
		return []bool{
			guest.do("GET", videoPath, nil, nil).StatusCode == http.StatusOK,
			guest.do("GET", videoPath+"/comments", nil, nil).StatusCode == http.StatusOK,
			guest.do("GET", videoPath+"/hls/master.m3u8", nil, nil).StatusCode != http.StatusNotFound,
			inList(guest, "/videos"), inList(guest, "/channels/"+ch.ID.String()+"/videos"),
			inList(guest, "/videos/"+other.String()+"/similar"), inList(first, "/history"),
			inList(first, playlistPath(list.ID)),
		}
	}
	before := seesVideo()
	var old, returned videoBody
	guest.want(http.StatusOK, "GET", videoPath, nil, &old)

	if !first.report("video", id, "violence", " Бійка на другій хвилині ") || !second.report("video", id, "spam", "") {
		t.Error("a report is not new")
	}
	if first.report("video", id, "other", "Ще раз") {
		t.Error("the second report of one person is new")
	}
	if got := seesVideo(); !slices.Equal(got, before) {
		t.Errorf("reports have hidden the video: %v, before %v", got, before)
	}
	item := moderator.onlyItem("")
	if item.Source != moderation.SourceReport || item.ContentID != id || !item.CanDecide || item.Appeal != nil || item.Reports == nil {
		t.Fatalf("item = %+v", item)
	}
	if r := item.Reports; r.People != 2 || r.IsOutdated || !slices.Equal(r.Details, []string{"Бійка на другій хвилині"}) ||
		!slices.Equal(r.Reasons, []reasonCountBody{{"spam", 1}, {"violence", 1}}) {
		t.Errorf("reports = %+v", r)
	}

	// The moderation service takes no part in it.
	app.moderation.set(func() { app.moderation.status = http.StatusServiceUnavailable; app.moderation.calls = nil })
	moderator.decideItem(http.StatusBadRequest, item, "reject", "")
	moderator.want(http.StatusBadRequest, "POST", decisionPath(item), object{"outcome": "reject", "reason": "Насильство"}, nil)
	moderator.decideItem(http.StatusNoContent, item, "reject", "Насильство")
	moderator.decideItem(http.StatusNoContent, item, "reject", "Насильство") // a double click
	if len(app.moderation.calls) != 0 {
		t.Errorf("calls to the service = %v", app.moderation.calls)
	}
	if got := seesVideo(); slices.Contains(got, true) {
		t.Errorf("the rejected video is still visible: %v", got)
	}
	moderator.wantEmptyQueue()
	details := app.auditDetails(t, "report.decide")
	if details["reports"] != 2.0 || details["outcome"] != "reject" || details["reason"] != "Насильство" {
		t.Errorf("audit = %v", details)
	}
	app.deliver(t)
	if news := owner.wantNews(notification.KindVideoRejected); text(news[0].Payload.Reason) != "Насильство" {
		t.Errorf("news = %+v", news[0])
	}
	var mine studioVideoBody
	owner.want(http.StatusOK, "GET", "/studio"+videoPath, nil, &mine)
	if mine.Status != video.StatusRejected || text(mine.Reason) != "Насильство" {
		t.Errorf("studio = %+v", mine)
	}

	owner.appeal(http.StatusCreated, "video", id, " Це кадри з фільму ")
	owner.appeal(http.StatusConflict, "video", id, "Ще раз")
	appeal := moderator.onlyItem("?source=appeal")
	if !appeal.CanDecide {
		t.Error("the only moderator cannot decide the appeal")
	}
	another, _ := app.moderator(t)
	if moderator.onlyItem("").CanDecide {
		t.Error("the same moderator can decide although there is another one")
	}
	var refused errorBody
	moderator.want(http.StatusForbidden, "POST", decisionPath(appeal), object{"outcome": "allow"}, &refused)
	if refused.Code != "other_moderator" {
		t.Errorf("error = %+v", refused)
	}
	appeal = another.onlyItem("")
	if a := appeal.Appeal; appeal.Source != moderation.SourceAppeal || !appeal.CanDecide || a == nil ||
		*a != (queueAppealBody{"Це кадри з фільму", "Насильство", true}) {
		t.Errorf("appeal = %+v", appeal)
	}
	another.decideItem(http.StatusNoContent, appeal, "allow", "")
	if got := seesVideo(); !slices.Equal(got, before) {
		t.Errorf("after the appeal = %v, before %v", got, before)
	}
	guest.want(http.StatusOK, "GET", videoPath, nil, &returned)
	if returned.ViewCount != old.ViewCount || returned.LikeCount != 1 || !returned.PublishedAt.Equal(*old.PublishedAt) {
		t.Errorf("returned = %+v, old = %+v", returned, old)
	}
	app.deliver(t)
	app.deliver(t)
	news := owner.wantNews(notification.KindAppealApproved, notification.KindVideoRejected)
	if text(news[0].Payload.AppealAbout) != "video" || news[0].Payload.VideoTitle == nil {
		t.Errorf("news = %+v", news[0])
	}
	if raw := owner.raw("/notifications") + owner.raw("/studio/videos"); strings.Contains(raw, modUser.ID.String()) || strings.Contains(raw, "Бійка") {
		t.Error("the author learns about the moderator or the reports")
	}

	// The decision about this version is final.
	if !app.viewer(t).report("video", id, "violence", "") {
		t.Error("a report after the decision is not accepted")
	}
	another.wantEmptyQueue()
	owner.want(http.StatusNotFound, "GET", "/rejections/video/"+id.String(), nil, nil)
}

func TestReportAccess(t *testing.T) {
	app := newTestApp(t)
	owner, ch := app.author(t)
	id := app.publishedVideo(t, owner)
	viewer := app.viewer(t)
	ownComment := app.newComment(t, viewer, id, "allow")
	hiddenComment := app.newComment(t, viewer, id, "reject")
	hiddenVideo := uuid.MustParse(app.processedVideo(t, owner))
	report := object{"reason": "spam", "details": ""}
	for _, tc := range []struct {
		name   string
		who    *client
		target string
		body   object
		status int
	}{
		{"guest", app.client(t), "video/" + id.String(), report, http.StatusUnauthorized},
		{"own video", owner, "video/" + id.String(), report, http.StatusForbidden},
		{"own comment", viewer, "comment/" + ownComment.String(), report, http.StatusForbidden},
		{"hidden comment", owner, "comment/" + hiddenComment.String(), report, http.StatusNotFound},
		{"hidden video", viewer, "video/" + hiddenVideo.String(), report, http.StatusNotFound},
		{"unknown", viewer, "video/" + uuid.NewString(), report, http.StatusNotFound},
		{"channel", viewer, "channel/" + ch.ID.String(), report, http.StatusNotFound},
		{"unknown type", viewer, "user/" + ch.ID.String(), report, http.StatusNotFound},
		{"unknown reason", viewer, "video/" + id.String(), object{"reason": "boring"}, http.StatusBadRequest},
		{"long details", viewer, "video/" + id.String(), object{"reason": "spam", "details": strings.Repeat("ї", 501)}, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.who.t = t
			tc.who.want(tc.status, "POST", "/reports/"+tc.target, tc.body, nil)
		})
	}
	viewer.t, owner.t = t, t
	moderator, _ := app.moderator(t)
	moderator.wantEmptyQueue()
	if !owner.report("comment", ownComment, "insult", "") {
		t.Error("the author of the video cannot report a comment under it")
	}
	var limited int
	for range 25 {
		if viewer.do("POST", "/reports/video/"+id.String(), report, nil).StatusCode == http.StatusTooManyRequests {
			limited++
		}
	}
	if limited == 0 {
		t.Error("reports have no limit")
	}
}

func TestDismissedReportsDoNotReturn(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	videoID := app.publishedVideo(t, owner)
	author := app.viewer(t)
	id := app.newComment(t, author, videoID, "allow")
	moderator, _ := app.moderator(t)

	app.viewer(t).report("comment", id, "insult", "")
	item := moderator.onlyItem("?source=report")
	if len(moderator.queue("?source=check").Items)+len(moderator.queue("?source=appeal").Items) != 0 {
		t.Error("the filter shows a report among others")
	}
	moderator.want(http.StatusBadRequest, "GET", "/moderation/queue?source=else", nil, nil)
	moderator.decideItem(http.StatusNoContent, item, "allow", "")
	app.wantContent(t, "comment", id, "published")
	app.viewer(t).report("comment", id, "spam", "")
	moderator.wantEmptyQueue()

	// A new version can be reported again.
	author.want(http.StatusAccepted, "PUT", "/comments/"+id.String(), object{"body": "Інший текст"}, nil)
	app.checkComment(t, id, "allow")
	app.viewer(t).report("comment", id, "spam", "")
	if item := moderator.onlyItem(""); item.Reports.People != 1 {
		t.Errorf("reports = %+v, want only the ones about the new version", item.Reports)
	}
}

// An edit does not get rid of reports, but the moderator learns about it.
func TestReportsFollowChangedContent(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	videoID := app.publishedVideo(t, owner)
	author, reporter := app.viewer(t), app.viewer(t)
	id := app.newComment(t, author, videoID, "allow")
	moderator, _ := app.moderator(t)
	edit := func(body string) {
		author.want(http.StatusAccepted, "PUT", "/comments/"+id.String(), object{"body": body}, nil)
	}

	reporter.report("comment", id, "insult", "")
	seen := moderator.onlyItem("")
	edit("Майже той самий текст")
	moderator.wantEmptyQueue()
	moderator.decideItem(http.StatusConflict, seen, "reject", "Образа")
	app.checkComment(t, id, "allow")
	// The moderator still has the old text on the screen.
	moderator.decideItem(http.StatusConflict, seen, "reject", "Образа")
	app.wantContent(t, "comment", id, "published")
	item := moderator.onlyItem("")
	if item.ID != seen.ID || !item.Reports.IsOutdated || item.ContentVersion != 2 {
		t.Errorf("item = %+v", item)
	}
	if !reporter.report("comment", id, "insult", "") {
		t.Error("the new version cannot be reported")
	}
	if item = moderator.onlyItem(""); item.Reports.People != 1 || item.Reports.IsOutdated {
		t.Errorf("reports = %+v, want one person", item.Reports)
	}

	// The next version waits for a check of its own: one item, with the reports.
	edit("Третій текст")
	app.checkComment(t, id, "review")
	item = moderator.onlyItem("")
	if item.Source != moderation.SourceCheck || item.Reports == nil || item.Reports.People != 1 {
		t.Fatalf("item = %+v", item)
	}
	moderator.decideItem(http.StatusNoContent, item, "allow", "")
	moderator.wantEmptyQueue()
	if details := app.auditDetails(t, "moderation.decide"); details["reports"] != 1.0 {
		t.Errorf("audit = %v", details)
	}
}

// The automatic check has allowed the content once, so after a rejection by
// reports a small edit must not publish it again.
func TestEditAfterReportedRejectionNeedsModerator(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	videoID := app.publishedVideo(t, owner)
	author := app.viewer(t)
	id := app.newComment(t, author, videoID, "allow")
	moderator, _ := app.moderator(t)
	edit := func(body string) {
		author.want(http.StatusAccepted, "PUT", "/comments/"+id.String(), object{"body": body}, nil)
	}
	app.viewer(t).report("comment", id, "insult", "")
	moderator.decideItem(http.StatusNoContent, moderator.onlyItem(""), "reject", "Образа")

	edit("Той самий текст.")
	external := app.checkComment(t, id, "allow")
	app.wantContent(t, "comment", id, "review")
	item := moderator.onlyItem("")
	if item.Source != moderation.SourceCheck || text(item.Note) != "reported_before" {
		t.Errorf("item = %+v", item)
	}
	moderator.decideItem(http.StatusNoContent, item, "allow", "")
	app.wantContent(t, "comment", id, "published")
	if app.moderation.checks[external].Decision != nil {
		t.Error("the service got a decision about a check that it had allowed")
	}

	// A person has allowed it, so the automatic check is trusted again.
	edit("Новий текст")
	app.checkComment(t, id, "allow")
	app.wantContent(t, "comment", id, "published")
}

// The service answers a repeated key with the old verdict.
func TestRepeatedCheckKeepsModeratorDecision(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	videoID := app.publishedVideo(t, owner)
	author := app.viewer(t)
	moderator, _ := app.moderator(t)
	id := app.newComment(t, author, videoID, "reject")
	author.appeal(http.StatusCreated, "comment", id, "Тут немає образ")
	moderator.decideItem(http.StatusNoContent, moderator.onlyItem(""), "allow", "")

	app.setCommentStatus(t, id, comment.StatusModeration)
	app.checkComment(t, id, "reject")
	app.wantContent(t, "comment", id, "published")

	app.viewer(t).report("comment", id, "spam", "")
	moderator.wantEmptyQueue()
}

func TestAppealsForEveryType(t *testing.T) {
	app := newTestApp(t)
	owner, ch := app.author(t)
	ownerID := app.ownerID(t, ch.ID)
	videoID := app.publishedVideo(t, owner)
	rejectedVideo := app.queuedVideo(t, owner)
	first, _ := app.moderator(t)
	second, _ := app.moderator(t)
	first.decide(http.StatusNoContent, rejectedVideo, "reject", "Реклама")
	app.checkName(t, "channel", ch.ID, "reject")
	list := owner.newPlaylist(true)
	app.checkName(t, "playlist", list.ID, "reject")
	stranger := app.viewer(t)

	for _, tc := range []struct {
		kind     string
		id       uuid.UUID
		byPerson bool
		reason   string
	}{
		{"video", rejectedVideo.content, true, "Реклама"},
		{"comment", app.newComment(t, owner, videoID, "reject"), false, "comment_violation"},
		{"channel", ch.ID, false, "channel_violation"},
		{"playlist", list.ID, false, "playlist_title"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			for _, c := range []*client{owner, first, second, stranger} {
				c.t = t
			}
			// All types share the limit.
			if err := app.limiter.Reset(t.Context(), appealLimit, ownerID.String()); err != nil {
				t.Fatal(err)
			}
			stranger.want(http.StatusNotFound, "GET", "/rejections/"+tc.kind+"/"+tc.id.String(), nil, nil)
			stranger.appeal(http.StatusNotFound, tc.kind, tc.id, "Моє")
			owner.appeal(http.StatusBadRequest, tc.kind, tc.id, " \n")
			owner.appeal(http.StatusBadRequest, tc.kind, tc.id, strings.Repeat("ї", 1001))
			if got := owner.rejection(tc.kind, tc.id); got.Reason != tc.reason || got.Appeal != nil {
				t.Errorf("rejection = %+v", got)
			}
			owner.appeal(http.StatusCreated, tc.kind, tc.id, "Помилка")
			item := second.onlyItem("")
			if string(item.ContentType) != tc.kind || item.Appeal == nil || item.Appeal.IsRejectedByPerson != tc.byPerson ||
				item.Appeal.RejectionReason != tc.reason {
				t.Errorf("item = %+v", item)
			}
			second.decideItem(http.StatusBadRequest, item, "reject", "")
			second.decideItem(http.StatusBadRequest, item, "reject", "video_title")
			second.decideItem(http.StatusNoContent, item, "reject", "Перевірено ще раз")
			app.wantContent(t, tc.kind, tc.id, "rejected")
			got := owner.rejection(tc.kind, tc.id)
			if got.Appeal == nil || got.Appeal.Status != "rejected" || text(got.Appeal.Answer) != "Перевірено ще раз" {
				t.Errorf("rejection = %+v", got)
			}
			owner.appeal(http.StatusConflict, tc.kind, tc.id, "Ще раз")
			second.wantEmptyQueue()
			app.deliver(t)
			news := owner.notifications()[0]
			if news.Kind != notification.KindAppealRejected || text(news.Payload.AppealAbout) != tc.kind ||
				text(news.Payload.Reason) != "Перевірено ще раз" {
				t.Errorf("news = %+v", news)
			}
		})
	}
	owner.t = t
	owner.appeal(http.StatusConflict, "video", videoID, "Воно опубліковане")
	owner.want(http.StatusNotFound, "GET", "/rejections/video/"+videoID.String(), nil, nil)
}

func TestApprovedNamesAreShown(t *testing.T) {
	app := newTestApp(t)
	owner, ch := app.author(t)
	moderator, _ := app.moderator(t)
	app.checkName(t, "channel", ch.ID, "reject")
	list := owner.newPlaylist(true)
	app.checkName(t, "playlist", list.ID, "reject")
	guest := app.client(t)
	guest.want(http.StatusNotFound, "GET", playlistPath(list.ID), nil, nil)

	owner.appeal(http.StatusCreated, "channel", ch.ID, "Це моє ім'я")
	owner.appeal(http.StatusCreated, "playlist", list.ID, "Звичайна назва")
	for _, item := range moderator.queue("").Items {
		moderator.decideItem(http.StatusNoContent, item, "allow", "")
	}
	guest.want(http.StatusOK, "GET", playlistPath(list.ID), nil, nil)
	if got := guest.channel(ch.ID).Title; got != ch.Title {
		t.Errorf("title = %q, want %q", got, ch.Title)
	}
	app.deliver(t)
	news := owner.wantNews(notification.KindAppealApproved, notification.KindAppealApproved,
		notification.KindPlaylistRejected, notification.KindChannelRejected)
	if got := text(news[0].Payload.Reason); got != "no_violations" {
		t.Errorf("reason = %q, want the code of an approval without words", got)
	}
}

func TestAppealAgainstOldVersionCloses(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	videoID := app.publishedVideo(t, owner)
	author := app.viewer(t)
	id := app.newComment(t, author, videoID, "reject")
	moderator, _ := app.moderator(t)
	author.appeal(http.StatusCreated, "comment", id, "Помилка")
	item := moderator.onlyItem("")
	author.want(http.StatusAccepted, "PUT", "/comments/"+id.String(), object{"body": "Інший текст"}, nil)
	moderator.wantEmptyQueue()
	moderator.decideItem(http.StatusConflict, item, "allow", "")
	app.wantContent(t, "comment", id, "moderation")
	author.appeal(http.StatusConflict, "comment", id, "Ще не відхилено")

	app.checkComment(t, id, "reject")
	if got := author.rejection("comment", id); got.Appeal != nil {
		t.Errorf("the new version has the old appeal: %+v", got.Appeal)
	}
	author.appeal(http.StatusCreated, "comment", id, "Знову помилка")
	if got := moderator.onlyItem(""); got.ID == item.ID || got.Appeal.Text != "Знову помилка" {
		t.Errorf("item = %+v", got)
	}
}

func TestOnlyModeratorDecidesOwnRejection(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	q := app.queuedVideo(t, owner)
	moderator, _ := app.moderator(t)
	moderator.decide(http.StatusNoContent, q, "reject", "Реклама")
	owner.appeal(http.StatusCreated, "video", q.content, "Не реклама")
	// A blocked moderator cannot help.
	_, blockedUser := app.moderator(t)
	app.exec(t, "UPDATE users SET is_blocked = true WHERE id = $1", blockedUser.ID)
	moderator.decideItem(http.StatusNoContent, moderator.onlyItem(""), "allow", "")
	details := app.auditDetails(t, "appeal.decide")
	if details["isSameModerator"] != true || details["rejectedBy"] != "moderator" || details["isOwnContent"] != nil {
		t.Errorf("audit = %v", details)
	}
}

func TestModeratorDoesNotDecideOwnContent(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	videoID := app.publishedVideo(t, owner)
	author, authorUser := app.moderator(t)
	id := app.newComment(t, author, videoID, "allow")
	app.viewer(t).report("comment", id, "spam", "")
	another, _ := app.moderator(t)
	item := author.onlyItem("")
	if item.CanDecide {
		t.Error("the author can decide about the own comment")
	}
	author.decideItem(http.StatusForbidden, item, "allow", "")
	another.decideItem(http.StatusNoContent, item, "reject", "Спам")
	if raw := author.raw("/rejections/comment/" + id.String()); strings.Contains(raw, authorUser.ID.String()) {
		t.Errorf("rejection = %s", raw)
	}
}

func TestComplaintsAtTheSameTime(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	id := app.publishedVideo(t, owner)
	first, _ := app.moderator(t)
	second, _ := app.moderator(t)
	const people = 6
	var wg sync.WaitGroup
	for range people {
		viewer := app.viewer(t)
		for range 2 { // a double click
			wg.Go(func() {
				resp := viewer.do("POST", "/reports/video/"+id.String(), object{"reason": "spam"}, nil)
				if resp.StatusCode != http.StatusOK {
					t.Errorf("report = %d", resp.StatusCode)
				}
			})
		}
	}
	wg.Wait()
	item := first.onlyItem("")
	if item.Reports.People != people {
		t.Errorf("people = %d, want %d", item.Reports.People, people)
	}

	statuses := make([]int, 2)
	wg.Go(func() {
		statuses[0] = first.do("POST", decisionPath(item), object{"outcome": "allow", "contentVersion": 1}, nil).StatusCode
	})
	wg.Go(func() {
		statuses[1] = second.do("POST", decisionPath(item),
			object{"outcome": "reject", "reason": "Спам", "contentVersion": 1}, nil).StatusCode
	})
	wg.Wait()
	got := fmt.Sprint(statuses, app.contentStatus(t, "video", id))
	if got != "[204 409]published" && got != "[409 204]rejected" {
		t.Errorf("result = %s", got)
	}

	rejected := app.queuedVideo(t, owner)
	first.decide(http.StatusNoContent, rejected, "reject", "Реклама")
	for i := range statuses {
		wg.Go(func() {
			statuses[i] = owner.do("POST", appealPath("video", rejected.content), object{"text": "Ні"}, nil).StatusCode
		})
	}
	wg.Wait()
	slices.Sort(statuses)
	if !slices.Equal(statuses, []int{http.StatusCreated, http.StatusConflict}) {
		t.Errorf("appeals = %v", statuses)
	}
}

func TestStatsKeepSourcesApart(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	videoID := app.publishedVideo(t, owner)
	author := app.viewer(t)
	moderator, _ := app.moderator(t)

	reported := app.newComment(t, author, videoID, "allow")
	app.viewer(t).report("comment", reported, "spam", "")
	moderator.decideItem(http.StatusNoContent, moderator.onlyItem(""), "reject", "Спам")
	kept := app.newComment(t, author, videoID, "allow")
	app.viewer(t).report("comment", kept, "spam", "")
	moderator.decideItem(http.StatusNoContent, moderator.onlyItem(""), "allow", "")
	appealed := app.newComment(t, author, videoID, "reject")
	author.appeal(http.StatusCreated, "comment", appealed, "Помилка")
	moderator.decideItem(http.StatusNoContent, moderator.onlyItem(""), "allow", "")

	var got moderationStatsBody
	moderator.want(http.StatusOK, "GET", "/moderation/stats", nil, &got)
	got.Categories = nil
	want := moderationStatsBody{
		Days: 7, Allowed: 2, Rejected: 1, Reports: reportStatsBody{Confirmed: 1, Dismissed: 1}, Appeals: appealStatsBody{Approved: 1},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("stats = %+v, want %+v", got, want)
	}
}

// An edit moves reported content to an ordinary check. The author must not close
// the reports there.
func TestModeratorDoesNotDecideOwnCheck(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	videoID := app.publishedVideo(t, owner)
	author, _ := app.moderator(t)
	id := app.newComment(t, author, videoID, "allow")
	app.viewer(t).report("comment", id, "spam", "")
	author.want(http.StatusAccepted, "PUT", "/comments/"+id.String(), object{"body": "Інший текст"}, nil)
	external := app.checkComment(t, id, "review")

	another, anotherUser := app.moderator(t)
	item := author.onlyItem("")
	if item.Source != moderation.SourceCheck || item.CanDecide {
		t.Errorf("item = %+v", item)
	}
	author.decideItem(http.StatusForbidden, item, "allow", "")
	app.wantContent(t, "comment", id, "review")
	if app.moderation.checks[external].Decision != nil {
		t.Error("the service got the refused decision")
	}
	if !another.onlyItem("").CanDecide {
		t.Error("another moderator cannot decide")
	}

	// Without anybody else the work goes on, and the log shows it.
	app.exec(t, "UPDATE users SET is_blocked = true WHERE id = $1", anotherUser.ID)
	author.decideItem(http.StatusNoContent, author.onlyItem(""), "allow", "")
	if details := app.auditDetails(t, "moderation.decide"); details["isOwnContent"] != true || details["reports"] != 1.0 {
		t.Errorf("audit = %v", details)
	}
}

// With two moderators, one of whom is the author, the other one decides twice.
func TestAuthorDoesNotApproveOwnAppeal(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	videoID := app.publishedVideo(t, owner)
	author, _ := app.moderator(t)
	another, _ := app.moderator(t)
	id := app.newComment(t, author, videoID, "review")
	another.decideItem(http.StatusNoContent, another.onlyItem(""), "reject", "Спам")
	author.appeal(http.StatusCreated, "comment", id, "Не спам")

	item := author.onlyItem("")
	if item.CanDecide {
		t.Error("the author can decide on the own appeal")
	}
	author.decideItem(http.StatusForbidden, item, "allow", "")
	app.wantContent(t, "comment", id, "rejected")
	if item = another.onlyItem(""); !item.CanDecide {
		t.Error("nobody can decide on the appeal")
	}
	another.decideItem(http.StatusNoContent, item, "allow", "")
	app.wantContent(t, "comment", id, "published")
	if details := app.auditDetails(t, "appeal.decide"); details["isSameModerator"] != true {
		t.Errorf("audit = %v", details)
	}
}
