package main

import (
	"cmp"
	"slices"

	"github.com/VasyliskG/lumen-stream/backend/internal/recommendation"
)

// content tells how similar the descriptions of two films are, from 0 to 1. It
// knows nothing about the viewers, so it also works for a film without likes.
type content interface {
	// row writes the similarity of the item to every one of the others.
	row(item int32, others []int32, result []float32)
}

// sets compares features, for example genres or tags, with the Jaccard index,
// as the platform does. The features of an item are in ascending order.
type sets [][]int32

func (s sets) row(item int32, others []int32, result []float32) {
	own := s[item]
	for i, other := range others {
		features := s[other]
		common := 0
		for a, b := 0, 0; a < len(own) && b < len(features); {
			switch {
			case own[a] == features[b]:
				common++
				a++
				b++
			case own[a] < features[b]:
				a++
			default:
				b++
			}
		}
		result[i] = 0
		if common > 0 {
			result[i] = float32(common) / float32(len(own)+len(features)-common)
		}
	}
}

// embeddings compares vectors of length 1 with the cosine. A negative one means
// nothing in common.
type embeddings struct {
	width int
	data  []float32
}

func (e embeddings) of(item int32) []float32 {
	return e.data[int(item)*e.width : (int(item)+1)*e.width]
}

func (e embeddings) row(item int32, others []int32, result []float32) {
	own := e.of(item)
	for i, other := range others {
		result[i] = max(cosine(own, e.of(other)), 0)
	}
}

func cosine(a, b []float32) float32 {
	b = b[:len(a)]
	var s0, s1, s2, s3 float32
	i := 0
	for ; i+4 <= len(a); i += 4 {
		s0 += a[i] * b[i]
		s1 += a[i+1] * b[i+1]
		s2 += a[i+2] * b[i+2]
		s3 += a[i+3] * b[i+3]
	}
	for ; i < len(a); i++ {
		s0 += a[i] * b[i]
	}
	return s0 + s1 + s2 + s3
}

// blend is (1 - share) * base + share * other.
type blend struct {
	base, other content
	share       float32
}

func (m blend) row(item int32, others []int32, result []float32) {
	m.base.row(item, others, result)
	second := make([]float32, len(others))
	m.other.row(item, others, second)
	for i := range result {
		result[i] = (1-m.share)*result[i] + m.share*second[i]
	}
}

// ranked is a candidate for a list; a smaller place wins between equal scores.
type ranked struct {
	item  int32
	score float32
	place uint64
}

func compareRanked(a, b ranked) int {
	return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(a.place, b.place), cmp.Compare(a.item, b.item))
}

// shortlist keeps the best n candidates. It sorts only when it has twice as many.
type shortlist struct {
	n     int
	items []ranked
	full  bool
	worst ranked
}

func (s *shortlist) add(c ranked) {
	if s.full && compareRanked(c, s.worst) > 0 {
		return
	}
	s.items = append(s.items, c)
	if len(s.items) >= 2*s.n {
		s.items = s.sorted()
		s.full, s.worst = true, s.items[s.n-1]
	}
}

func (s *shortlist) sorted() []ranked {
	slices.SortFunc(s.items, compareRanked)
	return s.items[:min(len(s.items), s.n)]
}

func neighboursOf(s *shortlist) []recommendation.Neighbour {
	found := s.sorted()
	list := make([]recommendation.Neighbour, len(found))
	for i, c := range found {
		list[i] = recommendation.Neighbour{Item: c.item, Score: c.score}
	}
	return list
}

// nearest finds for every given item the n most similar of the others. Equal
// ones go in a random order: the numbers of MovieLens grow with time, so an
// order by number would tell which films are old and well known. Every item has
// its own order, or the same few films would be the neighbours of a whole genre.
func nearest(c content, items, others []int32, catalog, n, threads int) [][]recommendation.Neighbour {
	result := make([][]recommendation.Neighbour, catalog)
	parallel(len(items), threads, func(i int) {
		row := make([]float32, len(others))
		c.row(items[i], others, row)
		best := shortlist{n: n}
		for j, score := range row {
			if score > 0 && others[j] != items[i] {
				best.add(ranked{others[j], score, mix(int64(items[i]), others[j])})
			}
		}
		result[items[i]] = neighboursOf(&best)
	})
	return result
}

// withUsers adds the content to the similarity by common users with the formula
// of the platform, (1 - weight) * users + weight * content, for several weights
// at once: the content of all pairs is the slow part. Of equal ones the popular
// is first, as in recommendation.Similar.
func withUsers(
	byUsers [][]recommendation.Neighbour, c content, items []int32, likes []int32, weights []float64, n, threads int,
) [][][]recommendation.Neighbour {
	catalog := make([]int32, len(byUsers))
	for i := range catalog {
		catalog[i] = int32(i) //nolint:gosec // items are int32 by definition
	}
	result := make([][][]recommendation.Neighbour, len(weights))
	for w := range result {
		result[w] = make([][]recommendation.Neighbour, len(byUsers))
	}
	parallel(len(items), threads, func(i int) {
		item := items[i]
		row, users := make([]float32, len(catalog)), make([]float32, len(catalog))
		c.row(item, catalog, row)
		for _, neighbour := range byUsers[item] {
			users[neighbour.Item] = neighbour.Score
		}
		for w, weight := range weights {
			best := shortlist{n: n}
			for other := range catalog {
				score := (1-weight)*float64(users[other]) + weight*float64(row[other])
				if score > 0 && catalog[other] != item {
					best.add(ranked{catalog[other], float32(score), ^uint64(likes[other])}) //nolint:gosec // a count is not negative
				}
			}
			result[w][item] = neighboursOf(&best)
		}
	})
	return result
}
