package recommendation

const (
	// rejectionDays is how long a rejected video lowers its channel.
	rejectionDays = 90
	// minRejected keeps one mistake from lowering a small channel.
	minRejected = 2
	// allowedShare of rejected videos changes nothing.
	allowedShare = 0.2
	// minFactor is the lower limit: the feed lowers a channel and never hides it.
	minFactor = 0.5
	// latestSkips have an influence, so an old mood is forgotten. All skips still hide
	// their videos.
	latestSkips = 100
	// latestDislikes is the same for the videos that do not interest the viewer.
	latestDislikes = 100
	// dislikeWeight makes a clear "not interested" stronger than a skip, which may be
	// chance.
	dislikeWeight = 2
)

// channelFactor is what the scores of a channel are multiplied by. It depends on
// how many of the videos decided in the last rejectionDays days were rejected:
//
//	factor = 1 - (rejected/decided - allowedShare), from minFactor to 1
//
// The factor is only for the feed. Search, the catalog, subscriptions and the
// page of the channel do not use it.
func channelFactor(decided, rejected int64) float64 {
	if rejected < minRejected {
		return 1
	}
	share := float64(rejected) / float64(decided)
	return min(1, max(minFactor, 1-(share-allowedShare)))
}

// interestFactor is what the score of a video is multiplied by when the viewer has
// skipped similar short ones or is not interested in similar ones. It depends on the sum
// of its similarities to them, where a video without interest counts dislikeWeight times:
//
//	factor = 1 / (1 + sum), not less than minFactor
//
// Videos with the same topics are similar by 0.3 at most, so one skip takes away less
// than a quarter and one "not interested" less than two fifths. No number of them
// removes a topic.
func interestFactor(similarity float64) float64 {
	return max(minFactor, 1/(1+similarity))
}
