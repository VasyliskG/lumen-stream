package httpapi

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/identity"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

// routesFromCode reads the patterns from the source of the router, so a new route
// cannot be forgotten in the tables below.
func routesFromCode(t *testing.T) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "router.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	routes := []string{}
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		if f, ok := call.Fun.(*ast.SelectorExpr); !ok || (f.Sel.Name != "HandleFunc" && f.Sel.Name != "Handle") {
			return true
		}
		literal, ok := call.Args[0].(*ast.BasicLit)
		if !ok {
			t.Fatal("the pattern of a route must be a string literal, otherwise the tests of access do not see it")
		}
		pattern, err := strconv.Unquote(literal.Value)
		if err != nil {
			t.Fatal(err)
		}
		routes = append(routes, pattern)
		return true
	})
	if len(routes) == 0 {
		t.Fatal("no routes in router.go")
	}
	return routes
}

// wantRows compares the rows of a table with the routes.
func wantRows[T any](t *testing.T, table map[string]T, routes []string) {
	t.Helper()
	rows := slices.Collect(maps.Keys(table))
	for _, route := range without(routes, rows) {
		t.Errorf("%s has no row in the table", route)
	}
	for _, route := range without(rows, routes) {
		t.Errorf("%s is in the table, but not in the router", route)
	}
}

// Who may use a route. A role gives nothing that is not written here: a
// moderator is not an author, and an administrator needs a channel to upload.
var (
	everyone   = []string{"guest", "blocked", "viewer", "author", "moderator", "admin"}
	users      = []string{"viewer", "author", "moderator", "admin"}
	authors    = []string{"author"}
	moderators = []string{"moderator", "admin"}
	admins     = []string{"admin"}
)

var access = map[string][]string{
	"GET /healthz":               everyone,
	"GET /api/v1/version":        everyone,
	"POST /api/v1/auth/register": everyone,
	"POST /api/v1/auth/login":    everyone,
	"POST /api/v1/auth/token":    everyone,
	"POST /api/v1/auth/logout":   users,
	"GET /api/v1/me":             users,
	"PUT /api/v1/me/categories":  users,

	"GET /api/v1/me/categories":                     users,
	"GET /api/v1/me/hidden-videos":                  users,
	"PUT /api/v1/me/hidden-videos/{videoId}":        users,
	"DELETE /api/v1/me/hidden-videos/{videoId}":     users,
	"GET /api/v1/me/hidden-channels":                users,
	"PUT /api/v1/me/hidden-channels/{channelId}":    users,
	"DELETE /api/v1/me/hidden-channels/{channelId}": users,
	"POST /api/v1/me/feed-reset":                    users,

	"GET /api/v1/auth/settings":              everyone,
	"POST /api/v1/auth/email-confirmation":   everyone,
	"POST /api/v1/auth/password-reset":       everyone,
	"PUT /api/v1/auth/password-reset":        everyone,
	"POST /api/v1/me/email-confirmation":     users,
	"PUT /api/v1/me/password":                users,
	"GET /api/v1/me/sessions":                users,
	"DELETE /api/v1/me/sessions":             users,
	"DELETE /api/v1/me/sessions/{sessionId}": users,

	"GET /api/v1/categories": everyone,

	"POST /api/v1/channels":                            users,
	"GET /api/v1/channels/{channelId}":                 everyone,
	"PUT /api/v1/channels/{channelId}":                 authors,
	"PUT /api/v1/channels/{channelId}/subscription":    users,
	"DELETE /api/v1/channels/{channelId}/subscription": users,
	"GET /api/v1/channels/{channelId}/videos":          everyone,
	"GET /api/v1/subscriptions":                        users,
	"GET /api/v1/channels/{channelId}/posts":           everyone,
	"GET /api/v1/subscriptions/posts":                  users,

	"GET /api/v1/feed":                                          everyone,
	"GET /api/v1/shorts":                                        everyone,
	"GET /api/v1/videos":                                        everyone,
	"GET /api/v1/videos/{videoId}":                              everyone,
	"GET /api/v1/videos/{videoId}/hls/{playlist}":               everyone,
	"GET /api/v1/videos/{videoId}/subtitles.vtt":                everyone,
	"GET /api/v1/videos/{videoId}/similar":                      everyone,
	"PUT /api/v1/videos/{videoId}/like":                         users,
	"DELETE /api/v1/videos/{videoId}/like":                      users,
	"GET /api/v1/videos/{videoId}/comments":                     everyone,
	"POST /api/v1/videos/{videoId}/comments":                    users,
	"GET /api/v1/videos/{videoId}/comments/stream":              users,
	"GET /api/v1/videos/{videoId}/comments/{commentId}":         everyone,
	"GET /api/v1/videos/{videoId}/comments/{commentId}/replies": everyone,
	"GET /api/v1/posts/{postId}":                                everyone,
	"PUT /api/v1/posts/{postId}/like":                           users,
	"DELETE /api/v1/posts/{postId}/like":                        users,
	"PUT /api/v1/posts/{postId}/vote":                           users,
	"GET /api/v1/posts/{postId}/comments":                       everyone,
	"POST /api/v1/posts/{postId}/comments":                      users,
	"GET /api/v1/posts/{postId}/comments/stream":                users,
	"GET /api/v1/posts/{postId}/comments/{commentId}":           everyone,
	"GET /api/v1/posts/{postId}/comments/{commentId}/replies":   everyone,
	"PUT /api/v1/comments/{commentId}":                          users,
	"DELETE /api/v1/comments/{commentId}":                       users,
	"POST /api/v1/videos/{videoId}/watch-events":                users,
	"GET /api/v1/history":                                       users,
	"DELETE /api/v1/history":                                    users,
	"DELETE /api/v1/history/{videoId}":                          users,
	"GET /api/v1/playlists":                                     users,
	"POST /api/v1/playlists":                                    users,
	"GET /api/v1/playlists/{playlistId}":                        everyone,
	"PUT /api/v1/playlists/{playlistId}":                        users,
	"DELETE /api/v1/playlists/{playlistId}":                     users,
	"PUT /api/v1/playlists/{playlistId}/videos":                 users,
	"PUT /api/v1/playlists/{playlistId}/videos/{videoId}":       users,
	"DELETE /api/v1/playlists/{playlistId}/videos/{videoId}":    users,

	"POST /api/v1/reports/{contentType}/{contentId}":           users,
	"GET /api/v1/rejections/{contentType}/{contentId}":         users,
	"POST /api/v1/rejections/{contentType}/{contentId}/appeal": users,

	"GET /api/v1/notifications":              users,
	"GET /api/v1/notifications/unread-count": users,
	"POST /api/v1/notifications/read":        users,
	"GET /api/v1/notifications/stream":       users,
	"GET /api/v1/notifications/settings":     users,
	"PUT /api/v1/notifications/settings":     users,

	"POST /api/v1/studio/videos":                               authors,
	"GET /api/v1/studio/videos":                                authors,
	"GET /api/v1/studio/videos/{videoId}":                      authors,
	"PUT /api/v1/studio/videos/{videoId}":                      authors,
	"DELETE /api/v1/studio/videos/{videoId}":                   authors,
	"POST /api/v1/studio/videos/{videoId}/upload":              authors,
	"POST /api/v1/studio/videos/{videoId}/upload/complete":     authors,
	"GET /api/v1/studio/videos/{videoId}/subtitles":            authors,
	"PUT /api/v1/studio/videos/{videoId}/subtitles":            authors,
	"PUT /api/v1/studio/videos/{videoId}/subtitles/visibility": authors,
	"POST /api/v1/studio/post-images":                          authors,
	"POST /api/v1/studio/posts":                                authors,
	"PUT /api/v1/studio/posts/{postId}":                        authors,
	"DELETE /api/v1/studio/posts/{postId}":                     authors,
	"PUT /api/v1/studio/posts/{postId}/pin":                    authors,
	"DELETE /api/v1/studio/posts/{postId}/pin":                 authors,
	// Without a channel or for a foreign video the answer is 404, not 403.
	"GET /api/v1/studio/stats":                  users,
	"GET /api/v1/studio/videos/{videoId}/stats": users,

	"GET /api/v1/moderation/queue":                    moderators,
	"POST /api/v1/moderation/queue/{itemId}/decision": moderators,
	"GET /api/v1/moderation/stats":                    moderators,
	"GET /api/v1/moderation/thresholds":               moderators,
	"PUT /api/v1/moderation/thresholds":               moderators,
	"GET /api/v1/moderation/rules":                    moderators,
	"POST /api/v1/moderation/rules":                   moderators,
	"PUT /api/v1/moderation/rules/{ruleId}":           moderators,
	"DELETE /api/v1/moderation/rules/{ruleId}":        moderators,

	"GET /api/v1/admin/users":                                         admins,
	"PATCH /api/v1/admin/users/{userId}":                              admins,
	"POST /api/v1/admin/categories":                                   admins,
	"PATCH /api/v1/admin/categories/{categoryId}":                     admins,
	"GET /api/v1/admin/audit-log":                                     admins,
	"GET /api/v1/admin/moderation-clients":                            admins,
	"POST /api/v1/admin/moderation-clients":                           admins,
	"PUT /api/v1/admin/moderation-clients/{clientId}":                 admins,
	"GET /api/v1/admin/moderation-clients/{clientId}/keys":            admins,
	"POST /api/v1/admin/moderation-clients/{clientId}/keys":           admins,
	"DELETE /api/v1/admin/moderation-clients/{clientId}/keys/{keyId}": admins,
}

var pathParam = regexp.MustCompile(`\{(\w+)\}`)

// fill puts the values into the pattern and returns the method and the path for
// a client of the API. Without a value a parameter gets an unknown identifier.
func fill(pattern string, values map[string]string) (method, path string) {
	method, path, _ = strings.Cut(pattern, " ")
	path = pathParam.ReplaceAllStringFunc(path, func(param string) string {
		if value := values[strings.Trim(param, "{}")]; value != "" {
			return value
		}
		return uuid.NewString()
	})
	return method, strings.TrimPrefix(path, "/api/v1")
}

func TestAccessOfEveryRoute(t *testing.T) {
	routes := routesFromCode(t)
	wantRows(t, access, routes)

	app := newTestApp(t)
	clients := map[string]*client{"guest": app.client(t), "viewer": app.viewer(t), "blocked": app.client(t)}
	clients["author"], _ = app.author(t)
	clients["moderator"], _ = app.moderator(t)
	clients["admin"], _ = app.admin(t)
	// The browser and the application of a blocked user still have their keys.
	blocked := clients["blocked"].register(newEmail())
	phones := map[string]*client{"guest": app.client(t)}
	for _, who := range everyone[1:] {
		phones[who] = app.phone(t, clients[who])
	}
	clients["admin"].want(http.StatusOK, "PATCH", "/admin/users/"+blocked.ID.String(), object{"isBlocked": true}, nil)

	values := map[string]string{"contentType": "video", "playlist": "master.m3u8", "categoryId": "30000"}
	for way, clients := range map[string]map[string]*client{"cookie": clients, "key": phones} {
		for _, route := range routes {
			for _, who := range everyone {
				c := *clients[who]
				method, path := fill(route, values)
				if route == "GET /healthz" {
					c.url = app.url
				}
				endsSessions := route == "POST /api/v1/auth/logout" || route == "DELETE /api/v1/me/sessions"
				if endsSessions && slices.Contains(users, who) {
					c = *app.viewer(t) // the others still need their sessions
					if way == "key" {
						c = *app.phone(t, &c)
					}
				}
				// An empty body stops the allowed requests that would change something.
				var answer errorBody
				resp := c.do(method, path, nil, nil)
				if resp.StatusCode == http.StatusForbidden {
					c.do(method, path, nil, &answer)
				}
				noSession := resp.StatusCode == http.StatusUnauthorized
				noRole := answer.Error == "not enough permissions"

				switch isAllowed := slices.Contains(access[route], who); {
				case isAllowed && (noSession || noRole):
					t.Errorf("%s: %s with a %s is refused with %d, want access", route, who, way, resp.StatusCode)
				case !isAllowed && slices.Contains(users, who) && !noRole:
					t.Errorf("%s: %s with a %s gets %d, want 403", route, who, way, resp.StatusCode)
				case !isAllowed && !slices.Contains(users, who) && !noSession:
					t.Errorf("%s: %s with a %s gets %d, want 401", route, who, way, resp.StatusCode)
				}
			}
		}
	}
}

// foreign says what a user gets for the hidden content of somebody else. Routes of
// moderators and administrators are not here: they are for the content of others.
var foreign = map[string]struct {
	body   object
	status int
}{
	"GET /api/v1/channels/{channelId}":                 {nil, 200}, // public, without the draft
	"PUT /api/v1/channels/{channelId}":                 {object{"handle": "stolen", "title": "Чуже", "description": ""}, 404},
	"PUT /api/v1/channels/{channelId}/subscription":    {nil, 204}, // public
	"DELETE /api/v1/channels/{channelId}/subscription": {nil, 204},
	"GET /api/v1/channels/{channelId}/videos":          {nil, 200}, // only published ones
	"GET /api/v1/channels/{channelId}/posts":           {nil, 200}, // only published ones

	"PUT /api/v1/me/hidden-videos/{videoId}": {nil, 404},
	// Own marks only; TestHiddenMarksAreOwn checks that those of others stay.
	"DELETE /api/v1/me/hidden-videos/{videoId}":     {nil, 204},
	"PUT /api/v1/me/hidden-channels/{channelId}":    {nil, 204}, // public
	"DELETE /api/v1/me/hidden-channels/{channelId}": {nil, 204},

	"GET /api/v1/videos/{videoId}":                              {nil, 404},
	"GET /api/v1/videos/{videoId}/hls/{playlist}":               {nil, 404},
	"GET /api/v1/videos/{videoId}/subtitles.vtt":                {nil, 404},
	"GET /api/v1/videos/{videoId}/similar":                      {nil, 404},
	"PUT /api/v1/videos/{videoId}/like":                         {nil, 404},
	"DELETE /api/v1/videos/{videoId}/like":                      {nil, 404},
	"GET /api/v1/videos/{videoId}/comments":                     {nil, 404},
	"POST /api/v1/videos/{videoId}/comments":                    {object{"body": "Чуже"}, 404},
	"GET /api/v1/videos/{videoId}/comments/stream":              {nil, 404},
	"GET /api/v1/videos/{videoId}/comments/{commentId}":         {nil, 404},
	"GET /api/v1/videos/{videoId}/comments/{commentId}/replies": {nil, 404},
	"POST /api/v1/videos/{videoId}/watch-events": {
		object{"viewId": uuid.NewString(), "kind": "start", "positionMs": 0}, 404},
	"DELETE /api/v1/history/{videoId}": {nil, 404},

	"GET /api/v1/posts/{postId}":                              {nil, 404},
	"PUT /api/v1/posts/{postId}/like":                         {nil, 404},
	"DELETE /api/v1/posts/{postId}/like":                      {nil, 404},
	"PUT /api/v1/posts/{postId}/vote":                         {object{"option": 0}, 404},
	"GET /api/v1/posts/{postId}/comments":                     {nil, 404},
	"POST /api/v1/posts/{postId}/comments":                    {object{"body": "Чуже"}, 404},
	"GET /api/v1/posts/{postId}/comments/stream":              {nil, 404},
	"GET /api/v1/posts/{postId}/comments/{commentId}":         {nil, 404},
	"GET /api/v1/posts/{postId}/comments/{commentId}/replies": {nil, 404},
	"PUT /api/v1/studio/posts/{postId}": {
		object{"body": "Чуже", "imageIds": []string{}, "videoId": nil, "options": []string{}}, 404},
	"DELETE /api/v1/studio/posts/{postId}":     {nil, 404},
	"PUT /api/v1/studio/posts/{postId}/pin":    {nil, 404},
	"DELETE /api/v1/studio/posts/{postId}/pin": {nil, 404},

	"PUT /api/v1/comments/{commentId}":    {object{"body": "Чуже"}, 404},
	"DELETE /api/v1/comments/{commentId}": {nil, 404},

	"GET /api/v1/playlists/{playlistId}":                     {nil, 404},
	"PUT /api/v1/playlists/{playlistId}":                     {object{"title": "Чуже", "isPublic": true}, 404},
	"DELETE /api/v1/playlists/{playlistId}":                  {nil, 404},
	"PUT /api/v1/playlists/{playlistId}/videos":              {object{"videoIds": []string{}}, 404},
	"PUT /api/v1/playlists/{playlistId}/videos/{videoId}":    {nil, 404},
	"DELETE /api/v1/playlists/{playlistId}/videos/{videoId}": {nil, 404},

	"POST /api/v1/reports/{contentType}/{contentId}":           {object{"reason": "spam", "details": ""}, 404},
	"GET /api/v1/rejections/{contentType}/{contentId}":         {nil, 404},
	"POST /api/v1/rejections/{contentType}/{contentId}/appeal": {object{"text": "Поверніть, будь ласка"}, 404},

	// The identifier of a session is not known to others, TestSessions uses a real one.
	"DELETE /api/v1/me/sessions/{sessionId}": {nil, 404},

	"GET /api/v1/studio/videos/{videoId}": {nil, 404},
	"PUT /api/v1/studio/videos/{videoId}": {
		object{"title": "Чуже", "description": "", "categoryId": 1, "tags": []string{}}, 404},
	"DELETE /api/v1/studio/videos/{videoId}":                   {nil, 404},
	"POST /api/v1/studio/videos/{videoId}/upload":              {object{"contentType": "video/mp4", "sizeBytes": 10}, 404},
	"POST /api/v1/studio/videos/{videoId}/upload/complete":     {nil, 404},
	"GET /api/v1/studio/videos/{videoId}/stats":                {nil, 404},
	"GET /api/v1/studio/videos/{videoId}/subtitles":            {nil, 404},
	"PUT /api/v1/studio/videos/{videoId}/subtitles":            {object{"version": 1, "lines": []object{{"startMs": 0, "text": "Чуже"}}}, 404},
	"PUT /api/v1/studio/videos/{videoId}/subtitles/visibility": {object{"isEnabled": false}, 404},
}

func TestForeignContent(t *testing.T) {
	routes := slices.DeleteFunc(routesFromCode(t), func(route string) bool {
		return !strings.Contains(route, "{") || strings.Contains(route, "/admin/") || strings.Contains(route, "/moderation/")
	})
	wantRows(t, foreign, routes)

	app := newTestApp(t)
	owner, channel := app.author(t)
	videoID := app.processedVideo(t, owner)
	app.setStatus(t, uuid.MustParse(videoID), video.StatusPublished)
	commentID := app.newComment(t, owner, uuid.MustParse(videoID), "reject")
	app.setStatus(t, uuid.MustParse(videoID), video.StatusRejected)
	playlistID := owner.newPlaylist(false).ID
	owner.addToPlaylist(http.StatusNoContent, playlistID, uuid.MustParse(videoID))
	app.exec(t, "UPDATE playlists SET status = 'rejected' WHERE id = $1", playlistID)
	postID := owner.newPost(postInput{Body: "Схований допис", Options: []string{"Так", "Ні"}})
	app.runPosts(t, "reject")
	app.exec(t, "UPDATE channels SET status = 'rejected' WHERE id = $1", channel.ID)

	content := map[string]string{
		"video": videoID, "comment": commentID.String(), "playlist": playlistID.String(), "channel": channel.ID.String(),
		"post": postID.String(),
	}
	ownPages := []string{"/channels/" + channel.ID.String(), "/studio/videos/" + videoID, "/playlists", playlistPath(playlistID), "/posts/" + postID.String()}
	for kind, id := range content {
		ownPages = append(ownPages, "/rejections/"+kind+"/"+id)
	}
	snapshot := func() string {
		var all strings.Builder
		for _, page := range ownPages {
			// Signatures of links change with the time.
			all.WriteString(regexp.MustCompile(`X-Amz-[^"]*`).ReplaceAllString(owner.raw(page), "") + "\n")
		}
		return all.String()
	}
	before := snapshot()

	stranger, _ := app.author(t)
	for _, route := range routes {
		row := foreign[route]
		for kind, id := range content {
			if !strings.Contains(route, "{contentType}") && kind != "video" {
				continue
			}
			if strings.Contains(route, "/reports/") && kind != "video" && kind != "comment" && kind != "post" {
				continue // cannot be reported
			}
			method, path := fill(route, map[string]string{
				"videoId": videoID, "commentId": commentID.String(), "playlistId": playlistID.String(),
				"postId": postID.String(), "channelId": channel.ID.String(), "contentType": kind, "contentId": id, "playlist": "master.m3u8",
			})
			if strings.HasSuffix(route, "/stats") {
				path += "?timezone=UTC" // required, without it the answer is 400
			}
			var body any
			if row.body != nil {
				body = row.body
			}
			if got := stranger.do(method, path, body, nil).StatusCode; got != row.status {
				t.Errorf("%s with the %s of another user: status = %d, want %d", route, kind, got, row.status)
			}
		}
	}

	var seen channelBody
	stranger.want(http.StatusOK, "GET", "/channels/"+channel.ID.String(), nil, &seen)
	if seen.Title == channel.Title || seen.Check != nil {
		t.Errorf("a stranger sees the rejected name of a channel: %+v", seen)
	}
	if got := stranger.raw("/channels/" + channel.ID.String() + "/videos"); strings.Contains(got, videoID) {
		t.Errorf("a stranger sees a rejected video in the list: %s", got)
	}
	if got := stranger.raw("/channels/" + channel.ID.String() + "/posts"); strings.Contains(got, postID.String()) {
		t.Errorf("a stranger sees a rejected post in the list: %s", got)
	}
	if after := snapshot(); after != before {
		t.Errorf("a stranger has changed the content:\n%s\nwas:\n%s", after, before)
	}

	// Moderators see hidden videos, but the studio of the author is closed to them too.
	moderator, user := app.moderator(t)
	if _, err := app.identity.GrantRole(t.Context(), user.Email, identity.RoleAuthor); err != nil {
		t.Fatal(err)
	}
	moderator.want(http.StatusOK, "GET", "/videos/"+videoID, nil, nil)
	moderator.want(http.StatusNotFound, "GET", "/studio/videos/"+videoID, nil, nil)
	moderator.want(http.StatusNotFound, "GET", playlistPath(playlistID), nil, nil)
}
