// Package httpapi wires the HTTP routes and middleware of the API server.
package httpapi

import (
	"cmp"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/VasyliskG/lumen-stream/backend/internal/audit"
	"github.com/VasyliskG/lumen-stream/backend/internal/catalog"
	"github.com/VasyliskG/lumen-stream/backend/internal/channel"
	"github.com/VasyliskG/lumen-stream/backend/internal/comment"
	"github.com/VasyliskG/lumen-stream/backend/internal/complaint"
	"github.com/VasyliskG/lumen-stream/backend/internal/history"
	"github.com/VasyliskG/lumen-stream/backend/internal/identity"
	"github.com/VasyliskG/lumen-stream/backend/internal/logs"
	"github.com/VasyliskG/lumen-stream/backend/internal/moderation"
	"github.com/VasyliskG/lumen-stream/backend/internal/monitor"
	"github.com/VasyliskG/lumen-stream/backend/internal/notification"
	"github.com/VasyliskG/lumen-stream/backend/internal/playlist"
	"github.com/VasyliskG/lumen-stream/backend/internal/post"
	"github.com/VasyliskG/lumen-stream/backend/internal/ratelimit"
	"github.com/VasyliskG/lumen-stream/backend/internal/recommendation"
	"github.com/VasyliskG/lumen-stream/backend/internal/social"
	"github.com/VasyliskG/lumen-stream/backend/internal/stats"
	"github.com/VasyliskG/lumen-stream/backend/internal/subtitle"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

// BuildInfo describes the running binary; it is filled in at build time.
type BuildInfo struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
}

// Deps are the services and settings the HTTP layer needs.
type Deps struct {
	Logger    *slog.Logger
	Info      BuildInfo
	Identity  *identity.Service
	Catalog   *catalog.Service
	Channels  *channel.Service
	Videos    *video.Service
	Subtitles *subtitle.Service
	Social    *social.Service
	Comments  *comment.Service
	History   *history.Service
	Playlists *playlist.Service
	// Posts are the community posts of channels.
	Posts *post.Service
	// Stats counts how the videos of an author are watched.
	Stats *stats.Service
	// Recommender makes the feed and finds similar videos.
	Recommender *recommendation.Service
	// Moderation is the queue of moderators.
	Moderation *moderation.Queue
	// Rules changes the rules and thresholds of moderation.
	Rules *moderation.Settings
	// Clients manages the applications that use the moderation service.
	Clients *moderation.Clients
	// Complaints takes reports and appeals.
	Complaints *complaint.Service
	// Audit is the log of important actions.
	Audit         *audit.Log
	Notifications *notification.Service
	// Hub gives signals to the open streams.
	Hub *notification.Hub
	// StreamPing is the pause between the checks of an open stream. Zero means
	// the default.
	StreamPing time.Duration
	Limiter    *ratelimit.Limiter
	// SecureCookies restricts cookies to HTTPS.
	SecureCookies bool
	// TrustedProxies is the number of reverse proxies in front of the server.
	TrustedProxies int
}

type server struct {
	Deps
}

// NewRouter returns the root handler with all routes and middleware attached.
func NewRouter(deps Deps) http.Handler {
	if deps.StreamPing == 0 {
		deps.StreamPing = defaultStreamPing
	}
	s := &server{Deps: deps}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/v1/version", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, struct {
			Name string `json:"name"`
			BuildInfo
		}{Name: "lumen-stream", BuildInfo: s.Info})
	})

	mux.HandleFunc("POST /api/v1/auth/register", s.register)
	mux.HandleFunc("POST /api/v1/auth/login", s.login)
	mux.HandleFunc("POST /api/v1/auth/token", s.createToken)
	mux.HandleFunc("POST /api/v1/auth/logout", s.signedIn(s.logout))
	mux.HandleFunc("GET /api/v1/auth/settings", s.getAuthSettings)
	mux.HandleFunc("POST /api/v1/auth/email-confirmation", s.confirmEmail)
	mux.HandleFunc("POST /api/v1/auth/password-reset", s.requestPasswordReset)
	mux.HandleFunc("PUT /api/v1/auth/password-reset", s.resetPassword)
	mux.HandleFunc("GET /api/v1/me", s.signedIn(s.getMe))
	mux.HandleFunc("POST /api/v1/me/email-confirmation", s.signedIn(s.sendConfirmation))
	mux.HandleFunc("PUT /api/v1/me/password", s.signedIn(s.changePassword))
	mux.HandleFunc("GET /api/v1/me/sessions", s.signedIn(s.listSessions))
	mux.HandleFunc("DELETE /api/v1/me/sessions", s.signedIn(s.endOtherSessions))
	mux.HandleFunc("DELETE /api/v1/me/sessions/{sessionId}", s.signedIn(s.endSession))
	mux.HandleFunc("GET /api/v1/me/categories", s.signedIn(s.getMyCategories))
	mux.HandleFunc("PUT /api/v1/me/categories", s.signedIn(s.setMyCategories))
	mux.HandleFunc("GET /api/v1/me/hidden-videos", s.signedIn(s.listHiddenVideos))
	mux.HandleFunc("PUT /api/v1/me/hidden-videos/{videoId}", s.signedIn(s.hideVideo))
	mux.HandleFunc("DELETE /api/v1/me/hidden-videos/{videoId}", s.signedIn(s.showVideo))
	mux.HandleFunc("GET /api/v1/me/hidden-channels", s.signedIn(s.listHiddenChannels))
	mux.HandleFunc("PUT /api/v1/me/hidden-channels/{channelId}", s.signedIn(s.hideChannel))
	mux.HandleFunc("DELETE /api/v1/me/hidden-channels/{channelId}", s.signedIn(s.showChannel))
	mux.HandleFunc("POST /api/v1/me/feed-reset", s.signedIn(s.resetFeed))
	mux.HandleFunc("GET /api/v1/categories", s.listCategories)
	mux.HandleFunc("POST /api/v1/channels", s.signedIn(s.createChannel))
	mux.HandleFunc("GET /api/v1/channels/{channelId}", s.maybeSignedIn(s.getChannel))
	mux.HandleFunc("PUT /api/v1/channels/{channelId}", s.withRole(s.updateChannel, identity.RoleAuthor))
	mux.HandleFunc("PUT /api/v1/channels/{channelId}/subscription", s.signedIn(s.subscribe))
	mux.HandleFunc("DELETE /api/v1/channels/{channelId}/subscription", s.signedIn(s.unsubscribe))
	mux.HandleFunc("GET /api/v1/subscriptions", s.signedIn(s.listSubscriptions))
	mux.HandleFunc("GET /api/v1/subscriptions/posts", s.signedIn(s.listSubscriptionPosts))

	mux.HandleFunc("GET /api/v1/feed", s.maybeSignedIn(s.getFeed))
	mux.HandleFunc("GET /api/v1/shorts", s.maybeSignedIn(s.getShorts))
	mux.HandleFunc("GET /api/v1/videos", s.searchVideos)
	mux.HandleFunc("GET /api/v1/channels/{channelId}/videos", s.listChannelVideos)
	mux.HandleFunc("GET /api/v1/channels/{channelId}/posts", s.maybeSignedIn(s.listChannelPosts))
	mux.HandleFunc("GET /api/v1/videos/{videoId}", s.maybeSignedIn(s.getVideo))
	mux.HandleFunc("GET /api/v1/videos/{videoId}/hls/{playlist}", s.maybeSignedIn(s.getPlaylist))
	mux.HandleFunc("GET /api/v1/videos/{videoId}/subtitles.vtt", s.maybeSignedIn(s.getSubtitlesFile))
	mux.HandleFunc("GET /api/v1/videos/{videoId}/similar", s.maybeSignedIn(s.listSimilarVideos))
	mux.HandleFunc("PUT /api/v1/videos/{videoId}/like", s.signedIn(s.likeVideo))
	mux.HandleFunc("DELETE /api/v1/videos/{videoId}/like", s.signedIn(s.unlikeVideo))
	mux.HandleFunc("GET /api/v1/videos/{videoId}/comments", s.maybeSignedIn(s.listComments))
	mux.HandleFunc("POST /api/v1/videos/{videoId}/comments", s.signedIn(s.confirmed(s.addComment)))
	mux.HandleFunc("GET /api/v1/videos/{videoId}/comments/stream", s.signedIn(s.streamComments))
	mux.HandleFunc("GET /api/v1/videos/{videoId}/comments/{commentId}", s.maybeSignedIn(s.getComment))
	mux.HandleFunc("GET /api/v1/videos/{videoId}/comments/{commentId}/replies", s.maybeSignedIn(s.listReplies))
	mux.HandleFunc("GET /api/v1/posts/{postId}", s.maybeSignedIn(s.getPost))
	mux.HandleFunc("PUT /api/v1/posts/{postId}/like", s.signedIn(s.likePost))
	mux.HandleFunc("DELETE /api/v1/posts/{postId}/like", s.signedIn(s.unlikePost))
	mux.HandleFunc("PUT /api/v1/posts/{postId}/vote", s.signedIn(s.votePost))
	mux.HandleFunc("GET /api/v1/posts/{postId}/comments", s.maybeSignedIn(s.listComments))
	mux.HandleFunc("POST /api/v1/posts/{postId}/comments", s.signedIn(s.confirmed(s.addComment)))
	mux.HandleFunc("GET /api/v1/posts/{postId}/comments/stream", s.signedIn(s.streamComments))
	mux.HandleFunc("GET /api/v1/posts/{postId}/comments/{commentId}", s.maybeSignedIn(s.getComment))
	mux.HandleFunc("GET /api/v1/posts/{postId}/comments/{commentId}/replies", s.maybeSignedIn(s.listReplies))
	mux.HandleFunc("PUT /api/v1/comments/{commentId}", s.signedIn(s.confirmed(s.updateComment)))
	mux.HandleFunc("DELETE /api/v1/comments/{commentId}", s.signedIn(s.deleteComment))
	mux.HandleFunc("POST /api/v1/videos/{videoId}/watch-events", s.signedIn(s.addWatchEvent))
	mux.HandleFunc("GET /api/v1/history", s.signedIn(s.listHistory))
	mux.HandleFunc("DELETE /api/v1/history", s.signedIn(s.clearHistory))
	mux.HandleFunc("DELETE /api/v1/history/{videoId}", s.signedIn(s.deleteHistoryItem))
	mux.HandleFunc("GET /api/v1/playlists", s.signedIn(s.listMyPlaylists))
	mux.HandleFunc("POST /api/v1/playlists", s.signedIn(s.createPlaylist))
	mux.HandleFunc("GET /api/v1/playlists/{playlistId}", s.maybeSignedIn(s.getPlaylistDetails))
	mux.HandleFunc("PUT /api/v1/playlists/{playlistId}", s.signedIn(s.updatePlaylist))
	mux.HandleFunc("DELETE /api/v1/playlists/{playlistId}", s.signedIn(s.deletePlaylist))
	mux.HandleFunc("PUT /api/v1/playlists/{playlistId}/videos", s.signedIn(s.setPlaylistVideos))
	mux.HandleFunc("PUT /api/v1/playlists/{playlistId}/videos/{videoId}", s.signedIn(s.addPlaylistVideo))
	mux.HandleFunc("DELETE /api/v1/playlists/{playlistId}/videos/{videoId}", s.signedIn(s.removePlaylistVideo))

	mux.HandleFunc("POST /api/v1/reports/{contentType}/{contentId}", s.signedIn(s.reportContent))
	mux.HandleFunc("GET /api/v1/rejections/{contentType}/{contentId}", s.signedIn(s.getRejection))
	mux.HandleFunc("POST /api/v1/rejections/{contentType}/{contentId}/appeal", s.signedIn(s.appealRejection))

	mux.HandleFunc("GET /api/v1/notifications", s.signedIn(s.listNotifications))
	mux.HandleFunc("GET /api/v1/notifications/unread-count", s.signedIn(s.countUnreadNotifications))
	mux.HandleFunc("POST /api/v1/notifications/read", s.signedIn(s.markNotificationsRead))
	mux.HandleFunc("GET /api/v1/notifications/settings", s.signedIn(s.getNotificationSettings))
	mux.HandleFunc("PUT /api/v1/notifications/settings", s.signedIn(s.setNotificationSettings))
	mux.HandleFunc("GET /api/v1/notifications/stream", s.signedIn(s.streamNotifications))

	mux.HandleFunc("POST /api/v1/studio/videos", s.withRole(s.confirmed(s.createVideo), identity.RoleAuthor))
	mux.HandleFunc("GET /api/v1/studio/videos", s.withRole(s.listMyVideos, identity.RoleAuthor))
	mux.HandleFunc("GET /api/v1/studio/videos/{videoId}", s.withRole(s.getMyVideo, identity.RoleAuthor))
	mux.HandleFunc("PUT /api/v1/studio/videos/{videoId}", s.withRole(s.updateVideo, identity.RoleAuthor))
	mux.HandleFunc("DELETE /api/v1/studio/videos/{videoId}", s.withRole(s.deleteVideo, identity.RoleAuthor))
	mux.HandleFunc("POST /api/v1/studio/videos/{videoId}/upload", s.withRole(s.confirmed(s.startUpload), identity.RoleAuthor))
	mux.HandleFunc("POST /api/v1/studio/videos/{videoId}/upload/complete", s.withRole(s.confirmed(s.completeUpload), identity.RoleAuthor))

	mux.HandleFunc("GET /api/v1/studio/videos/{videoId}/subtitles", s.withRole(s.getMySubtitles, identity.RoleAuthor))
	mux.HandleFunc("PUT /api/v1/studio/videos/{videoId}/subtitles", s.withRole(s.updateSubtitles, identity.RoleAuthor))
	mux.HandleFunc("PUT /api/v1/studio/videos/{videoId}/subtitles/visibility", s.withRole(s.switchSubtitles, identity.RoleAuthor))

	mux.HandleFunc("POST /api/v1/studio/post-images", s.withRole(s.confirmed(s.startPostImage), identity.RoleAuthor))
	mux.HandleFunc("POST /api/v1/studio/posts", s.withRole(s.confirmed(s.createPost), identity.RoleAuthor))
	mux.HandleFunc("PUT /api/v1/studio/posts/{postId}", s.withRole(s.confirmed(s.updatePost), identity.RoleAuthor))
	mux.HandleFunc("DELETE /api/v1/studio/posts/{postId}", s.withRole(s.deletePost, identity.RoleAuthor))
	mux.HandleFunc("PUT /api/v1/studio/posts/{postId}/pin", s.withRole(s.pinPost, identity.RoleAuthor))
	mux.HandleFunc("DELETE /api/v1/studio/posts/{postId}/pin", s.withRole(s.unpinPost, identity.RoleAuthor))

	// Not withRole: for everyone but the author the statistics do not exist.
	mux.HandleFunc("GET /api/v1/studio/stats", s.signedIn(s.getChannelStats))
	mux.HandleFunc("GET /api/v1/studio/videos/{videoId}/stats", s.signedIn(s.getVideoStats))

	mux.HandleFunc("GET /api/v1/moderation/queue", s.withRole(s.listModerationQueue, identity.RoleModerator, identity.RoleAdmin))
	mux.HandleFunc("POST /api/v1/moderation/queue/{itemId}/decision", s.withRole(s.decideModeration, identity.RoleModerator, identity.RoleAdmin))
	mux.HandleFunc("GET /api/v1/moderation/stats", s.withRole(s.getModerationStats, identity.RoleModerator, identity.RoleAdmin))
	mux.HandleFunc("GET /api/v1/moderation/thresholds", s.withRole(s.listThresholds, identity.RoleModerator, identity.RoleAdmin))
	mux.HandleFunc("PUT /api/v1/moderation/thresholds", s.withRole(s.setThresholds, identity.RoleModerator, identity.RoleAdmin))
	mux.HandleFunc("GET /api/v1/moderation/rules", s.withRole(s.listRules, identity.RoleModerator, identity.RoleAdmin))
	mux.HandleFunc("POST /api/v1/moderation/rules", s.withRole(s.createRule, identity.RoleModerator, identity.RoleAdmin))
	mux.HandleFunc("PUT /api/v1/moderation/rules/{ruleId}", s.withRole(s.updateRule, identity.RoleModerator, identity.RoleAdmin))
	mux.HandleFunc("DELETE /api/v1/moderation/rules/{ruleId}", s.withRole(s.deleteRule, identity.RoleModerator, identity.RoleAdmin))

	mux.HandleFunc("GET /api/v1/admin/users", s.withRole(s.listUsers, identity.RoleAdmin))
	mux.HandleFunc("PATCH /api/v1/admin/users/{userId}", s.withRole(s.updateUser, identity.RoleAdmin))
	mux.HandleFunc("POST /api/v1/admin/categories", s.withRole(s.createCategory, identity.RoleAdmin))
	mux.HandleFunc("PATCH /api/v1/admin/categories/{categoryId}", s.withRole(s.renameCategory, identity.RoleAdmin))
	mux.HandleFunc("GET /api/v1/admin/audit-log", s.withRole(s.listAuditLog, identity.RoleAdmin))
	mux.HandleFunc("GET /api/v1/admin/moderation-clients", s.withRole(s.listModerationClients, identity.RoleAdmin))
	mux.HandleFunc("POST /api/v1/admin/moderation-clients", s.withRole(s.createModerationClient, identity.RoleAdmin))
	mux.HandleFunc("PUT /api/v1/admin/moderation-clients/{clientId}", s.withRole(s.updateModerationClient, identity.RoleAdmin))
	mux.HandleFunc("GET /api/v1/admin/moderation-clients/{clientId}/keys", s.withRole(s.listModerationKeys, identity.RoleAdmin))
	mux.HandleFunc("POST /api/v1/admin/moderation-clients/{clientId}/keys", s.withRole(s.createModerationKey, identity.RoleAdmin))
	mux.HandleFunc("DELETE /api/v1/admin/moderation-clients/{clientId}/keys/{keyId}", s.withRole(s.revokeModerationKey, identity.RoleAdmin))

	csrf := http.NewCrossOriginProtection()
	csrf.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusForbidden, "cross-origin request rejected")
	}))
	return logRequests(s.Logger, recoverer(s.Logger, csrf.Handler(mux)))
}

// statusRecorder captures the status code written by the wrapped handler.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

// Unwrap lets http.ResponseController reach the original writer.
func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

// logRequests also gives every request its number and counts the answers. It stands outside
// of recoverer, so a panic is counted too.
func logRequests(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		r = r.WithContext(logs.WithRequest(r.Context(), r.Header.Get(logs.Header)))
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		took := time.Since(start)
		// The mux has written the pattern into the request. Without one nothing was found.
		monitor.Request(cmp.Or(r.Pattern, "other"), rec.status, took, strings.HasSuffix(r.Pattern, "/stream"))
		logger.InfoContext(r.Context(), "request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration", took,
		)
	})
}

func recoverer(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				logger.ErrorContext(r.Context(), "panic while serving request", "path", r.URL.Path, "panic", v)
				writeError(w, http.StatusInternalServerError, "internal server error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
