package moderation

import (
	"cmp"
	"maps"
	"slices"
)

// An automatic reason is stored and returned as a code, and the client has its text
// in every language. The list of the codes is ReasonCode in the contract.

// reasonAllowed goes to the service, which asks for a reason of every decision.
// Moderators may publish without one.
const reasonAllowed = "no_violations"

// noteReported tells moderators why content without findings waits for them.
const noteReported = "reported_before"

// reasons are the explanations for one kind of content.
type reasons struct {
	// general is for a rejection when the service does not say which item is wrong.
	general string
	byLabel map[string]string
	// notChecked is what moderators see in their queue.
	notChecked string
}

var videoReasons = reasons{
	general: "video_violation",
	byLabel: map[string]string{
		labelTitle:       "video_title",
		labelDescription: "video_description",
		labelTags:        "video_tags",
		labelFrame:       "video_frames",
	},
	notChecked: "video_not_checked",
}

var commentReasons = reasons{
	general:    "comment_violation",
	notChecked: "comment_not_checked",
}

var channelReasons = reasons{
	general: "channel_violation",
	byLabel: map[string]string{
		labelTitle:       "channel_title",
		labelDescription: "channel_description",
	},
	notChecked: "channel_not_checked",
}

var playlistReasons = reasons{
	general:    "playlist_title",
	notChecked: "playlist_not_checked",
}

var subtitlesReasons = reasons{
	general:    "subtitles_violation",
	notChecked: "subtitles_not_checked",
}

var postReasons = reasons{
	general: "post_violation",
	byLabel: map[string]string{
		labelPost:   "post_text",
		labelImage:  "post_images",
		labelOption: "post_poll",
	},
	notChecked: "post_not_checked",
}

// reasonCodes returns every code that the platform can store as a reason.
func reasonCodes() []string {
	codes := []string{reasonAllowed, noteReported}
	for _, r := range []reasons{videoReasons, commentReasons, channelReasons, playlistReasons, subtitlesReasons, postReasons} {
		codes = append(codes, r.general, r.notChecked)
		codes = slices.AppendSeq(codes, maps.Values(r.byLabel))
	}
	return codes
}

// rejectReason explains a rejection to the author. The words of a moderator come
// first. Otherwise the most certain finding tells which part to change; its
// category and explanation are written for moderators and stay in the service.
func rejectReason(check Check, items []Item, texts reasons) string {
	if check.Decision != nil && check.Decision.Reason != "" {
		return check.Decision.Reason
	}
	reason, best := texts.general, -1.0
	for _, f := range check.Findings {
		if f.ItemPosition < 0 || f.ItemPosition >= len(items) || f.Confidence <= best {
			continue
		}
		reason, best = cmp.Or(texts.byLabel[items[f.ItemPosition].Label], texts.general), f.Confidence
	}
	return reason
}
