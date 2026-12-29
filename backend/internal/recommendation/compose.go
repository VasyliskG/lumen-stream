package recommendation

import "github.com/google/uuid"

const (
	// feedSize is the length of a feed. The catalog has the rest of the videos.
	feedSize = 500
	// Every ten places of the feed look the same: two are for the latest votes,
	// one is for a new video and the others are for all votes together. Without
	// own places one more like would be lost among hundreds of old votes, and a
	// new video would never get its first viewers.
	cycle = 10
	// maxRun is how many videos of one channel may go one after another.
	maxRun = 2
)

// origin is the list that a place of the feed was filled from.
type origin int

const (
	fromLatest origin = iota
	fromPersonal
	fromPopular
	fromFresh
	origins
)

// fallback is the order of the lists for a place whose own list has ended.
var fallback = [origins]origin{fromPersonal, fromPopular, fromLatest, fromFresh}

func placeOwner(place int) origin {
	switch place % cycle {
	case 0, 5:
		return fromLatest
	case 7:
		return fromFresh
	default:
		return fromPersonal
	}
}

type placed struct {
	item int32
	from origin
}

// compose fills at most size places from the lists, every item once. The limit
// for one channel gives way only when nothing else is left. It counts the video before
// the feed too, whose channel is before.
func compose(lists [origins][]int32, channelOf func(item int32) uuid.UUID, before uuid.UUID, size int) []placed {
	result := make([]placed, 0, size)
	used := map[int32]bool{}
	next := func(own origin, blocked *uuid.UUID) (placed, bool) {
		for _, from := range append([]origin{own}, fallback[:]...) {
			for len(lists[from]) > 0 && used[lists[from][0]] {
				lists[from] = lists[from][1:]
			}
			for _, item := range lists[from] {
				if !used[item] && (blocked == nil || channelOf(item) != *blocked) {
					return placed{item, from}, true
				}
			}
		}
		return placed{}, false
	}
	last, run := before, 1
	for len(result) < size {
		var blocked *uuid.UUID
		if run >= maxRun {
			blocked = &last
		}
		p, found := next(placeOwner(len(result)), blocked)
		if !found && blocked != nil {
			p, found = next(placeOwner(len(result)), nil)
		}
		if !found {
			break
		}
		used[p.item] = true
		result = append(result, p)
		if channel := channelOf(p.item); channel == last {
			run++
		} else {
			last, run = channel, 1
		}
	}
	return result
}

// interleave takes the first items of all lists, then the second ones and so on.
func interleave(lists [][]int32) []int32 {
	var result []int32
	for place, found := 0, true; found; place++ {
		found = false
		for _, list := range lists {
			if place < len(list) {
				result = append(result, list[place])
				found = true
			}
		}
	}
	return result
}
