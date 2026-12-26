package main

import (
	"cmp"
	"math"
	"math/rand/v2"
	"slices"
	"sync"

	"github.com/VasyliskG/lumen-stream/backend/internal/recommendation"
)

// The platform does not use this method, so it lives next to the evaluation.
//
// Hu, Koren, Volinsky. 2008. Collaborative Filtering for Implicit Feedback
// Datasets. ICDM '08, 263-272. Every user u and item i get a vector, x and y.
// The vectors minimize
//
//	sum over all u, i of c(u, i) * (p(u, i) - x(u)*y(i))^2 + regularization * (sum |x|^2 + sum |y|^2),
//
// where a positive interaction has p = 1 and c = 1 + weight, and everything
// else has p = 0 and c = 1. While one side is fixed, the best other side has an
// exact solution, so the two sides are solved in turn.

// alsSeed chooses the vectors of the items before the first step.
const alsSeed = 35

type alsParameters struct {
	// Factors is the length of a vector.
	Factors        int     `json:"factors"`
	Regularization float64 `json:"regularization"`
	// Weight is how much more a positive interaction counts than a missing one.
	Weight float64 `json:"weight"`
	// Steps is how many times both sides are solved.
	Steps int `json:"steps"`
	Seed  int `json:"seed"`
}

// defaultALS was chosen on the validation part before the test, see
// experiments/recommendations/README.md.
var defaultALS = alsParameters{Factors: 256, Regularization: 300, Weight: 5, Steps: 30, Seed: alsSeed}

// vectors has one row of numbers per user or item.
type vectors struct {
	width int
	data  []float64
}

func newVectors(rows, width int) vectors {
	return vectors{width: width, data: make([]float64, rows*width)}
}

func (v vectors) rows() int { return len(v.data) / v.width }

func (v vectors) row(i int32) []float64 {
	start := int(i) * v.width
	return v.data[start : start+v.width : start+v.width]
}

// als recommends the items with the largest product of the vectors.
type als struct {
	parameters alsParameters
	items      vectors
	gram       []float64
	// known are the items with a positive interaction, the longest vectors
	// first. The others have a zero vector, nothing is known about them.
	known []int32
	// sorted and lengths have the vectors of the known items in their order.
	sorted  vectors
	lengths []float64
	popular *recommendation.RecentPopular
	solvers sync.Pool
}

// newALS trains the vectors and calls progress with the loss after every step.
func newALS(t training, p alsParameters, threads int, progress func(step int, loss float64)) *als {
	items := len(t.genres)
	usersOf, itemsOf := groupEvents(t.events, items)
	m := &als{parameters: p, items: newVectors(items, p.Factors),
		popular: recommendation.NewRecentPopular(t.events, items)}
	m.solvers.New = func() any { return newSolver(p) }
	for item := range int32(items) { //nolint:gosec // items are int32 by definition
		if len(usersOf[item]) == 0 {
			continue
		}
		m.known = append(m.known, item)
		random := rand.New(rand.NewPCG(uint64(p.Seed), uint64(item))) //nolint:gosec // training must be repeatable
		for i := range m.items.row(item) {
			m.items.row(item)[i] = (random.Float64() - 0.5) / math.Sqrt(float64(p.Factors))
		}
	}

	users := newVectors(len(itemsOf), p.Factors)
	m.gram = gram(m.items, threads)
	for step := range p.Steps {
		solveAll(users, m.items, m.gram, itemsOf, p, threads)
		usersGram := gram(users, threads)
		solveAll(m.items, users, usersGram, usersOf, p, threads)
		m.gram = gram(m.items, threads)
		progress(step+1, loss(users, m.items, usersGram, m.gram, itemsOf, p, threads))
	}
	m.sortByLength()
	return m
}

func (m *als) sortByLength() {
	length := func(item int32) float64 { return math.Sqrt(dot(m.items.row(item), m.items.row(item))) }
	slices.SortFunc(m.known, func(a, b int32) int {
		return cmp.Or(cmp.Compare(length(b), length(a)), cmp.Compare(a, b))
	})
	m.sorted = newVectors(len(m.known), m.items.width)
	m.lengths = make([]float64, len(m.known))
	for i, item := range m.known {
		copy(m.sorted.row(int32(i)), m.items.row(item)) //nolint:gosec // items are int32 by definition
		m.lengths[i] = length(item)
	}
}

// Recommend solves the vector of the viewer from the liked items at the moment
// of the request, so a new like counts without a new training.
func (m *als) Recommend(query recommendation.Query, k int) []int32 {
	picked := make([]int32, 0, k)
	if len(query.Liked) > 0 {
		s := m.solvers.Get().(*solver)
		defer m.solvers.Put(s)
		s.solve(s.viewer, m.items, m.gram, query.Liked)
		for _, c := range m.best(s.viewer, query.Seen, k) {
			picked = append(picked, c.item)
		}
	}
	// This list has k items, so there are enough also without the picked ones.
	for _, item := range m.popular.Recommend(query, k) {
		if len(picked) < k && !slices.Contains(picked, item) {
			picked = append(picked, item)
		}
	}
	return picked
}

type scored struct {
	item  int32
	score float64
}

func compareScored(a, b scored) int {
	return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(a.item, b.item))
}

// best returns at most k items that are not seen and have a positive score. A
// product is never larger than the product of the lengths, so the search stops
// when no item that is left can get a place.
func (m *als) best(viewer []float64, seen []int32, k int) []scored {
	// The margin covers the rounding of the products.
	longest := math.Sqrt(dot(viewer, viewer)) * (1 + 1e-9)
	list := make([]scored, 0, k+1)
	for i, item := range m.known {
		if len(list) == k && longest*m.lengths[i] < list[k-1].score {
			break
		}
		c := scored{item: item, score: dot(viewer, m.sorted.row(int32(i)))} //nolint:gosec // items are int32 by definition
		if c.score <= 0 || len(list) == k && compareScored(c, list[k-1]) > 0 {
			continue
		}
		if _, found := slices.BinarySearch(seen, item); found {
			continue
		}
		place, _ := slices.BinarySearchFunc(list, c, compareScored)
		list = slices.Insert(list, place, c)
		list = list[:min(len(list), k)]
	}
	return list
}

// groupEvents returns the users of every item and the items of every user.
func groupEvents(events []recommendation.Event, items int) (usersOf, itemsOf [][]int32) {
	users := 0
	for _, event := range events {
		users = max(users, int(event.User)+1)
	}
	group := func(size int, key, value func(recommendation.Event) int32) [][]int32 {
		counts := make([]int, size)
		for _, event := range events {
			counts[key(event)]++
		}
		all, rows, start := make([]int32, len(events)), make([][]int32, size), 0
		for i, count := range counts {
			rows[i] = all[start : start : start+count]
			start += count
		}
		for _, event := range events {
			rows[key(event)] = append(rows[key(event)], value(event))
		}
		return rows
	}
	user := func(e recommendation.Event) int32 { return e.User }
	item := func(e recommendation.Event) int32 { return e.Item }
	return group(items, item, user), group(users, user, item)
}

// solveAll finds the best vectors of one side while the other one is fixed.
// Every row is solved alone, so the number of threads changes nothing.
func solveAll(side, fixed vectors, gram []float64, positives [][]int32, p alsParameters, threads int) {
	solvers := sync.Pool{New: func() any { return newSolver(p) }}
	parallel(len(positives), threads, func(i int) {
		s := solvers.Get().(*solver)
		defer solvers.Put(s)
		s.solve(side.row(int32(i)), fixed, gram, positives[i]) //nolint:gosec // users and items are int32
	})
}

// solver has the memory for one system of equations.
type solver struct {
	parameters alsParameters
	matrix     []float64
	viewer     []float64
}

func newSolver(p alsParameters) *solver {
	return &solver{parameters: p, matrix: make([]float64, p.Factors*p.Factors), viewer: make([]float64, p.Factors)}
}

// solve writes to result the vector x with
//
//	(gram + weight * sum y*y' + regularization * I) x = (1 + weight) * sum y,
//
// where the sums go over the positives. The gram matrix of all rows is common,
// so a missing interaction costs nothing: this is the main idea of the paper.
func (s *solver) solve(result []float64, fixed vectors, gram []float64, positives []int32) {
	clear(result)
	if len(positives) == 0 {
		return
	}
	copy(s.matrix, gram)
	addProducts(s.matrix, fixed, positives, s.parameters.Weight)
	for i := range result {
		s.matrix[i*len(result)+i] += s.parameters.Regularization
	}
	for _, positive := range positives {
		for i, value := range fixed.row(positive) {
			result[i] += (1 + s.parameters.Weight) * value
		}
	}
	solveSymmetric(s.matrix, result)
}

// addProducts adds weight * y*y' of the given rows to the upper triangle of the
// matrix. Almost all time of the training is spent here; four rows at once need
// four times fewer writes to memory.
func addProducts(matrix []float64, v vectors, rows []int32, weight float64) {
	k := v.width
	for ; len(rows) >= 4; rows = rows[4:] {
		a, b, c, d := v.row(rows[0]), v.row(rows[1]), v.row(rows[2]), v.row(rows[3])
		for i := range k {
			wa, wb, wc, wd := weight*a[i], weight*b[i], weight*c[i], weight*d[i]
			line := matrix[i*k+i : (i+1)*k]
			ta, tb, tc, td := a[i:][:len(line)], b[i:][:len(line)], c[i:][:len(line)], d[i:][:len(line)]
			for j := range line {
				line[j] += wa*ta[j] + wb*tb[j] + wc*tc[j] + wd*td[j]
			}
		}
	}
	for _, row := range rows {
		a := v.row(row)
		for i := range k {
			subtract(matrix[i*k+i:(i+1)*k], a[i:], -weight*a[i])
		}
	}
}

// solveSymmetric replaces b with the solution of the system. It uses only the
// upper triangle and overwrites it with the Cholesky decomposition U'U. The
// matrix is positive definite because the regularization is above zero.
func solveSymmetric(matrix, b []float64) {
	k := len(b)
	for i := range k {
		line := matrix[i*k : (i+1)*k]
		pivot := 1 / math.Sqrt(line[i])
		for j := i; j < k; j++ {
			line[j] *= pivot
		}
		for j := i + 1; j < k; j++ {
			subtract(matrix[j*k+j:(j+1)*k], line[j:], line[j])
		}
	}
	for i := range k {
		b[i] /= matrix[i*k+i]
		subtract(b[i+1:], matrix[i*k+i+1:(i+1)*k], b[i])
	}
	for i := k - 1; i >= 0; i-- {
		b[i] = (b[i] - dot(matrix[i*k+i+1:(i+1)*k], b[i+1:])) / matrix[i*k+i]
	}
}

// subtract does a -= factor * b.
func subtract(a, b []float64, factor float64) {
	b = b[:len(a)]
	for i := range a {
		a[i] -= factor * b[i]
	}
}

func dot(a, b []float64) float64 {
	b = b[:len(a)]
	var s0, s1, s2, s3 float64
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

// gram returns the upper triangle of the sum of y*y' over all rows. A sum of
// floating point numbers depends on their order, so the blocks have a fixed
// size and are added in a fixed order.
func gram(v vectors, threads int) []float64 {
	const block = 4096
	parts := make([][]float64, (v.rows()+block-1)/block)
	parallel(len(parts), threads, func(i int) {
		rows := make([]int32, 0, block)
		for row := i * block; row < min((i+1)*block, v.rows()); row++ {
			rows = append(rows, int32(row)) //nolint:gosec // users and items are int32
		}
		parts[i] = make([]float64, v.width*v.width)
		addProducts(parts[i], v, rows, 1)
	})
	total := make([]float64, v.width*v.width)
	for _, part := range parts {
		subtract(total, part, -1)
	}
	return total
}

// loss is the function that the training minimizes. The sum of (x*y)^2 over all
// pairs is the sum of products of the two gram matrices, so only the positives
// are visited one by one.
func loss(users, items vectors, usersGram, itemsGram []float64, itemsOf [][]int32, p alsParameters, threads int) float64 {
	total := 0.0
	for i := range p.Factors {
		for j := i; j < p.Factors; j++ {
			product := usersGram[i*p.Factors+j] * itemsGram[i*p.Factors+j]
			if i != j {
				product *= 2 // the lower triangle is the same
			}
			total += product
		}
		total += p.Regularization * (usersGram[i*p.Factors+i] + itemsGram[i*p.Factors+i])
	}
	ofUser := make([]float64, len(itemsOf))
	parallel(len(itemsOf), threads, func(user int) {
		for _, item := range itemsOf[user] {
			product := dot(users.row(int32(user)), items.row(item)) //nolint:gosec // users are int32
			ofUser[user] += (1+p.Weight)*(1-product)*(1-product) - product*product
		}
	})
	for _, value := range ofUser {
		total += value
	}
	return total
}
