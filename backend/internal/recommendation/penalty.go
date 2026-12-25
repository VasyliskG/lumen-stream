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
