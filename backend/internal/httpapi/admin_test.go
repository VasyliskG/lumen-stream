package httpapi

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/identity"
)

func TestAdminRoutesAccess(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	viewer := app.client(t)
	viewer.register(newEmail())
	moderator, _ := app.moderator(t)
	app.moderation.set(func() { app.moderation.calls = nil })
	id := uuid.NewString()
	for _, route := range [][2]string{
		{"GET", "/admin/users"},
		{"PATCH", "/admin/users/" + id},
		{"POST", "/admin/categories"},
		{"PATCH", "/admin/categories/1"},
		{"GET", "/admin/audit-log"},
		{"GET", clientsPath},
		{"POST", clientsPath},
		{"PUT", clientsPath + "/" + id},
		{"GET", clientsPath + "/" + id + "/keys"},
		{"POST", clientsPath + "/" + id + "/keys"},
		{"DELETE", clientsPath + "/" + id + "/keys/" + id},
	} {
		app.client(t).want(http.StatusUnauthorized, route[0], route[1], object{}, nil)
		for _, who := range []*client{viewer, owner, moderator} {
			who.want(http.StatusForbidden, route[0], route[1], object{}, nil)
		}
	}
	if calls := app.moderation.calls; len(calls) != 0 {
		t.Errorf("calls to the service = %v, want none", calls)
	}
}

func TestAdminCategories(t *testing.T) {
	app := newTestApp(t)
	admin, _ := app.admin(t)

	var created, renamed categoryBody
	admin.want(http.StatusCreated, "POST", "/admin/categories", object{"slug": "books", "name": " Книги ", "nameEn": " Books "}, &created)
	if created.Slug != "books" || created.Name != "Книги" || text(created.NameEn) != "Books" {
		t.Errorf("category = %+v", created)
	}
	var taken errorBody
	admin.want(http.StatusConflict, "POST", "/admin/categories", object{"slug": "books", "name": "Інше", "nameEn": "Other"}, &taken)
	if taken.Fields["slug"] == "" {
		t.Errorf("fields = %v, want the slug", taken.Fields)
	}
	path := "/admin/categories/" + strconv.Itoa(int(created.ID))
	for range 2 { // a repeated request changes nothing
		admin.want(http.StatusOK, "PATCH", path, object{"name": "Література", "nameEn": "Literature"}, &renamed)
	}
	if renamed.ID != created.ID || renamed.Slug != "books" || renamed.Name != "Література" || text(renamed.NameEn) != "Literature" {
		t.Errorf("category = %+v", renamed)
	}
	var all []categoryBody
	admin.want(http.StatusOK, "GET", "/categories", nil, &all)
	if !slices.ContainsFunc(all, func(c categoryBody) bool {
		return c.ID == renamed.ID && c.Name == renamed.Name && text(c.NameEn) == "Literature"
	}) {
		t.Errorf("categories = %+v, want the new one", all)
	}

	for _, wrong := range []object{
		{"slug": "Books", "name": "Книги", "nameEn": "Books"}, {"slug": "b", "name": "Книги", "nameEn": "Books"},
		{"slug": "books\n", "name": "Книги", "nameEn": "Books"}, {"name": "Книги", "nameEn": "Books"},
		{"slug": "music-2", "name": " ", "nameEn": "Books"}, {"slug": "music-2", "name": "Книги", "nameEn": " "},
		{"slug": "music-2", "name": "Книги"}, {"slug": "music-2", "name": "Книги", "nameEn": strings.Repeat("b", 61)},
	} {
		admin.want(http.StatusBadRequest, "POST", "/admin/categories", wrong, nil)
	}
	admin.want(http.StatusBadRequest, "PATCH", path, object{"name": "", "nameEn": "Books"}, nil)
	admin.want(http.StatusBadRequest, "PATCH", path, object{"name": "Книги", "nameEn": "Books", "slug": "other"}, nil)
	admin.want(http.StatusBadRequest, "PATCH", path, object{"name": "Книги"}, nil)
	for _, unknown := range []string{"9999", "99999999", "abc"} {
		admin.want(http.StatusNotFound, "PATCH", "/admin/categories/"+unknown, object{"name": "Книги", "nameEn": "Books"}, nil)
	}

	entries := admin.auditLog("?limit=2").Items
	if len(entries) != 2 || entries[0].Action != "category.update" || entries[1].Action != "category.create" {
		t.Fatalf("audit = %+v", entries)
	}
	var details struct{ Before, After *categoryBody }
	if err := json.Unmarshal(entries[0].Details, &details); err != nil || details.Before.Name != "Книги" || details.After.Name != "Література" ||
		text(details.Before.NameEn) != "Books" || text(details.After.NameEn) != "Literature" {
		t.Errorf("details = %s", entries[0].Details)
	}
}

// A category from before the translation has only the Ukrainian name.
func TestCategoryWithoutTranslation(t *testing.T) {
	app := newTestApp(t)
	admin, _ := app.admin(t)
	id := app.categoryID(t)
	if _, err := app.pool.Exec(t.Context(), "UPDATE categories SET name_en = NULL WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}
	find := func() categoryBody {
		t.Helper()
		var all []categoryBody
		admin.want(http.StatusOK, "GET", "/categories", nil, &all)
		i := slices.IndexFunc(all, func(c categoryBody) bool { return c.ID == id })
		if i < 0 {
			t.Fatalf("categories = %+v, want %d", all, id)
		}
		return all[i]
	}
	before := find()
	if before.NameEn != nil {
		t.Errorf("nameEn = %q, want null", *before.NameEn)
	}
	owner, _ := app.author(t)
	var page videoBody
	owner.want(http.StatusOK, "GET", "/videos/"+app.publishedVideo(t, owner).String(), nil, &page)
	if page.Category.Name != before.Name || page.Category.NameEn != nil {
		t.Errorf("category of a video = %+v", page.Category)
	}
	admin.want(http.StatusOK, "PATCH", "/admin/categories/"+strconv.Itoa(int(id)),
		object{"name": before.Name, "nameEn": "Translated"}, nil)
	if got := find(); got.Name != before.Name || text(got.NameEn) != "Translated" {
		t.Errorf("category = %+v", got)
	}
}

func (c *client) auditLog(query string) pageBody[auditEntryBody] {
	c.t.Helper()
	var page pageBody[auditEntryBody]
	c.want(http.StatusOK, "GET", "/admin/audit-log"+query, nil, &page)
	return page
}

func TestAuditLog(t *testing.T) {
	app := newTestApp(t)
	admin, adminUser := app.admin(t)
	other, otherUser := app.admin(t)
	owner, _ := app.author(t)
	video := app.queuedVideo(t, owner)
	comment := app.queuedComment(t, owner, video.content)
	admin.decide(http.StatusNoContent, comment, "allow", "")
	admin.decide(http.StatusNoContent, video, "reject", "Причина")
	target := app.client(t).register(newEmail())
	other.want(http.StatusOK, "PATCH", "/admin/users/"+target.ID.String(), object{"isBlocked": true}, nil)
	if _, err := app.identity.GrantRole(t.Context(), target.Email, identity.RoleAuthor); err != nil {
		t.Fatal(err)
	}
	// An entry with a target that is not an identifier must not break the list.
	if _, err := app.pool.Exec(t.Context(),
		"INSERT INTO audit_log (action, target_type, target_id) VALUES ('old.action', 'user', 'nobody')"); err != nil {
		t.Fatal(err)
	}

	read := func() []auditEntryBody {
		t.Helper()
		var all []auditEntryBody
		query := "?limit=2"
		for {
			page := admin.auditLog(query)
			all = append(all, page.Items...)
			if page.NextCursor == nil {
				return all
			}
			query = "?limit=2&cursor=" + *page.NextCursor
		}
	}
	text := func(s *string) string {
		if s == nil {
			return "-"
		}
		return *s
	}
	check := func(want [][3]string) {
		t.Helper()
		entries := read()
		for i := 1; i < len(entries); i++ {
			if entries[i].ID >= entries[i-1].ID {
				t.Errorf("entry %d is after %d", entries[i].ID, entries[i-1].ID)
			}
		}
		for i, w := range want {
			if got := [3]string{entries[i].Action, text(entries[i].ActorName), text(entries[i].TargetName)}; got != w {
				t.Errorf("entry %d = %v, want %v", i, got, w)
			}
		}
	}
	var title string
	if err := app.pool.QueryRow(t.Context(), "SELECT title FROM videos WHERE id = $1", video.content).Scan(&title); err != nil {
		t.Fatal(err)
	}
	targetName := "Тест (" + target.Email + ")"
	check([][3]string{
		{"old.action", "-", "-"},
		{"user.update", "-", targetName},
		{"user.update", otherUser.DisplayName, targetName},
		{"moderation.decide", adminUser.DisplayName, title},
		{"moderation.decide", adminUser.DisplayName, "Тест"},
	})

	for _, sql := range []string{"DELETE FROM videos WHERE id = $1", "DELETE FROM users WHERE id = $1"} {
		id := map[bool]uuid.UUID{true: video.content, false: otherUser.ID}[sql[12] == 'v']
		if _, err := app.pool.Exec(t.Context(), sql, id); err != nil {
			t.Fatal(err)
		}
	}
	check([][3]string{
		{"old.action", "-", "-"},
		{"user.update", "-", targetName},
		{"user.update", "-", targetName},
		{"moderation.decide", adminUser.DisplayName, "-"},
		{"moderation.decide", adminUser.DisplayName, "-"},
	})
	admin.want(http.StatusBadRequest, "GET", "/admin/audit-log?cursor=broken", nil, nil)
	admin.want(http.StatusBadRequest, "GET", "/admin/users?q=%00", nil, nil)
}
