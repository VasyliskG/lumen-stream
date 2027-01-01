package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/post"
	"github.com/VasyliskG/lumen-stream/backend/internal/ratelimit"
	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
)

// A user has one channel, so the limits per user are limits per channel. A deleted post
// counts too: the subscribers have been notified about it.
var (
	postLimit      = ratelimit.Rule{Name: "post", Max: 10, Window: 24 * time.Hour, Strict: true}
	postEditLimit  = ratelimit.Rule{Name: "post-edit", Max: 30, Window: time.Hour}
	postImageLimit = ratelimit.Rule{Name: "post-image", Max: 60, Window: time.Hour}
)

type postBody struct {
	ID           uuid.UUID       `json:"id"`
	Channel      channelRefBody  `json:"channel"`
	Body         string          `json:"body"`
	Images       []postImageBody `json:"images"`
	Video        *postVideoBody  `json:"video"`
	Poll         *pollBody       `json:"poll"`
	LikeCount    int64           `json:"likeCount"`
	IsLiked      bool            `json:"isLiked"`
	CommentCount int64           `json:"commentCount"`
	IsPinned     bool            `json:"isPinned"`
	IsEdited     bool            `json:"isEdited"`
	PublishedAt  *time.Time      `json:"publishedAt"`
	CreatedAt    time.Time       `json:"createdAt"`
	Check        *postCheckBody  `json:"check"`
}

type postImageBody struct {
	ID     uuid.UUID `json:"id"`
	URL    *string   `json:"url"`
	Width  *int32    `json:"width"`
	Height *int32    `json:"height"`
}

type postVideoBody struct {
	ID           uuid.UUID `json:"id"`
	Title        string    `json:"title"`
	ThumbnailURL *string   `json:"thumbnailUrl"`
	DurationMs   *int32    `json:"durationMs"`
}

type pollBody struct {
	Options   []pollOptionBody `json:"options"`
	VoteCount int64            `json:"voteCount"`
	OwnOption *int16           `json:"ownOption"`
}

type pollOptionBody struct {
	Text  string `json:"text"`
	Votes *int64 `json:"votes"`
}

// postCheckBody is only for the owner.
type postCheckBody struct {
	Status    post.Status `json:"status"`
	Reason    *string     `json:"reason"`
	IsVisible bool        `json:"isVisible"`
}

func newPostBody(p post.Post) postBody {
	body := postBody{
		ID: p.ID, Channel: channelRefBody(p.Channel), Body: p.Body, Images: make([]postImageBody, 0, len(p.Images)),
		LikeCount: p.LikeCount, IsLiked: p.IsLiked, CommentCount: p.CommentCount, IsPinned: p.IsPinned,
		IsEdited: p.IsEdited, PublishedAt: p.PublishedAt, CreatedAt: p.CreatedAt,
	}
	for _, image := range p.Images {
		body.Images = append(body.Images, postImageBody(image))
	}
	if p.Video != nil {
		linked := postVideoBody(*p.Video)
		body.Video = &linked
	}
	if p.Poll != nil {
		poll := newPollBody(*p.Poll)
		body.Poll = &poll
	}
	if p.Check != nil {
		check := postCheckBody(*p.Check)
		body.Check = &check
	}
	return body
}

func newPollBody(p post.Poll) pollBody {
	body := pollBody{Options: make([]pollOptionBody, 0, len(p.Options)), VoteCount: p.VoteCount, OwnOption: p.OwnOption}
	for _, option := range p.Options {
		body.Options = append(body.Options, pollOptionBody(option))
	}
	return body
}

type postInput struct {
	Body     string      `json:"body"`
	ImageIDs []uuid.UUID `json:"imageIds"`
	VideoID  *uuid.UUID  `json:"videoId"`
	Options  []string    `json:"options"`
}

func (s *server) listChannelPosts(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "channelId")
	if !ok {
		return
	}
	before, limit, ok := readPage(w, r)
	if !ok {
		return
	}
	posts, next, err := s.Posts.OfChannel(r.Context(), currentViewer(r), id, before, limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newPageBody(posts, next, newPostBody))
}

func (s *server) listSubscriptionPosts(w http.ResponseWriter, r *http.Request) {
	before, limit, ok := readPage(w, r)
	if !ok {
		return
	}
	posts, next, err := s.Posts.OfSubscriptions(r.Context(), currentUser(r.Context()).ID, before, limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newPageBody(posts, next, newPostBody))
}

func (s *server) getPost(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "postId")
	if !ok {
		return
	}
	found, err := s.Posts.Get(r.Context(), currentViewer(r), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newPostBody(found))
}

// votePost shares the limit with likes: it is a click of the same kind.
func (s *server) votePost(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "postId")
	if !ok {
		return
	}
	var in struct {
		Option *int16 `json:"option"`
	}
	user := currentUser(r.Context()).ID
	if !readJSON(w, r, &in) || !s.allow(w, r, likeLimit, user.String()) {
		return
	}
	if in.Option == nil {
		s.fail(w, r, validation.Field("option", "is required"))
		return
	}
	poll, err := s.Posts.Vote(r.Context(), user, id, *in.Option)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newPollBody(poll))
}

func (s *server) startPostImage(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ContentType string `json:"contentType"`
		SizeBytes   int64  `json:"sizeBytes"`
	}
	user := currentUser(r.Context()).ID
	if !readJSON(w, r, &in) || !s.allow(w, r, postImageLimit, user.String()) {
		return
	}
	target, err := s.Posts.StartImage(r.Context(), user, in.ContentType, in.SizeBytes)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		ID        uuid.UUID `json:"id"`
		URL       string    `json:"url"`
		ExpiresAt time.Time `json:"expiresAt"`
	}(target))
}

func (s *server) createPost(w http.ResponseWriter, r *http.Request) {
	s.savePost(w, r, postLimit, s.Posts.Create)
}

func (s *server) updatePost(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "postId")
	if !ok {
		return
	}
	s.savePost(w, r, postEditLimit, func(ctx context.Context, ownerID uuid.UUID, in post.Input) (post.Post, error) {
		return s.Posts.Update(ctx, ownerID, id, in)
	})
}

func (s *server) savePost(
	w http.ResponseWriter, r *http.Request, limit ratelimit.Rule,
	save func(context.Context, uuid.UUID, post.Input) (post.Post, error),
) {
	var body postInput
	if !readJSON(w, r, &body) {
		return
	}
	// A mistake in the form must not take one of the few posts of the day.
	in := post.Input(body)
	if err := in.Clean(); err != nil {
		s.fail(w, r, err)
		return
	}
	user := currentUser(r.Context()).ID
	if !s.allow(w, r, limit, user.String()) {
		return
	}
	saved, err := save(r.Context(), user, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, newPostBody(saved))
}

func (s *server) deletePost(w http.ResponseWriter, r *http.Request) {
	s.changePost(w, r, s.Posts.Delete)
}

func (s *server) pinPost(w http.ResponseWriter, r *http.Request) {
	s.changePost(w, r, s.Posts.Pin)
}

func (s *server) unpinPost(w http.ResponseWriter, r *http.Request) {
	s.changePost(w, r, s.Posts.Unpin)
}

func (s *server) changePost(w http.ResponseWriter, r *http.Request, change func(ctx context.Context, ownerID, id uuid.UUID) error) {
	id, ok := pathID(w, r, "postId")
	if !ok {
		return
	}
	if err := change(r.Context(), currentUser(r.Context()).ID, id); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
