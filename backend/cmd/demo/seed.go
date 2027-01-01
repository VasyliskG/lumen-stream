package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/comment"
	"github.com/VasyliskG/lumen-stream/backend/internal/identity"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

const (
	pollInterval = 3 * time.Second
	// stallTimeout is how long nothing may change before the wait ends. One
	// video takes less than a minute, but a failed check comes again later.
	stallTimeout = 10 * time.Minute
	// The queue answers 502 also when the platform has used up its requests to
	// the moderation service, and that limit is per minute.
	queueAttempts = 5
	queueWait     = 20 * time.Second
)

// roleGranter does what no API can: it appoints the first administrator and confirms
// an email that nobody reads.
type roleGranter interface {
	ConfirmWithoutLetter(ctx context.Context, email string) error
	GrantRole(ctx context.Context, email string, role identity.Role) (identity.User, error)
}

type account struct {
	*client
	id        string
	channelID string
}

// Answers of the API; only the fields that are needed here.
type (
	userAnswer struct {
		ID        string          `json:"id"`
		Roles     []identity.Role `json:"roles"`
		ChannelID *string         `json:"channelId"`

		MustConfirmEmail bool `json:"mustConfirmEmail"`
	}
	videoAnswer struct {
		ID     string       `json:"id"`
		Title  string       `json:"title"`
		Status video.Status `json:"status"`
		Reason *string      `json:"reason"`
	}
	commentAnswer struct {
		ID     string `json:"id"`
		Author struct {
			ID string `json:"id"`
		} `json:"author"`
		Body   string         `json:"body"`
		Status comment.Status `json:"status"`
	}
	queueAnswer struct {
		ID        string `json:"id"`
		ContentID string `json:"contentId"`
	}
	playlistAnswer struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	}
)

type seeder struct {
	apiURL   string
	password string
	catalog  catalog
	// uploadURL takes the files in place of the address that they are signed for.
	uploadURL string
	films     *library
	roles     roleGranter
	rules     *client // the moderation service
	logger    *slog.Logger

	users    map[string]*account
	videoIDs map[string]string
	public   map[string]bool // keys of the videos that everybody can watch
}

// hasModerator is false on a site with real users: its own moderator decides there.
func (s *seeder) hasModerator() bool {
	return s.users[demoModerator] != nil
}

func (s *seeder) run(ctx context.Context) error {
	steps := []struct {
		name string
		do   func(context.Context) error
	}{
		{"moderation rules", s.addRules},
		{"accounts", s.addUsers},
		{"moderator queue", s.checkQueue},
		{"channels", s.addChannels},
		{"videos", s.addVideos},
		{"publication", s.publishVideos},
		{"subscriptions and likes", s.addReactions},
		{"playlists", s.addPlaylists},
		{"views", s.addViews},
		{"comments", s.addComments},
	}
	start := time.Now()
	for _, step := range steps {
		s.logger.Info("step: " + step.name)
		if err := step.do(ctx); err != nil {
			return fmt.Errorf("%s: %w", step.name, err)
		}
	}
	if waiting := len(s.catalog.Videos) - countPublic(s.public); waiting > 0 && !s.hasModerator() {
		s.logger.Warn("some videos are not public: decide about them in the moderator queue and repeat the command", "videos", waiting)
	}
	s.logger.Info("the demo data is ready", "took", time.Since(start).Round(time.Second))
	return nil
}

func countPublic(public map[string]bool) int {
	count := 0
	for _, ok := range public {
		if ok {
			count++
		}
	}
	return count
}

func (s *seeder) addRules(ctx context.Context) error {
	for _, r := range s.catalog.Rules {
		err := s.rules.call(ctx, http.MethodPost, "/v1/rules", map[string]any{
			"kind": "stop_word", "value": r.Word, "action": r.Action, "isEnabled": true,
		}, nil)
		switch {
		case err == nil:
		case hasStatus(err, http.StatusConflict): // added by an earlier run
		case hasStatus(err, http.StatusForbidden):
			return errors.New("the key in MODERATION_API_KEY needs the scope configure to add rules")
		case hasStatus(err, http.StatusUnauthorized):
			return errors.New("the moderation service does not know the key in MODERATION_API_KEY")
		default:
			return fmt.Errorf("ask the moderation service: %w", err)
		}
	}
	return nil
}

func (s *seeder) addUsers(ctx context.Context) error {
	for _, u := range s.catalog.Users {
		c, err := newClient(s.apiURL, "", s.logger)
		if err != nil {
			return fmt.Errorf("DEMO_API_URL: %w", err)
		}
		me, err := s.signIn(ctx, c, u)
		if err != nil {
			return err
		}
		if me.MustConfirmEmail {
			if err := s.roles.ConfirmWithoutLetter(ctx, u.email()); err != nil {
				return fmt.Errorf("confirm %s (is DATABASE_URL the database of this API?): %w", u.email(), err)
			}
		}
		if u.Role != "" && !slices.Contains(me.Roles, u.Role) {
			if _, err := s.roles.GrantRole(ctx, u.email(), u.Role); err != nil {
				return fmt.Errorf("give the role %s to %s (is DATABASE_URL the database of this API?): %w", u.Role, u.email(), err)
			}
		}
		a := &account{client: c, id: me.ID}
		if me.ChannelID != nil {
			a.channelID = *me.ChannelID
		}
		s.users[u.Key] = a
	}
	return nil
}

func (s *seeder) signIn(ctx context.Context, c *client, u demoUser) (userAnswer, error) {
	var me userAnswer
	err := c.call(ctx, http.MethodPost, "/api/v1/auth/login",
		map[string]string{"email": u.email(), "password": s.password}, &me)
	if !hasStatus(err, http.StatusUnauthorized) {
		return me, err
	}
	err = c.call(ctx, http.MethodPost, "/api/v1/auth/register",
		map[string]string{"email": u.email(), "password": s.password, "displayName": u.Name}, &me)
	if hasStatus(err, http.StatusConflict) {
		return me, fmt.Errorf("%s exists with another password: set DEMO_PASSWORD of the first run", u.email())
	}
	return me, err
}

// checkQueue finds a platform without moderation before the long downloads.
func (s *seeder) checkQueue(ctx context.Context) error {
	if !s.hasModerator() {
		return nil
	}
	err := s.users[demoModerator].call(ctx, http.MethodGet, "/api/v1/moderation/queue?limit=1", nil, nil)
	if hasStatus(err, http.StatusBadGateway) {
		return errors.New("the API cannot reach the moderation service: set MODERATION_URL and MODERATION_API_KEY " +
			"for the API and the worker and restart them; if they are set, try again in a minute")
	}
	return err
}

func (s *seeder) addChannels(ctx context.Context) error {
	for _, u := range s.catalog.Users {
		a := s.users[u.Key]
		if u.Channel == nil || a.channelID != "" {
			continue
		}
		var created struct {
			ID string `json:"id"`
		}
		err := a.call(ctx, http.MethodPost, "/api/v1/channels", map[string]string{
			"handle": u.Channel.Handle, "title": u.Channel.Title, "description": u.Channel.Description,
		}, &created)
		if err != nil {
			return err
		}
		a.channelID = created.ID
	}
	return nil
}

func (s *seeder) addVideos(ctx context.Context) error {
	var categories []struct {
		ID   int16  `json:"id"`
		Slug string `json:"slug"`
	}
	if err := s.users[s.catalog.Users[0].Key].call(ctx, http.MethodGet, "/api/v1/categories", nil, &categories); err != nil {
		return err
	}
	categoryIDs := map[string]int16{}
	for _, c := range categories {
		categoryIDs[c.Slug] = c.ID
	}

	own := map[string][]videoAnswer{}
	for _, v := range s.catalog.Videos {
		if _, known := own[v.Author]; !known {
			list, err := listAll[videoAnswer](ctx, s.users[v.Author].client, "/api/v1/studio/videos")
			if err != nil {
				return err
			}
			own[v.Author] = list
		}
		if err := s.addVideo(ctx, v, own[v.Author], categoryIDs[v.Category]); err != nil {
			return fmt.Errorf("%q: %w", v.Title, err)
		}
	}
	return nil
}

// addVideo creates a video or continues an upload that was interrupted.
func (s *seeder) addVideo(ctx context.Context, v demoVideo, own []videoAnswer, categoryID int16) error {
	author := s.users[v.Author]
	var current videoAnswer
	if i := slices.IndexFunc(own, func(o videoAnswer) bool { return o.Title == v.Title }); i >= 0 {
		current = own[i]
	}
	if current.ID != "" && current.Status != video.StatusAwaitingUpload && current.Status != video.StatusFailed {
		s.videoIDs[v.Key] = current.ID
		return nil
	}

	src := sources[v.Clip.Source]
	input, err := s.films.fetch(ctx, src)
	if err != nil {
		return err
	}
	output := filepath.Join(s.films.dir, "clip.mp4")
	defer func() { _ = os.Remove(output) }()
	if err := cut(ctx, input, output, v.Clip); err != nil {
		return err
	}
	info, err := os.Stat(output)
	if err != nil {
		return err
	}

	// The video appears on the platform only when its file is ready.
	if current.ID == "" {
		err := author.call(ctx, http.MethodPost, "/api/v1/studio/videos", map[string]any{
			"title": v.Title, "description": v.Description + "\n\n" + src.credit(v.Clip),
			"categoryId": categoryID, "tags": v.Tags,
		}, &current)
		if err != nil {
			return err
		}
	}
	const contentType = "video/mp4"
	address := "/api/v1/studio/videos/" + current.ID + "/upload"
	var target struct {
		URL string `json:"url"`
	}
	err = author.call(ctx, http.MethodPost, address,
		map[string]any{"contentType": contentType, "sizeBytes": info.Size()}, &target)
	if err != nil {
		return err
	}
	if err := putFile(ctx, target.URL, s.uploadURL, output, contentType); err != nil {
		return err
	}
	if err := author.call(ctx, http.MethodPost, address+"/complete", nil, nil); err != nil {
		return err
	}
	s.videoIDs[v.Key] = current.ID
	s.logger.Info("video uploaded", "title", v.Title)
	return nil
}

// publishVideos waits for the worker and approves the videos as the moderator. Without
// one a video that needs a decision stays in the queue, and the next steps skip it.
func (s *seeder) publishVideos(ctx context.Context) error {
	return s.settle(ctx, func(ctx context.Context) ([]content, error) {
		found := make([]content, 0, len(s.catalog.Videos))
		for _, v := range s.catalog.Videos {
			var current videoAnswer
			if err := s.users[v.Author].call(ctx, http.MethodGet, "/api/v1/studio/videos/"+s.videoIDs[v.Key], nil, &current); err != nil {
				return nil, err
			}
			c := content{id: current.ID, name: v.Title, status: string(current.Status), held: v.Held}
			if current.Reason != nil {
				c.reason = *current.Reason
			}
			found = append(found, c)
			s.public[v.Key] = current.Status == video.StatusPublished
		}
		return found, nil
	})
}

// content is a video or a comment on the way through moderation.
type content struct {
	id, name, status, reason string
	held                     bool // left in the queue on purpose
}

// Videos and comments share the names of these statuses.
const (
	statusReview    = string(video.StatusReview)
	statusPublished = string(video.StatusPublished)
	statusRejected  = string(video.StatusRejected)
	statusFailed    = string(video.StatusFailed)
)

// settle waits until all content has a final status. The moderator approves
// everything that is not held; without one the queue is final too.
func (s *seeder) settle(ctx context.Context, load func(context.Context) ([]content, error)) error {
	var before []content
	changedAt := time.Now()
	for {
		now, err := load(ctx)
		if err != nil {
			return err
		}
		changed := !slices.Equal(before, now)
		if changed {
			before, changedAt = now, time.Now()
		}
		var waiting int
		approve := map[string]bool{}
		for _, c := range now {
			switch c.status {
			case statusPublished, statusRejected:
			case statusFailed:
				return fmt.Errorf("the platform could not process %q: %s", c.name, c.reason)
			case statusReview:
				if !c.held && s.hasModerator() {
					approve[c.id] = true
				}
			default:
				waiting++
			}
		}
		if waiting == 0 && len(approve) == 0 {
			s.logger.Info("moderation is complete", "counts", countStatuses(now))
			return nil
		}
		if time.Since(changedAt) > stallTimeout {
			return fmt.Errorf("nothing has changed for %s, %d items still wait: is the worker running, "+
				"and does it have MODERATION_URL and MODERATION_API_KEY?", stallTimeout, waiting+len(approve))
		}
		// One visit to the queue at the end saves requests to the service.
		if waiting == 0 {
			if err := s.approve(ctx, approve); err != nil {
				return err
			}
		} else if changed {
			s.logger.Info("waiting for the worker", "left", waiting)
		}
		if err := sleep(ctx, pollInterval); err != nil {
			return err
		}
	}
}

func countStatuses(items []content) map[string]int {
	counts := map[string]int{}
	for _, c := range items {
		counts[c.status]++
	}
	return counts
}

func (s *seeder) approve(ctx context.Context, ids map[string]bool) error {
	moderator := s.users[demoModerator].client
	var queue []queueAnswer
	err := s.patiently(ctx, func() (err error) {
		queue, err = listAll[queueAnswer](ctx, moderator, "/api/v1/moderation/queue")
		return err
	})
	if err != nil {
		return err
	}
	for _, item := range queue {
		if !ids[item.ContentID] {
			continue
		}
		err := s.patiently(ctx, func() error {
			return moderator.call(ctx, http.MethodPost, "/api/v1/moderation/queue/"+item.ID+"/decision",
				map[string]string{"outcome": "allow", "reason": ""}, nil)
		})
		// Another moderator may have been faster; the next look shows the result.
		if err != nil && !hasStatus(err, http.StatusConflict) {
			return err
		}
	}
	return nil
}

func (s *seeder) patiently(ctx context.Context, do func() error) error {
	for attempt := 1; ; attempt++ {
		err := do()
		if !hasStatus(err, http.StatusBadGateway) || attempt == queueAttempts {
			return err
		}
		s.logger.Info("the moderation service is busy, waiting", "wait", queueWait)
		if err := sleep(ctx, queueWait); err != nil {
			return err
		}
	}
}

func (s *seeder) addReactions(ctx context.Context) error {
	for _, u := range s.catalog.Users {
		a := s.users[u.Key]
		for _, author := range u.Follows {
			if err := a.call(ctx, http.MethodPut, "/api/v1/channels/"+s.users[author].channelID+"/subscription", nil, nil); err != nil {
				return err
			}
		}
		for _, v := range s.catalog.Videos {
			if !s.public[v.Key] || !slices.Contains(v.LikedBy, u.Key) {
				continue
			}
			if err := a.call(ctx, http.MethodPut, "/api/v1/videos/"+s.videoIDs[v.Key]+"/like", nil, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *seeder) addPlaylists(ctx context.Context) error {
	for _, p := range s.catalog.Playlists {
		owner := s.users[p.Owner]
		var own []playlistAnswer
		if err := owner.call(ctx, http.MethodGet, "/api/v1/playlists", nil, &own); err != nil {
			return err
		}
		var current playlistAnswer
		if i := slices.IndexFunc(own, func(o playlistAnswer) bool { return o.Title == p.Title }); i >= 0 {
			current = own[i]
		} else if err := owner.call(ctx, http.MethodPost, "/api/v1/playlists",
			map[string]any{"title": p.Title, "isPublic": p.IsPublic}, &current); err != nil {
			return err
		}
		for _, key := range p.Videos {
			if !s.public[key] {
				continue
			}
			if err := owner.call(ctx, http.MethodPut, "/api/v1/playlists/"+current.ID+"/videos/"+s.videoIDs[key], nil, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

// addViews reports finished views and one unfinished view per viewer. The id of
// a view depends only on the user and the video, so the platform ignores the
// events of the next run.
func (s *seeder) addViews(ctx context.Context) error {
	for _, v := range s.catalog.Videos {
		if !s.public[v.Key] {
			continue
		}
		id := s.videoIDs[v.Key]
		for _, u := range s.catalog.Users {
			watched := slices.Contains(v.LikedBy, u.Key) || slices.Contains(v.SeenBy, u.Key)
			if !watched && u.StoppedAt != v.Key {
				continue
			}
			end := map[string]any{"kind": "finish", "positionMs": v.Clip.Length.Milliseconds()}
			if u.StoppedAt == v.Key {
				end = map[string]any{"kind": "progress", "positionMs": v.Clip.Length.Milliseconds() / 3}
			}
			a := s.users[u.Key]
			viewID := uuid.NewSHA1(uuid.NameSpaceURL, []byte("demo-view:"+a.id+":"+id))
			for _, event := range []map[string]any{{"kind": "start", "positionMs": 0}, end} {
				event["viewId"] = viewID
				if err := a.call(ctx, http.MethodPost, "/api/v1/videos/"+id+"/watch-events", event, nil); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (s *seeder) addComments(ctx context.Context) error {
	comments := slices.DeleteFunc(slices.Clone(s.catalog.Comments), func(c demoComment) bool { return !s.public[c.Video] })
	ids := make([]string, len(comments))
	for i, c := range comments {
		found, err := s.findComment(ctx, c)
		if err != nil {
			return err
		}
		if found.ID == "" {
			if err := s.users[c.Author].call(ctx, http.MethodPost, s.commentsPath(c), map[string]string{"body": c.Body}, &found); err != nil {
				return err
			}
		}
		ids[i] = found.ID
	}
	return s.settle(ctx, func(ctx context.Context) ([]content, error) {
		items := make([]content, 0, len(comments))
		for i, c := range comments {
			found, err := s.findComment(ctx, c)
			if err != nil {
				return nil, err
			}
			if found.ID == "" {
				return nil, fmt.Errorf("the comment %s was deleted during the run", ids[i])
			}
			items = append(items, content{id: found.ID, name: c.Body, status: string(found.Status), held: c.Held})
		}
		return items, nil
	})
}

func (s *seeder) commentsPath(c demoComment) string {
	return "/api/v1/videos/" + s.videoIDs[c.Video] + "/comments"
}

// findComment looks for the comment as its author, who also sees hidden ones.
func (s *seeder) findComment(ctx context.Context, c demoComment) (commentAnswer, error) {
	author := s.users[c.Author]
	list, err := listAll[commentAnswer](ctx, author.client, s.commentsPath(c))
	if err != nil {
		return commentAnswer{}, err
	}
	for _, found := range list {
		if found.Author.ID == author.id && strings.TrimSpace(found.Body) == c.Body {
			return found, nil
		}
	}
	return commentAnswer{}, nil
}
