package main

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/VasyliskG/lumen-stream/backend/internal/identity"
)

func TestSourcesAreCreditedInReadme(t *testing.T) {
	data, err := os.ReadFile("../../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	var total int64
	for key, s := range sources {
		total += s.Size
		row := "| [" + s.Title + "](" + s.Page + ") | " + s.Author + " | [" + s.License + "](" + s.LicenseURL + ") |"
		if !strings.Contains(string(data), row) {
			t.Errorf("README.md has no row for %s:\n%s", key, row)
		}
		if len(s.SHA256) != 64 || s.Size <= 0 || !strings.HasPrefix(s.URL, "https://") {
			t.Errorf("source %s is not complete: %+v", key, s)
		}
		if strings.Contains(s.License, "NC") || strings.Contains(s.License, "ND") {
			t.Errorf("source %s: the licence %s does not allow this use", key, s.License)
		}
	}
	if total > 1_000_000_000 {
		t.Errorf("sources take %d bytes, the limit is 1 GB", total)
	}
}

func TestVideos(t *testing.T) {
	users := map[string]demoUser{}
	for _, u := range demoUsers {
		users[u.Key] = u
	}
	keys, titles, used, held, shorts := map[string]bool{}, map[string]bool{}, map[string]bool{}, 0, 0
	for _, v := range demoVideos {
		src, ok := sources[v.Clip.Source]
		if !ok {
			t.Errorf("%s: unknown source %q", v.Key, v.Clip.Source)
		}
		used[v.Clip.Source] = true
		if keys[v.Key] || titles[v.Title] {
			t.Errorf("%s: the key or the title repeats, so a second run would mix the videos", v.Key)
		}
		keys[v.Key], titles[v.Title] = true, true
		if users[v.Author].Channel == nil {
			t.Errorf("%s: %q has no channel", v.Key, v.Author)
		}
		shortest := 20 * time.Second
		if v.Clip.Upright {
			shorts++
			shortest = 10 * time.Second
		}
		if v.Clip.Length < shortest || v.Clip.Length > time.Minute {
			t.Errorf("%s: the length is %s, want %s to 60 seconds", v.Key, v.Clip.Length, shortest)
		}
		text := v.Title + "\n" + v.Description + "\n" + strings.Join(v.Tags, "\n") + "\n" + src.credit(v.Clip)
		if utf8.RuneCountInString(v.Title) > 120 || utf8.RuneCountInString(text) > 5000 || len(v.Tags) > 15 {
			t.Errorf("%s: the texts are too long", v.Key)
		}
		checkRules(t, v.Key, text, v.Held, false)
		if v.Held {
			held++
			if len(v.LikedBy)+len(v.SeenBy) > 0 {
				t.Errorf("%s: nobody can watch a held video", v.Key)
			}
		}
		for _, u := range slices.Concat(v.LikedBy, v.SeenBy) {
			if _, ok := users[u]; !ok || u == v.Author {
				t.Errorf("%s: %q cannot watch it as a viewer", v.Key, u)
			}
		}
	}
	if held != 1 {
		t.Errorf("%d held videos, want 1", held)
	}
	if others := len(demoVideos) - shorts; others < 15 || others > 20 || shorts < 12 || shorts > 15 {
		t.Errorf("%d ordinary and %d short videos, want 15 to 20 and 12 to 15", others, shorts)
	}
	for key := range sources {
		if !used[key] {
			t.Errorf("source %s is not used", key)
		}
	}
}

func TestUsers(t *testing.T) {
	// More registrations in an hour would make every first run wait.
	if len(demoUsers) > 9 {
		t.Errorf("%d users, want at most 9", len(demoUsers))
	}
	keys, authors := map[string]*demoUser{}, map[string]bool{}
	for i, u := range demoUsers {
		if keys[u.Key] != nil {
			t.Errorf("%s repeats", u.Key)
		}
		keys[u.Key] = &demoUsers[i]
		authors[u.Key] = u.Channel != nil
	}
	for _, u := range demoUsers {
		for _, author := range u.Follows {
			if !authors[author] || author == u.Key {
				t.Errorf("%s cannot follow %q", u.Key, author)
			}
		}
		if u.StoppedAt != "" {
			v := videoByKey(t, u.StoppedAt)
			// A finished view would hide the unfinished one.
			if v.Held || slices.Contains(slices.Concat(v.LikedBy, v.SeenBy), u.Key) {
				t.Errorf("%s cannot stop in the middle of %s", u.Key, u.StoppedAt)
			}
		}
	}
	if keys[demoModerator] == nil || keys[demoModerator].Role != identity.RoleModerator {
		t.Error("there is no moderator")
	}
}

func TestComments(t *testing.T) {
	seen, held, rejected := map[string]bool{}, 0, 0
	for _, c := range demoComments {
		if videoByKey(t, c.Video).Held {
			t.Errorf("%q is under a video that nobody sees", c.Body)
		}
		if seen[c.Author+c.Video+c.Body] || strings.TrimSpace(c.Body) != c.Body {
			t.Errorf("a second run cannot recognize %q", c.Body)
		}
		seen[c.Author+c.Video+c.Body] = true
		isRejected := strings.Contains(c.Body, "казино")
		if isRejected {
			rejected++
		}
		if c.Held {
			held++
		}
		checkRules(t, c.Body, c.Body, c.Held, isRejected)
	}
	if held != 1 || rejected != 1 {
		t.Errorf("%d held and %d rejected comments, want one of each", held, rejected)
	}
}

func TestPlaylists(t *testing.T) {
	for _, p := range demoPlaylists {
		for _, key := range p.Videos {
			if videoByKey(t, key).Held {
				t.Errorf("%s: %s is not public", p.Title, key)
			}
		}
	}
}

// checkRules makes sure that a rule stops exactly the texts that should wait or
// be rejected.
func checkRules(t *testing.T, name, text string, held, rejected bool) {
	t.Helper()
	for _, r := range demoRules {
		want := r.Action == "review" && held || r.Action == "reject" && rejected
		if got := strings.Contains(strings.ToLower(text), r.Word); got != want {
			t.Errorf("%s: contains %q = %t, want %t", name, r.Word, got, want)
		}
	}
}

func videoByKey(t *testing.T, key string) demoVideo {
	t.Helper()
	i := slices.IndexFunc(demoVideos, func(v demoVideo) bool { return v.Key == key })
	if i < 0 {
		t.Fatalf("unknown video %q", key)
	}
	return demoVideos[i]
}

func TestPublicCatalog(t *testing.T) {
	c := publicCatalog()
	if len(c.Rules) != 0 {
		t.Error("the rules would judge the texts of real users")
	}
	users, videos := map[string]bool{}, map[string]bool{}
	for _, u := range c.Users {
		users[u.Key] = true
		if u.Role != "" {
			t.Errorf("%s has the role %s", u.Key, u.Role)
		}
	}
	for _, v := range c.Videos {
		videos[v.Key] = true
		if !users[v.Author] {
			t.Errorf("%s: the author %s is left out", v.Key, v.Author)
		}
		checkRules(t, v.Key, v.Title+"\n"+v.Description, false, false)
	}
	for _, comment := range c.Comments {
		if !users[comment.Author] || !videos[comment.Video] {
			t.Errorf("%q has no author or video", comment.Body)
		}
		checkRules(t, comment.Body, comment.Body, false, false)
	}
	for _, p := range c.Playlists {
		for _, key := range p.Videos {
			if !users[p.Owner] || !videos[key] {
				t.Errorf("%s has no owner or no video %s", p.Title, key)
			}
		}
	}
	if len(c.Videos) != len(demoVideos)-1 || len(c.Comments) != len(demoComments)-2 {
		t.Errorf("%d videos and %d comments are left", len(c.Videos), len(c.Comments))
	}
}
