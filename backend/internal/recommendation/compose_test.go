package recommendation

import (
	"slices"
	"testing"

	"github.com/google/uuid"
)

func items(places []placed) []int32 {
	found := []int32{}
	for _, p := range places {
		found = append(found, p.item)
	}
	return found
}

func sequence(from, to int32) []int32 {
	var list []int32
	for item := from; item < to; item++ {
		list = append(list, item)
	}
	return list
}

func TestComposePlaces(t *testing.T) {
	channels := make([]uuid.UUID, 100)
	for i := range channels {
		channels[i] = uuid.New()
	}
	channelOf := func(item int32) uuid.UUID { return channels[item] }
	lists := [origins][]int32{
		fromLatest:   {11, 20, 21},
		fromPersonal: sequence(10, 20),
		fromPopular:  sequence(0, 40),
		fromFresh:    {30, 31},
	}
	got := compose(lists, channelOf, uuid.Nil, 100)
	if want := []int32{11, 10, 12, 13, 14, 20, 15, 30, 16, 17, 21, 18, 19, 0, 1}; !slices.Equal(items(got)[:15], want) {
		t.Errorf("feed = %v, want %v", items(got)[:15], want)
	}
	if got[17].item != 31 || got[17].from != fromFresh {
		t.Errorf("place 17 = %v, want the second new video", got[17])
	}
	all := items(got)
	slices.Sort(all)
	if !slices.Equal(all, sequence(0, 40)) {
		t.Errorf("sorted feed = %v, want every video once", all)
	}
	if short := compose(lists, channelOf, uuid.Nil, 7); !slices.Equal(items(short), items(got)[:7]) {
		t.Errorf("a short feed = %v", items(short))
	}
}

func TestComposeChannels(t *testing.T) {
	big, small := uuid.New(), uuid.New()
	channelOf := func(item int32) uuid.UUID {
		if item < 6 {
			return big
		}
		return small
	}
	got := items(compose([origins][]int32{fromPopular: sequence(0, 8)}, channelOf, uuid.Nil, 10))
	// When only one channel is left, its videos are still shown.
	if want := []int32{0, 1, 6, 2, 3, 7, 4, 5}; !slices.Equal(got, want) {
		t.Errorf("feed = %v, want %v", got, want)
	}
	got = items(compose([origins][]int32{fromPopular: sequence(0, 8)}, channelOf, big, 10))
	if want := []int32{0, 6, 1, 2, 7, 3, 4, 5}; !slices.Equal(got, want) {
		t.Errorf("feed after a video of the big channel = %v, want %v", got, want)
	}
	if got := compose([origins][]int32{}, channelOf, uuid.Nil, 10); len(got) != 0 {
		t.Errorf("a feed without videos = %v", got)
	}
}

func TestInterleave(t *testing.T) {
	got := interleave([][]int32{{1, 2, 3}, nil, {4}, {5, 6}})
	if want := []int32{1, 4, 5, 2, 6, 3}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
