package httpapi

import (
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/identity"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

func TestLikes(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	viewer := app.client(t)
	viewer.register(newEmail())
	second := app.client(t)
	second.register(newEmail())
	moderator := app.client(t)
	modUser := moderator.register(newEmail())
	if _, err := app.identity.GrantRole(t.Context(), modUser.Email, identity.RoleModerator); err != nil {
		t.Fatal(err)
	}
	guest := app.client(t)

	videoID := app.newVideo(t, owner).ID
	likePath := "/videos/" + videoID.String() + "/like"

	guest.want(http.StatusUnauthorized, "PUT", likePath, nil, nil)
	guest.want(http.StatusUnauthorized, "DELETE", likePath, nil, nil)
	viewer.want(http.StatusNotFound, "PUT", "/videos/"+uuid.NewString()+"/like", nil, nil)
	viewer.want(http.StatusNotFound, "PUT", "/videos/not-a-uuid/like", nil, nil)

	// Nobody can act on a video whose files are not ready yet.
	app.setStatus(t, videoID, video.StatusProcessing)
	owner.want(http.StatusNotFound, "PUT", likePath, nil, nil)
	moderator.want(http.StatusNotFound, "PUT", likePath, nil, nil)

	// While the video waits for moderation, only its owner and moderators see it.
	app.setStatus(t, videoID, video.StatusModeration)
	viewer.want(http.StatusNotFound, "PUT", likePath, nil, nil)
	viewer.want(http.StatusNotFound, "DELETE", likePath, nil, nil)
	owner.want(http.StatusNoContent, "PUT", likePath, nil, nil)
	moderator.want(http.StatusNoContent, "PUT", likePath, nil, nil)
	owner.want(http.StatusNoContent, "DELETE", likePath, nil, nil)
	moderator.want(http.StatusNoContent, "DELETE", likePath, nil, nil)

	// Once published, repeated likes and unlikes keep the counter exact.
	app.setStatus(t, videoID, video.StatusPublished)
	checkVideo := func(who *client, wantCount int64, wantLiked bool) {
		t.Helper()
		var got videoBody
		who.want(http.StatusOK, "GET", "/videos/"+videoID.String(), nil, &got)
		if got.LikeCount != wantCount || got.IsLiked != wantLiked {
			t.Fatalf("likeCount = %d, isLiked = %v, want %d, %v", got.LikeCount, got.IsLiked, wantCount, wantLiked)
		}
	}

	viewer.want(http.StatusNoContent, "DELETE", likePath, nil, nil)
	checkVideo(viewer, 0, false)

	viewer.want(http.StatusNoContent, "PUT", likePath, nil, nil)
	viewer.want(http.StatusNoContent, "PUT", likePath, nil, nil)
	checkVideo(viewer, 1, true)
	checkVideo(second, 1, false)

	second.want(http.StatusNoContent, "PUT", likePath, nil, nil)
	checkVideo(viewer, 2, true)

	viewer.want(http.StatusNoContent, "DELETE", likePath, nil, nil)
	viewer.want(http.StatusNoContent, "DELETE", likePath, nil, nil)
	checkVideo(viewer, 1, false)
	checkVideo(second, 1, true)
}

func TestSubscriptions(t *testing.T) {
	app := newTestApp(t)
	ownerA, chA := app.author(t)
	_, chB := app.author(t)
	_, chC := app.author(t)
	viewer := app.client(t)
	viewer.register(newEmail())
	guest := app.client(t)

	subA := "/channels/" + chA.ID.String() + "/subscription"
	guest.want(http.StatusUnauthorized, "PUT", subA, nil, nil)
	guest.want(http.StatusUnauthorized, "DELETE", subA, nil, nil)
	guest.want(http.StatusUnauthorized, "GET", "/subscriptions", nil, nil)

	ownerA.want(http.StatusForbidden, "PUT", subA, nil, nil)
	viewer.want(http.StatusNotFound, "PUT", "/channels/"+uuid.NewString()+"/subscription", nil, nil)
	viewer.want(http.StatusNotFound, "DELETE", "/channels/"+uuid.NewString()+"/subscription", nil, nil)

	checkChannel := func(who *client, wantCount int64, wantSubscribed bool) {
		t.Helper()
		var got channelBody
		who.want(http.StatusOK, "GET", "/channels/"+chA.ID.String(), nil, &got)
		if got.SubscriberCount != wantCount || got.IsSubscribed != wantSubscribed {
			t.Fatalf("subscriberCount = %d, isSubscribed = %v, want %d, %v",
				got.SubscriberCount, got.IsSubscribed, wantCount, wantSubscribed)
		}
	}

	viewer.want(http.StatusNoContent, "PUT", subA, nil, nil)
	viewer.want(http.StatusNoContent, "PUT", subA, nil, nil)
	checkChannel(viewer, 1, true)
	checkChannel(guest, 1, false)

	viewer.want(http.StatusNoContent, "PUT", "/channels/"+chB.ID.String()+"/subscription", nil, nil)
	viewer.want(http.StatusNoContent, "PUT", "/channels/"+chC.ID.String()+"/subscription", nil, nil)

	var first, second pageBody[channelRefBody]
	viewer.want(http.StatusOK, "GET", "/subscriptions?limit=2", nil, &first)
	if first.NextCursor == nil {
		t.Fatal("expected nextCursor")
	}
	viewer.want(http.StatusOK, "GET", "/subscriptions?limit=2&cursor="+*first.NextCursor, nil, &second)
	if second.NextCursor != nil {
		t.Fatalf("unexpected nextCursor: %s", *second.NextCursor)
	}
	gotIDs := []uuid.UUID{}
	for _, c := range append(first.Items, second.Items...) {
		gotIDs = append(gotIDs, c.ID)
	}
	if want := []uuid.UUID{chC.ID, chB.ID, chA.ID}; !slices.Equal(gotIDs, want) {
		t.Fatalf("subscriptions = %v, want %v", gotIDs, want)
	}

	viewer.want(http.StatusNoContent, "DELETE", subA, nil, nil)
	viewer.want(http.StatusNoContent, "DELETE", subA, nil, nil)
	checkChannel(viewer, 0, false)
}

func TestLikeLimit(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	path := "/videos/" + app.publish(t, owner, published{title: "Відео", category: app.categoryID(t)}).String() + "/like"
	for i := range likeLimit.Max {
		owner.want(http.StatusNoContent, []string{"PUT", "DELETE"}[i%2], path, nil, nil)
	}
	for _, method := range []string{"PUT", "DELETE"} {
		if resp := owner.want(http.StatusTooManyRequests, method, path, nil, nil); resp.Header.Get("Retry-After") == "" {
			t.Error("Retry-After is missing")
		}
	}
	// The limit belongs to the user and not to the video or the address.
	other := app.client(t)
	other.ip = owner.ip
	other.register(newEmail())
	other.want(http.StatusNoContent, "PUT", path, nil, nil)
}
