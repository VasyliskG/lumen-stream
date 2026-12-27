package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/VasyliskG/lumen-stream/backend/internal/recommendation"
)

func TestSplitTitle(t *testing.T) {
	for title, want := range map[string][2]string{
		"Toy Story (1995)":                       {"Toy Story", "1995"},
		"American President, The (1995)":         {"The American President", "1995"},
		"Postman, The (Postino, Il) (1994)":      {"The Postman (Postino, Il)", "1994"},
		"Good, the Bad and the Ugly, The (1966)": {"The Good, the Bad and the Ugly", "1966"},
		"Babylon 5":                              {"Babylon 5", ""},
		"2001 (1968) ":                           {"2001", "1968"},
	} {
		if name, year := splitTitle(title); name != want[0] || year != want[1] {
			t.Errorf("splitTitle(%q) = %q, %q", title, name, year)
		}
	}
}

func TestTexts(t *testing.T) {
	films := []description{{title: "Heat", year: "1995", genres: []string{"Action", "Crime"}, tags: []string{"mafia"}}, {title: "A\nB"}}
	for kind, want := range map[string]string{
		textTitle:  "Heat\nA B\n",
		textGenres: "Heat. Action, Crime\nA B\n",
		textYear:   "Heat (1995). Action, Crime\nA B\n",
		textTags:   "Heat. Action, Crime. mafia\nA B\n",
	} {
		if got := string(texts(films, kind)); got != want {
			t.Errorf("%s: %q, want %q", kind, got, want)
		}
	}
}

func TestReadTags(t *testing.T) {
	file := "userId,movieId,tag,timestamp\n1,10,Mafia,1\n2,10,mafia ,2\n1,10,boring,3\n1,10, ,3\n1,20,a,1\n"
	got, err := readTags(strings.NewReader(file), []film{{id: 10}, {id: 20}, {id: 30}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got[0], []string{"mafia", "boring"}) || !slices.Equal(got[1], []string{"a"}) || len(got[2]) != 0 {
		t.Errorf("tags = %q", got)
	}
}

func TestGenresAndWords(t *testing.T) {
	got := genresAndWords([]description{
		{title: "Alien", genres: []string{"Horror"}}, {title: "Alien 3: alien", genres: []string{"Horror"}}, {title: "Horror"},
	})
	// Horror, alien; the same and 3; the word is not the genre.
	want := [][]int32{{0, 1}, {0, 1, 2}, {3}}
	if !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("features = %v, want %v", got, want)
	}
}

func TestContentByHand(t *testing.T) {
	row := make([]float32, 3)
	others := []int32{0, 1, 2}
	genres := sets{{1, 2, 3}, {2, 3, 4}, {}}
	genres.row(0, others, row)
	if !slices.Equal(row, []float32{1, 0.5, 0}) {
		t.Errorf("sets = %v", row)
	}
	e := embeddings{width: 2, data: []float32{1, 0, 0.6, 0.8, -1, 0}}
	e.row(0, others, row)
	if !slices.Equal(row, []float32{1, 0.6, 0}) {
		t.Errorf("embeddings = %v", row)
	}
	blend{genres, e, 0.25}.row(0, others, row)
	if row[0] != 1 || math.Abs(float64(row[1])-0.525) > 1e-6 || row[2] != 0 {
		t.Errorf("blend = %v", row)
	}
}

// With genres as the content the blend must be the similarity of the platform.
func TestWithUsersIsTheFormulaOfThePlatform(t *testing.T) {
	const items = 120
	random := rand.New(rand.NewPCG(5, 6))
	var events []recommendation.Event
	for user := range int32(80) {
		for item := range int32(items) {
			if random.IntN(6) == 0 {
				events = append(events, recommendation.Event{User: user, Item: item, Time: random.Int64N(100)})
			}
		}
	}
	genres, likes := make([][]int32, items), make([]int32, items)
	for i := range genres {
		for genre := range int32(6) {
			if random.IntN(3) == 0 {
				genres[i] = append(genres[i], genre)
			}
		}
	}
	known := make([]int32, items)
	for i := range known {
		known[i] = int32(i)
	}
	for _, event := range events {
		likes[event.Item]++
	}
	p := recommendation.Parameters{Neighbours: items, UserLimit: 500}
	byUsers := recommendation.Similar(events, genres, p, 2)
	p.ContentWeight = 0.3
	want := recommendation.Similar(events, genres, p, 2)
	got := withUsers(byUsers, sets(genres), known, likes, []float64{0.9, 0.3}, items, 3)[1]
	for item := range want {
		if len(got[item]) != len(want[item]) {
			t.Fatalf("item %d has %d neighbours, want %d", item, len(got[item]), len(want[item]))
		}
		scoreOf := map[int32]float32{}
		for _, n := range got[item] {
			scoreOf[n.Item] = n.Score
		}
		for _, n := range want[item] {
			if math.Abs(float64(scoreOf[n.Item]-n.Score)) > 1e-6 {
				t.Fatalf("item %d, neighbour %d: %v, want %v", item, n.Item, scoreOf[n.Item], n.Score)
			}
		}
	}
}

func TestNearestKeepsTheBest(t *testing.T) {
	random := rand.New(rand.NewPCG(9, 9))
	const items, width = 300, 4
	e := embeddings{width: width, data: make([]float32, items*width)}
	for i := range e.data {
		e.data[i] = random.Float32() - 0.5
	}
	e.center()
	others := make([]int32, 0, items)
	for i := range int32(items) {
		others = append(others, i)
	}
	long := nearest(e, others[:20], others, items, items, 2)
	short := nearest(e, others[:20], others, items, 7, 2)
	for item := range 20 {
		if !slices.Equal(short[item], long[item][:7]) {
			t.Fatalf("item %d: %v is not the start of %v", item, short[item], long[item][:7])
		}
		for _, n := range long[item] {
			if int(n.Item) == item || n.Score <= 0 {
				t.Fatalf("item %d has the neighbour %+v", item, n)
			}
		}
	}
	if long[20] != nil {
		t.Error("an item that was not asked for has neighbours")
	}
}

func TestNewOrder(t *testing.T) {
	genres := [][]int32{{1}, {1, 2}, {3}, {1, 2}, {}}
	films := []int32{1, 2, 3, 4}
	c := &coldData{new: films, catalog: len(genres)}
	query := recommendation.Query{Now: 5, Seen: []int32{0, 3}, Liked: []int32{0}}
	got := c.order(topicScore(genres, films)).Recommend(query, 10)
	if len(got) != 3 || got[0] != 1 || slices.Contains(got, 3) {
		t.Errorf("topics = %v, want 1 first and no seen film 3", got)
	}
	// Equal films have another order for another viewer.
	first := map[int32]bool{}
	for now := range int64(100) {
		first[c.order(randomScore).Recommend(recommendation.Query{Now: now}, 1)[0]] = true
	}
	if len(first) != len(films) {
		t.Errorf("only %v are ever first", first)
	}
}

// The likes of new films must not reach the methods in any way.
func TestSplitHidesNewFilms(t *testing.T) {
	var ratings []rating
	for item := range int32(10) {
		ratings = append(ratings, rating{item: item, time: int64(item), positive: true})
	}
	isNew := make([]bool, 10)
	isNew[2], isNew[9] = true, true
	s := &split{newFilms: isNew}
	s.add(1, ratings)
	for _, event := range s.train {
		if isNew[event.Item] {
			t.Errorf("a like of the new film %d is in the training", event.Item)
		}
	}
	got := s.cases[0]
	if slices.Contains(got.query.Liked, 2) || !slices.Contains(got.query.Seen, 2) {
		t.Errorf("query = %+v", got.query)
	}
	// The boundary is the same as without new films.
	if !slices.Equal(got.relevant, []int32{8, 9}) || s.stats.NewPositive != 1 {
		t.Errorf("relevant = %v, stats = %+v", got.relevant, s.stats)
	}
}

// writeVectors makes vectors in which films with the same first genre are close.
func writeVectors(t *testing.T, films []description, kind string) string {
	t.Helper()
	sum := sha256.Sum256(texts(films, kind))
	header, err := json.Marshal(vectorFile{Model: "test", Precision: "float32", TextsSHA256: hex.EncodeToString(sum[:]), Rows: len(films), Width: 5})
	if err != nil {
		t.Fatal(err)
	}
	var file bytes.Buffer
	file.Write(append(header, '\n'))
	random := rand.New(rand.NewPCG(1, 1))
	for _, film := range films {
		row := []float32{0, 0, 0, random.Float32() / 4, 1}
		if len(film.genres) > 0 {
			row[len(film.genres[0])%3] = 1
		}
		if err := binary.Write(&file, binary.LittleEndian, row); err != nil {
			t.Fatal(err)
		}
	}
	name := filepath.Join(t.TempDir(), kind+".vec")
	if err := os.WriteFile(name, file.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestCold(t *testing.T) {
	random := rand.New(rand.NewPCG(3, 4))
	var movies, ratings, tags strings.Builder
	movies.WriteString(moviesHeader)
	ratings.WriteString(ratingsHeader)
	tags.WriteString("userId,movieId,tag,timestamp\n")
	names := []string{"Drama", "Comedy", "Action"}
	// Every user likes one genre.
	for movie := range 300 {
		fmt.Fprintf(&movies, "%d,\"Film %d, The (1999)\",%s\n", movie, movie, names[movie%3])
		fmt.Fprintf(&tags, "1,%d,tag%d,1\n", movie, movie%3)
	}
	for user := range 200 {
		for movie := range 300 {
			if movie%3 == user%3 && random.IntN(3) == 0 {
				fmt.Fprintf(&ratings, "%d,%d,5.0,%d\n", user, movie, random.IntN(300)*secondsPerDay)
			}
		}
	}
	data := writeFiles(t, map[string]string{"ml-test/movies.csv": movies.String(), "ml-test/ratings.csv": ratings.String(),
		"ml-test/tags.csv": tags.String()})
	files, err := openArchive(data)
	if err != nil {
		t.Fatal(err)
	}
	catalog, genres, err := files.readFilms()
	if err != nil {
		t.Fatal(err)
	}
	films, err := files.describe(catalog, genres)
	if err != nil {
		t.Fatal(err)
	}
	if err := files.Close(); err != nil {
		t.Fatal(err)
	}
	vectors := writeVectors(t, films, textGenres) + "," + writeVectors(t, films, textTags)

	var first []byte
	for _, threads := range []string{"1", "5"} {
		output := filepath.Join(t.TempDir(), "cold.json")
		if err := run([]string{"cold", "-data", data, "-vectors", vectors, "-threads", threads, "-json", output}, io.Discard, io.Discard); err != nil {
			t.Fatal(err)
		}
		result, err := os.ReadFile(output)
		if err != nil {
			t.Fatal(err)
		}
		if first == nil {
			first = result
		} else if !bytes.Equal(first, result) {
			t.Error("the number of threads changes the result")
		}
	}
	var got coldReport
	if err := json.Unmarshal(first, &got); err != nil {
		t.Fatal(err)
	}
	if got.New.Films < 15 || got.New.Films > 50 || got.New.Users+got.New.UsersWithout != got.Split.EvaluatedUsers || got.New.HiddenPositives == 0 {
		t.Errorf("new = %+v", got.New)
	}
	ndcg := map[string]float64{}
	for _, one := range got.Order {
		ndcg[one.Method] = one.NDCG.Mean
	}
	if len(ndcg) != 10 {
		t.Errorf("methods = %v", ndcg)
	}
	for _, name := range []string{coldTopics, coldGenres, coldEmbeddings, coldTags, coldGenresAndText} {
		if ndcg[name] < 1.5*ndcg[coldRandom] {
			t.Errorf("%s has NDCG %v, by chance it is %v", name, ndcg[name], ndcg[coldRandom])
		}
	}
	for _, one := range got.Catalog {
		if one.Method == coldRecent && one.Places.PerList != 0 {
			t.Errorf("popularity recommends new films: %+v", one.Places)
		}
	}

	tuning := filepath.Join(t.TempDir(), "tuning.tsv")
	if err := run([]string{"cold", "-data", data, "-vectors", vectors, "-tune", tuning}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	table, err := os.ReadFile(tuning)
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Count(string(table), "\n"); lines < 80 {
		t.Errorf("%d lines in the table of tries", lines)
	}

	// Vectors of other texts must not be used.
	films[7].title = "Other"
	if err := run([]string{"cold", "-data", data, "-vectors", writeVectors(t, films, textGenres)}, io.Discard, io.Discard); err == nil ||
		!strings.Contains(err.Error(), "other texts") {
		t.Errorf("error = %v", err)
	}
}

func TestTestAndValidationHaveDifferentNewFilms(t *testing.T) {
	counts := [newShare]int{}
	for item := range int32(100000) {
		counts[mix(randomSeed, item)%newShare]++
	}
	if newInTest == newInValidation {
		t.Error("the same films are new in both")
	}
	for _, group := range []int{newInTest, newInValidation} {
		if counts[group] < 9500 || counts[group] > 10500 {
			t.Errorf("group %d has %d films of 100000", group, counts[group])
		}
	}
}

func TestColdRefusesWrongFlags(t *testing.T) {
	for _, args := range [][]string{{"cold"}, {"cold", "-data", "x"}, {"cold", "-data", "x", "-vectors", "y", "-threads", "0"},
		{"cold", "-data", "x", "-vectors", "y", "-tune", "z", "-als"}, {"cold", "-data", "missing.zip", "-vectors", "y"},
		{"texts"}, {"texts", "-data", "x", "-out", "y", "-kind", "magic"}, {"texts", "-data", "missing.zip", "-out", "y"}} {
		if err := run(args, io.Discard, io.Discard); err == nil {
			t.Errorf("run(%q) must fail", args)
		}
	}
}
