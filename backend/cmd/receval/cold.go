package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"text/tabwriter"
	"time"

	"github.com/VasyliskG/lumen-stream/backend/internal/recommendation"
)

// This experiment is about films without a single like. A part of the catalog is
// "new": the methods get none of its positives. There are two questions: in
// which order to show the new films, and whether a new film gets into a list
// where it competes with the known ones.

const (
	// One of newShare films is new.
	newShare = 10
	// randomSeed chooses the new films and the order of equal ones.
	randomSeed = 33
	// The test and the validation have different new films.
	newInTest       = 0
	newInValidation = 1
	// contentNeighbours is the length of a list of similar films in the whole
	// catalog, the same as for common users.
	contentNeighbours = 800
)

// Names of the methods. Those with "topics" have the formula that the platform
// uses for the places of new videos; the others add up similarities to the
// liked films.
const (
	coldRandom         = "random"
	coldTopics         = "genres-topics"
	coldTagTopics      = "tags-topics"
	coldGenres         = "genres"
	coldWords          = "genres+words"
	coldEmbeddings     = "embeddings"
	coldGenresAndText  = "genres+embeddings"
	coldTags           = "tags"
	coldTagsAndText    = "tags+embeddings"
	coldTextWithTags   = "embeddings-tags"
	coldTextWithYear   = "embeddings-year"
	coldTextTitleOnly  = "embeddings-title"
	coldPlatform       = "item-based-content"
	coldPlatformValues = "item-based-content-platform"
	coldRecent         = "popular-recent"
)

// coldParameters of one method.
type coldParameters struct {
	// Neighbours is how many similar new films every liked film has.
	Neighbours int `json:"neighbours,omitempty"`
	// Share is the part of the embeddings in a blend with genres or tags.
	Share float64 `json:"share,omitempty"`
	// Weight is the part of the content next to common users, in the whole catalog.
	Weight float64 `json:"weight,omitempty"`
}

// chosenCold was chosen on the validation part before the test, see
// experiments/recommendations/README.md.
var chosenCold = map[string]coldParameters{
	coldGenres:        {Neighbours: 3, Weight: 0.05},
	coldWords:         {Neighbours: 3, Weight: 0.1},
	coldEmbeddings:    {Neighbours: 3, Weight: 0.1},
	coldGenresAndText: {Neighbours: 3, Share: 0.9, Weight: 0.1},
	coldTags:          {Neighbours: 3, Weight: 0.4},
	coldTagsAndText:   {Neighbours: 1, Share: 0.1, Weight: 0.4},
	coldTextWithTags:  {Neighbours: 3},
	coldTextWithYear:  {Neighbours: 3},
	coldTextTitleOnly: {Neighbours: 3},
}

// coldBaselines are the simpler methods that every method is compared with.
var coldBaselines = map[string][]string{
	coldTopics:        {coldRandom},
	coldTagTopics:     {coldTopics},
	coldGenres:        {coldRandom, coldTopics},
	coldWords:         {coldTopics, coldGenres},
	coldEmbeddings:    {coldRandom, coldTopics, coldGenres, coldWords},
	coldGenresAndText: {coldTopics, coldGenres, coldEmbeddings},
	coldTags:          {coldGenres, coldTagTopics},
	coldTagsAndText:   {coldTags, coldTagTopics},
	coldTextWithTags:  {coldEmbeddings, coldTags},
	coldTextWithYear:  {coldEmbeddings},
	coldTextTitleOnly: {coldEmbeddings, coldGenres},
}

type coldReport struct {
	Dataset dataset      `json:"dataset"`
	Vectors []vectorFile `json:"vectors"`
	Split   splitStats   `json:"split"`
	New     newStats     `json:"new"`
	// Order is about the new films alone, Catalog about all films together.
	Order   []coldResult `json:"order"`
	Catalog []coldResult `json:"catalog"`
}

type newStats struct {
	Seed  int `json:"seed"`
	Films int `json:"films"`
	// HiddenPositives are the likes that were taken out of the training.
	HiddenPositives int `json:"hiddenPositives"`
	TestPositives   int `json:"testPositives"`
	// Users have a new film in the test, the others do not count in Order.
	Users        int `json:"users"`
	UsersWithout int `json:"usersWithoutNew"`
	// UsersWithoutLikes have liked only new films before the boundary.
	UsersWithoutLikes int `json:"usersWithoutKnownLikes"`
}

type coldResult struct {
	Method      string         `json:"method"`
	Parameters  coldParameters `json:"parameters"`
	Precision   interval       `json:"precision"`
	Recall      interval       `json:"recall"`
	NDCG        interval       `json:"ndcg"`
	Films       int            `json:"recommendedItems"`
	Differences []difference   `json:"differences,omitempty"`
	// Places tells about the new films in the lists of the whole catalog.
	Places *newPlaces `json:"newInLists,omitempty"`
}

type newPlaces struct {
	// PerList is the mean number of new films among the ten.
	PerList float64 `json:"perList"`
	// Lists is the share of the lists with at least one.
	Lists float64 `json:"listsWithNew"`
	// Recall is the share of the liked new films that got into the ten.
	Recall interval `json:"recallOfNew"`
}

// coldData is everything that the methods and the evaluation share.
type coldData struct {
	source  dataset
	catalog int
	genres  [][]int32
	tags    [][]int32
	words   [][]int32
	vectors []vectors32
	parts   *split
	isNew   []bool
	new     []int32
	// known are the films with positives in the training part, likes are the
	// numbers of these positives.
	known []int32
	likes []int32
	// newCases have only the new films as relevant ones.
	newCases []testCase
	stats    newStats
	threads  int
}

type vectors32 struct {
	file vectorFile
	embeddings
}

func runCold(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("receval cold", flag.ContinueOnError)
	flags.SetOutput(stderr)
	data := flags.String("data", "", "MovieLens archive, for example ml-32m.zip")
	files := flags.String("vectors", "", "files from experiments/embeddings, separated by commas")
	tune := flags.String("tune", "", "choose the parameters on the validation part and write all tries to this file")
	withALS := flags.Bool("als", false, "train ALS too, about half an hour")
	output := flags.String("json", "", "file for the result in JSON (optional)")
	threads := flags.Int("threads", runtime.GOMAXPROCS(0), "number of threads; it does not change the result")
	if err := flags.Parse(args); err != nil {
		return err
	}
	switch {
	case flags.NArg() > 0:
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	case *data == "" || *files == "":
		return errors.New("-data and -vectors must be set")
	case *threads < 1:
		return errors.New("-threads must be at least 1")
	case *tune != "" && (*withALS || *output != ""):
		return errors.New("-tune uses the validation part, so it has no -als and no -json")
	}
	c, err := loadCold(*data, strings.Split(*files, ","), *tune != "", *threads)
	if err != nil {
		return fmt.Errorf("%s: %w", *data, err)
	}
	if *tune != "" {
		return c.tune(*tune, stderr)
	}
	result, err := c.measure(*withALS, stderr)
	if err != nil {
		return err
	}
	if *output != "" {
		if err := writeJSON(*output, result); err != nil {
			return err
		}
	}
	return printCold(stdout, result)
}

func loadCold(name string, vectorNames []string, validation bool, threads int) (*coldData, error) {
	sum, err := checksum(name)
	if err != nil {
		return nil, err
	}
	files, err := openArchive(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = files.Close() }()
	catalog, genres, err := files.readFilms()
	if err != nil {
		return nil, err
	}
	films, err := files.describe(catalog, genres)
	if err != nil {
		return nil, err
	}
	c := &coldData{
		source:  dataset{File: filepath.Base(name), SHA256: sum, Items: len(catalog)},
		catalog: len(catalog), tags: genresAndTags(films), words: genresAndWords(films), threads: threads,
		isNew: make([]bool, len(catalog)), likes: make([]int32, len(catalog)),
	}
	for _, f := range catalog {
		slices.Sort(f.genres)
		c.genres = append(c.genres, f.genres)
	}
	for _, vectorName := range vectorNames {
		file, e, err := readVectors(vectorName, films)
		if err != nil {
			return nil, err
		}
		c.vectors = append(c.vectors, vectors32{file, e})
	}

	group := uint64(newInTest)
	if validation {
		group = newInValidation
	}
	for item := range int32(len(catalog)) { //nolint:gosec // a catalog is far smaller than 2^31
		if mix(randomSeed, item)%newShare == group {
			c.isNew[item] = true
			c.new = append(c.new, item)
		}
	}
	c.parts = &split{validation: validation, newFilms: c.isNew}
	if err := files.readRatings(catalog, c.parts.add); err != nil {
		return nil, err
	}
	for _, event := range c.parts.train {
		c.likes[event.Item]++
	}
	for item, likes := range c.likes {
		if likes > 0 {
			c.known = append(c.known, int32(item)) //nolint:gosec // items are int32 by definition
		}
	}
	c.stats = newStats{Seed: randomSeed, Films: len(c.new), HiddenPositives: c.parts.stats.NewPositive}
	for _, one := range c.parts.cases {
		if len(one.query.Liked) == 0 {
			c.stats.UsersWithoutLikes++
		}
		relevant := slices.DeleteFunc(slices.Clone(one.relevant), func(item int32) bool { return !c.isNew[item] })
		if len(relevant) == 0 {
			c.stats.UsersWithout++
			continue
		}
		c.stats.TestPositives += len(relevant)
		c.newCases = append(c.newCases, testCase{query: one.query, relevant: relevant})
	}
	c.stats.Users = len(c.newCases)
	if len(c.newCases) == 0 {
		return nil, errors.New("no user has a new film in the test")
	}
	return c, nil
}

// text returns the only vectors of this kind of text.
func (c *coldData) text(kind string) (content, bool) {
	for _, v := range c.vectors {
		if v.file.Text == kind {
			return v.embeddings, true
		}
	}
	return nil, false
}

// contentOf returns false when there are no vectors for the method.
func (c *coldData) contentOf(method string, p coldParameters) (content, bool) {
	mixed := func(base content) (content, bool) {
		vectors, found := c.text(textGenres)
		return blend{base, vectors, float32(p.Share)}, found
	}
	switch method {
	case coldGenres:
		return sets(c.genres), true
	case coldTags:
		return sets(c.tags), true
	case coldWords:
		return sets(c.words), true
	case coldGenresAndText:
		return mixed(sets(c.genres))
	case coldTagsAndText:
		return mixed(sets(c.tags))
	case coldEmbeddings:
		return c.text(textGenres)
	case coldTextWithTags:
		return c.text(textTags)
	case coldTextWithYear:
		return c.text(textYear)
	case coldTextTitleOnly:
		return c.text(textTitle)
	}
	return nil, false
}

// newOrder recommends only new films.
type newOrder struct {
	films []int32
	// score adds the scores of the films to the zeros in total, by item.
	score  func(liked []int32, total []float64)
	totals *sync.Pool
}

// Recommend orders equal films by chance, for every viewer in another way.
func (o newOrder) Recommend(query recommendation.Query, k int) []int32 {
	pooled := o.totals.Get().(*[]float64)
	total := *pooled
	defer func() {
		for _, item := range o.films {
			total[item] = 0
		}
		o.totals.Put(pooled)
	}()
	o.score(query.Liked, total)
	// The query has no number of the user, its content stands for one.
	viewer := query.Now
	for _, item := range query.Seen {
		viewer = int64(mix(viewer, item) >> 32) //nolint:gosec // only the bits matter
	}
	best := shortlist{n: k}
	for _, item := range o.films {
		if _, seen := slices.BinarySearch(query.Seen, item); !seen {
			best.add(ranked{item, float32(total[item]), mix(viewer, item)})
		}
	}
	list := make([]int32, 0, k)
	for _, one := range best.sorted() {
		list = append(list, one.item)
	}
	return list
}

func (c *coldData) order(score func(liked []int32, total []float64)) method {
	return newOrder{films: c.new, score: score, totals: &sync.Pool{New: func() any {
		total := make([]float64, c.catalog)
		return &total
	}}}
}

func randomScore([]int32, []float64) {}

// similarScore adds up the similarities to the liked films, as ItemBased does.
func similarScore(neighbours [][]recommendation.Neighbour, limit int) func([]int32, []float64) {
	return func(liked []int32, total []float64) {
		for _, item := range liked {
			for _, n := range neighbours[item][:min(len(neighbours[item]), limit)] {
				total[n.Item] += float64(n.Score)
			}
		}
	}
}

// topicScore is how the feed orders the new videos: every feature weighs as much
// as the share of the liked films that have it.
func topicScore(features [][]int32, films []int32) func([]int32, []float64) {
	return func(liked []int32, total []float64) {
		weights := map[int32]float64{}
		for _, item := range liked {
			for _, feature := range features[item] {
				weights[feature]++
			}
		}
		for _, item := range films {
			for _, feature := range features[item] {
				total[item] += weights[feature]
			}
		}
	}
}

func (c *coldData) nearestNew(from content, limit int) [][]recommendation.Neighbour {
	return nearest(from, c.known, c.new, c.catalog, limit, c.threads)
}

// inCatalog blends the content with common users for the whole catalog.
func (c *coldData) inCatalog(byUsers [][]recommendation.Neighbour, from content, weights []float64) []method {
	var result []method
	popular := recommendation.NewRecentPopular(c.parts.train, c.catalog)
	for _, neighbours := range withUsers(byUsers, from, c.known, c.likes, weights, contentNeighbours, c.threads) {
		result = append(result, recommendation.NewItemBased(neighbours, popular))
	}
	return result
}

func (c *coldData) byUsers() [][]recommendation.Neighbour {
	p := recommendation.DefaultParameters
	p.ContentWeight = 0
	return recommendation.Similar(c.parts.train, c.genres, p, c.threads)
}

// counted counts the new films in the lists.
type counted struct {
	method
	isNew        []bool
	films, lists *atomic.Int64
}

func (m counted) Recommend(query recommendation.Query, k int) []int32 {
	list := m.method.Recommend(query, k)
	found := int64(0)
	for _, item := range list {
		if m.isNew[item] {
			found++
		}
	}
	m.films.Add(found)
	m.lists.Add(min(found, 1))
	return list
}

func (c *coldData) measure(withALS bool, stderr io.Writer) (coldReport, error) {
	result := coldReport{Dataset: c.source, Split: c.parts.stats, New: c.stats}
	for _, v := range c.vectors {
		result.Vectors = append(result.Vectors, v.file)
	}
	start := time.Now()
	progress := func(name string) {
		_, _ = fmt.Fprintf(stderr, "%s: %.0fs, peak memory %d MiB\n", name, time.Since(start).Seconds(), peakMemory())
	}

	known := map[string][]scores{}
	add := func(to *[]coldResult, name string, m method, cases []testCase, baselines []string) error {
		all, users, err := evaluate(m, cases, c.genres, c.threads)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		one := coldResult{Method: name, Parameters: chosenCold[name], Precision: all.Precision, Recall: all.Recall,
			NDCG: all.NDCG, Films: all.RecommendedItems}
		for _, other := range baselines {
			if scores, measured := known[other]; measured {
				d := compare(users, scores, other, cases, c.threads)
				d.SmallHistory = nil
				one.Differences = append(one.Differences, d)
			}
		}
		known[name] = users
		*to = append(*to, one)
		progress(name)
		return nil
	}

	orders := []string{coldRandom, coldTopics, coldGenres, coldWords, coldEmbeddings, coldTextTitleOnly, coldTextWithYear,
		coldGenresAndText, coldTagTopics, coldTags, coldTagsAndText, coldTextWithTags}
	for _, name := range orders {
		score := randomScore
		switch name {
		case coldRandom:
		case coldTopics:
			score = topicScore(c.genres, c.new)
		case coldTagTopics:
			score = topicScore(c.tags, c.new)
		default:
			p := chosenCold[name]
			from, found := c.contentOf(name, p)
			if !found {
				continue
			}
			score = similarScore(c.nearestNew(from, p.Neighbours), p.Neighbours)
		}
		if err := add(&result.Order, name, c.order(score), c.newCases, coldBaselines[name]); err != nil {
			return coldReport{}, err
		}
	}

	clear(known)
	inCatalog := func(name string, m method, baselines ...string) error {
		var films, lists atomic.Int64
		if err := add(&result.Catalog, name, counted{m, c.isNew, &films, &lists}, c.parts.cases, baselines); err != nil {
			return err
		}
		users := float64(len(c.parts.cases))
		places := &newPlaces{PerList: float64(films.Load()) / users, Lists: float64(lists.Load()) / users}
		ofNew, _, err := evaluate(m, c.newCases, c.genres, c.threads)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		places.Recall = ofNew.Recall
		result.Catalog[len(result.Catalog)-1].Places = places
		return nil
	}
	settings := settings{similarity: recommendation.DefaultParameters, als: defaultALS, threads: c.threads,
		progress: func(step int, loss float64) { _, _ = fmt.Fprintf(stderr, "step %d: loss %.0f\n", step, loss) }}
	learned := training{events: c.parts.train, genres: c.genres}
	if err := inCatalog(coldRecent, methods[coldRecent](learned, settings)); err != nil {
		return coldReport{}, err
	}
	if err := inCatalog(coldPlatform, methods[coldPlatform](learned, settings), coldRecent); err != nil {
		return coldReport{}, err
	}
	platform := settings
	platform.similarity = platformParameters
	if err := inCatalog(coldPlatformValues, methods[coldPlatform](learned, platform), coldPlatform); err != nil {
		return coldReport{}, err
	}
	byUsers := c.byUsers()
	for _, name := range catalogContents {
		from, found := c.contentOf(name, chosenCold[name])
		if !found {
			continue
		}
		m := c.inCatalog(byUsers, from, []float64{chosenCold[name].Weight})[0]
		if err := inCatalog(name, m, coldPlatform, coldGenres, coldWords, coldTags); err != nil {
			return coldReport{}, err
		}
	}
	if withALS {
		if err := inCatalog(methodALS, methods[methodALS](learned, settings), coldPlatform); err != nil {
			return coldReport{}, err
		}
	}
	return result, nil
}

// platformParameters are those of the worker, see
// backend/internal/recommendation/updater.go.
var platformParameters = recommendation.Parameters{Neighbours: 30, Shrinkage: 20, ContentWeight: 0.3, UserLimit: 500}

// catalogContents are the contents that are blended with common users.
var catalogContents = []string{coldGenres, coldWords, coldEmbeddings, coldGenresAndText, coldTags, coldTagsAndText}

// tune tries the grid on the validation part. Every method gets the same number
// of neighbours to try. The model is the one whose vectors of titles and genres
// are the best alone; the others only stay in the file.
func (c *coldData) tune(name string, stderr io.Writer) error {
	limits := []int{1, 3, 5, 10, 30, 100, 300, 1000}
	shares := []float64{0.1, 0.3, 0.5, 0.7, 0.9}
	weights := []float64{0.02, 0.05, 0.1, 0.2, 0.4, 0.6}

	var table strings.Builder
	table.WriteString("question\tmethod\tmodel\tneighbours\tshare\tweight\tndcg\n")
	write := func(question, method, model string, p coldParameters, ndcg float64) {
		line := fmt.Sprintf("%s\t%s\t%s\t%d\t%g\t%g\t%.5f\n", question, method, model, p.Neighbours, p.Share, p.Weight, ndcg)
		table.WriteString(line)
		_, _ = io.WriteString(stderr, line)
	}
	// Only the best parameters stay; of equal ones the first.
	best, bestNDCG := map[string]coldParameters{}, map[string]float64{}
	try := func(method, key, model string, from content, share float64) (float64, error) {
		neighbours, top := c.nearestNew(from, limits[len(limits)-1]), 0.0
		for _, limit := range limits {
			ndcg, err := c.ndcg(c.order(similarScore(neighbours, limit)), c.newCases)
			if err != nil {
				return 0, err
			}
			p := coldParameters{Neighbours: limit, Share: share}
			write("order", method, model, p, ndcg)
			top = max(top, ndcg)
			if ndcg > bestNDCG[key] {
				best[key], bestNDCG[key] = p, ndcg
			}
		}
		return top, nil
	}

	for _, one := range []struct {
		name  string
		score func([]int32, []float64)
	}{
		{coldRandom, randomScore}, {coldTopics, topicScore(c.genres, c.new)}, {coldTagTopics, topicScore(c.tags, c.new)},
	} {
		ndcg, err := c.ndcg(c.order(one.score), c.newCases)
		if err != nil {
			return err
		}
		write("order", one.name, "", coldParameters{}, ndcg)
	}
	for _, method := range []string{coldGenres, coldWords, coldTags} {
		from, _ := c.contentOf(method, coldParameters{})
		if _, err := try(method, method, "", from, 0); err != nil {
			return err
		}
	}

	var (
		model string
		top   float64
	)
	for _, v := range c.vectors {
		if v.file.Text != textGenres {
			continue
		}
		ndcg, err := try(coldEmbeddings, v.file.id(), v.file.id(), v.embeddings, 0)
		if err != nil {
			return err
		}
		if ndcg > top {
			model, top = v.file.id(), ndcg
		}
	}
	if model == "" {
		return fmt.Errorf("no vectors of the text %q", textGenres)
	}
	best[coldEmbeddings] = best[model]
	c.vectors = slices.DeleteFunc(c.vectors, func(v vectors32) bool { return v.file.id() != model })
	for _, method := range []string{coldTextTitleOnly, coldTextWithYear, coldTextWithTags} {
		if from, found := c.contentOf(method, coldParameters{}); found {
			if _, err := try(method, method, model, from, 0); err != nil {
				return err
			}
		}
	}
	for _, method := range []string{coldGenresAndText, coldTagsAndText} {
		for _, share := range shares {
			from, _ := c.contentOf(method, coldParameters{Share: share})
			if _, err := try(method, method, model, from, share); err != nil {
				return err
			}
		}
	}

	byUsers := c.byUsers()
	for _, method := range catalogContents {
		p, top, used := best[method], 0.0, model
		if method == coldGenres || method == coldWords || method == coldTags {
			used = ""
		}
		from, _ := c.contentOf(method, p)
		for i, m := range c.inCatalog(byUsers, from, weights) {
			ndcg, err := c.ndcg(m, c.parts.cases)
			if err != nil {
				return err
			}
			tried := coldParameters{Share: p.Share, Weight: weights[i]}
			write("catalog", method, used, tried, ndcg)
			if ndcg > top {
				top, p.Weight = ndcg, weights[i]
			}
		}
		best[method] = p
	}
	for _, method := range slices.Sorted(maps.Keys(best)) {
		_, _ = fmt.Fprintf(stderr, "chosen %s: %+v\n", method, best[method])
	}
	return os.WriteFile(name, []byte(table.String()), 0o644) //nolint:gosec // the result is public
}

func (v vectorFile) id() string { return v.Model + " " + v.Precision }

// ndcg is the mean without an interval, which would take most of the time of a try.
func (c *coldData) ndcg(m method, cases []testCase) (float64, error) {
	users, errs := make([]scores, len(cases)), make([]error, len(cases))
	parallel(len(cases), c.threads, func(i int) {
		list := m.Recommend(cases[i].query, cutoff)
		errs[i] = check(list, cases[i].query.Seen, c.catalog)
		users[i] = score(list, cases[i].relevant)
	})
	return mean(len(users), func(i int) scores { return users[i] }).ndcg, errors.Join(errs...)
}

func printCold(w io.Writer, r coldReport) error {
	table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintf(table, "New films\t%d of %d, %d positives hidden\n", r.New.Films, r.Dataset.Items, r.New.HiddenPositives)
	_, _ = fmt.Fprintf(table, "Users\t%d with a new film in the test, %d without\n", r.New.Users, r.New.UsersWithout)
	row := func(one coldResult) {
		_, _ = fmt.Fprintf(table, "%s\t%.5f\t%.5f\t%.5f\t%.5f-%.5f\t%d", one.Method,
			one.Precision.Mean, one.Recall.Mean, one.NDCG.Mean, one.NDCG.Low, one.NDCG.High, one.Films)
		if one.Places != nil {
			_, _ = fmt.Fprintf(table, "\t%.4f\t%.4f\t%.5f", one.Places.PerList, one.Places.Lists, one.Places.Recall.Mean)
		}
		_, _ = fmt.Fprintln(table)
		for _, d := range one.Differences {
			_, _ = fmt.Fprintf(table, "  - %s\t\t\t%+.5f\t%+.5f to %+.5f\n", d.Baseline, d.NDCG.Mean, d.NDCG.Low, d.NDCG.High)
		}
	}
	_, _ = fmt.Fprintf(table, "\nOnly new films\tPrecision\tRecall\tNDCG\t95%% interval\tFilms\n")
	for _, one := range r.Order {
		row(one)
	}
	_, _ = fmt.Fprintf(table, "\nWhole catalog\tPrecision\tRecall\tNDCG\t95%% interval\tFilms\tNew per list\tLists with new\tRecall of new\n")
	for _, one := range r.Catalog {
		row(one)
	}
	return table.Flush()
}
