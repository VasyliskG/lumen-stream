package httpapi

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/ratelimit"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

type published struct {
	title, description string
	category           int16
	tags               []string
	views              int64
	at                 time.Time
}

// publish creates a public video and returns its ID.
func (a *testApp) publish(t *testing.T, c *client, p published) uuid.UUID {
	t.Helper()
	var created studioVideoBody
	c.want(http.StatusCreated, "POST", "/studio/videos", object{
		"title": p.title, "description": p.description, "categoryId": p.category, "tags": append([]string{}, p.tags...),
	}, &created)
	a.setStatus(t, created.ID, video.StatusPublished)
	_, err := a.pool.Exec(context.Background(),
		"UPDATE videos SET view_count = $2, published_at = $3 WHERE id = $1", created.ID, p.views, p.at)
	if err != nil {
		t.Fatal(err)
	}
	return created.ID
}

// titles follows the cursors and returns the titles of the whole list.
func (c *client) titles(path string, query url.Values) []string {
	c.t.Helper()
	found := []string{}
	for range 10 {
		var page pageBody[videoCardBody]
		c.want(http.StatusOK, "GET", path+"?"+query.Encode(), nil, &page)
		for _, card := range page.Items {
			found = append(found, card.Title)
		}
		if page.NextCursor == nil {
			return found
		}
		query.Set("cursor", *page.NextCursor)
	}
	c.t.Fatal("the list has no end")
	return nil
}

func TestCatalog(t *testing.T) {
	app := newTestApp(t)
	author, channel := app.author(t)
	other, _ := app.author(t)
	guest := app.client(t)
	first := app.categoryID(t)
	now := time.Now().UTC()

	app.publish(t, author, published{title: "Осінь у місті", description: "Вихідні, коли в Карпатах уже сніг",
		category: first, tags: []string{"місто"}, views: 5, at: now.Add(-4 * time.Hour)})
	app.publish(t, author, published{title: "КАРПАТИ взимку", description: "Маршрут на три дні",
		category: first + 1, tags: []string{"гори", "зима"}, views: 5, at: now.Add(-3 * time.Hour)})
	app.publish(t, other, published{title: "Гори поруч", category: first + 1, tags: []string{"гори"},
		views: 90, at: now.Add(-2 * time.Hour)})
	app.publish(t, author, published{title: "Борщ", description: "Рецепт на вечір",
		category: first + 2, views: 0, at: now.Add(-time.Hour)})
	app.newVideo(t, author) // not published, so never in the results

	category := strconv.Itoa(int(first + 1))
	for _, tc := range []struct {
		name  string
		query url.Values
		want  []string
	}{
		{"newest", url.Values{}, []string{"Борщ", "Гори поруч", "КАРПАТИ взимку", "Осінь у місті"}},
		{"popular", url.Values{"sort": {"popular"}}, []string{"Гори поруч", "КАРПАТИ взимку", "Осінь у місті", "Борщ"}},
		{"category", url.Values{"categoryId": {category}}, []string{"Гори поруч", "КАРПАТИ взимку"}},
		{"tag", url.Values{"tag": {" Гори"}}, []string{"Гори поруч", "КАРПАТИ взимку"}},
		{"tag and text", url.Values{"tag": {"гори"}, "q": {"маршрути"}}, []string{"КАРПАТИ взимку"}},
		{"title before description", url.Values{"q": {"карпати"}, "sort": {"relevance"}}, []string{"КАРПАТИ взимку", "Осінь у місті"}},
		{"newest matches", url.Values{"q": {"карпатами"}}, []string{"КАРПАТИ взимку", "Осінь у місті"}},
		{"short word", url.Values{"q": {"у горах"}, "sort": {"relevance"}}, []string{"Гори поруч"}},
		{"relevance without text", url.Values{"sort": {"relevance"}, "categoryId": {category}}, []string{"Гори поруч", "КАРПАТИ взимку"}},
		{"only punctuation", url.Values{"q": {"?! & |"}}, []string{}},
		{"unknown category", url.Values{"categoryId": {"32000"}}, []string{}},
	} {
		for _, limit := range []string{"1", "20"} {
			query := url.Values{"limit": {limit}}
			for key, values := range tc.query {
				query[key] = values
			}
			if got := guest.titles("/videos", query); !slices.Equal(got, tc.want) {
				t.Errorf("%s, limit %s: got %q, want %q", tc.name, limit, got, tc.want)
			}
		}
	}

	ofChannel := guest.titles("/channels/"+channel.ID.String()+"/videos", url.Values{"limit": {"2"}})
	if want := []string{"Борщ", "КАРПАТИ взимку", "Осінь у місті"}; !slices.Equal(ofChannel, want) {
		t.Errorf("channel videos = %q, want %q", ofChannel, want)
	}
	guest.want(http.StatusNotFound, "GET", "/channels/"+uuid.NewString()+"/videos", nil, nil)

	for _, query := range []string{"sort=best", "categoryId=x", "limit=0", "cursor=x", "q=%00", "tag=%ff"} {
		guest.want(http.StatusBadRequest, "GET", "/videos?"+query, nil, nil)
	}
}

func TestListLimits(t *testing.T) {
	app := newTestApp(t)
	_, channel := app.author(t)
	for name, tc := range map[string]struct {
		rule  ratelimit.Rule
		paths []string
		free  string // works after the limit
	}{
		"catalog": {catalogLimit, []string{"/videos", "/feed", "/channels/" + channel.ID.String() + "/videos"}, "/videos?q=x"},
		"search":  {searchLimit, []string{"/videos?q=x"}, "/videos"},
	} {
		t.Run(name, func(t *testing.T) {
			c := app.client(t)
			for i := range tc.rule.Max {
				c.want(http.StatusOK, "GET", tc.paths[int(i)%len(tc.paths)], nil, nil)
			}
			for _, path := range tc.paths {
				if resp := c.want(http.StatusTooManyRequests, "GET", path, nil, nil); resp.Header.Get("Retry-After") == "" {
					t.Error("Retry-After is missing")
				}
			}
			c.want(http.StatusOK, "GET", tc.free, nil, nil)
			app.client(t).want(http.StatusOK, "GET", tc.paths[0], nil, nil)
		})
	}
}
