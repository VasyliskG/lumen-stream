package recommendation

import "sync"

// ItemBased recommends the items similar to those that the viewer liked. When
// this is not enough, it adds popular ones.
type ItemBased struct {
	neighbours [][]Neighbour
	popular    *RecentPopular
	sums       sync.Pool
}

// NewItemBased takes the result of Similar and the method for the empty places.
func NewItemBased(neighbours [][]Neighbour, popular *RecentPopular) *ItemBased {
	return &ItemBased{neighbours: neighbours, popular: popular, sums: sync.Pool{New: func() any {
		return &sums{of: make([]float64, len(neighbours))}
	}}}
}

// sums has the total similarity of every item to the liked ones.
type sums struct {
	of      []float64
	touched []int32
}

// Recommend returns at most k items, the best first.
func (r *ItemBased) Recommend(query Query, k int) []int32 {
	picked := make([]int32, 0, k)
	for _, c := range r.rank(query, k) {
		picked = append(picked, c.item)
	}
	return r.popular.fill(picked, query, k)
}

// rank returns at most k items similar to the liked ones, with the total
// similarity as the score.
func (r *ItemBased) rank(query Query, k int) []candidate {
	total := r.sums.Get().(*sums)
	defer r.sums.Put(total)
	for _, liked := range query.Liked {
		for _, n := range r.neighbours[liked] {
			if total.of[n.Item] == 0 {
				total.touched = append(total.touched, n.Item)
			}
			total.of[n.Item] += float64(n.Score)
		}
	}
	// Seen items get no sum, so they cannot take a place.
	for _, seen := range query.Seen {
		total.of[seen] = 0
	}
	best := newTop(k)
	for _, item := range total.touched {
		if total.of[item] > 0 {
			best.add(candidate{item: item, score: float32(total.of[item])})
		}
		total.of[item] = 0
	}
	total.touched = total.touched[:0]
	return best.sorted()
}
