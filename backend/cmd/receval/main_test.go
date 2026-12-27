package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/VasyliskG/lumen-stream/backend/internal/recommendation"
)

const (
	moviesHeader  = "movieId,title,genres\n"
	ratingsHeader = "userId,movieId,rating,timestamp\n"
)

func writeArchive(t *testing.T, movies, ratings string) string {
	return writeFiles(t, map[string]string{"ml-test/movies.csv": movies, "ml-test/ratings.csv": ratings})
}

func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "ml-test.zip")
	file, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	archive := zip.NewWriter(file)
	for entry, text := range files {
		w, err := archive.Create(entry)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, text); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestRunByHand(t *testing.T) {
	// Users 1 and 2 have the test items 60 and 70. Training counts: 10, 20
	// and 30 have three each, 40 has two, 50 has one, others none. User 3 is dropped but counts in training.
	movies := moviesHeader + "10,\"A, the first\",Drama\n70,G,Drama\n20,B,Drama\n30,C,Drama\n40,D,Drama\n50,E,Drama\n60,F,Drama\n80,H,Drama\n"
	ratings := ratingsHeader +
		"1,10,4.0,1\n1,20,4.5,2\n1,30,5.0,3\n1,40,4.0,4\n1,60,4.0,9\n1,80,1.0,5\n" +
		"2,10,4.0,1\n2,20,4.0,2\n2,30,4.0,3\n2,40,4.0,4\n2,50,3.5,5\n2,70,5.0,9\n" +
		"3,10,4.0,1\n3,20,4.0,2\n3,30,4.0,3\n3,50,4.0,4\n3,60,3.5,5\n"

	output := filepath.Join(t.TempDir(), "result.json")
	var table bytes.Buffer
	if err := run([]string{"-data", writeArchive(t, movies, ratings), "-json", output}, &table, io.Discard); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	var got report
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	// User 1 gets 50, 60, 70: the hit is second, NDCG 1/log2(3) = 0.6309298.
	// User 2 gets 60, 70, 80: the same. All of 50, 60, 70, 80 are recommended.
	m := got.Metrics
	if !near(m.Precision.Mean, 0.1) || !near(m.Recall.Mean, 1) || !near(m.NDCG.Mean, 0.6309297536) ||
		m.RecommendedItems != 4 || m.Coverage != 0.5 {
		t.Errorf("metrics = %+v", m)
	}
	if got.Split.EvaluatedUsers != 2 || got.Split.DroppedUsers != 1 || got.Dataset.Items != 8 {
		t.Errorf("split = %+v, dataset = %+v", got.Split, got.Dataset)
	}
	if !strings.Contains(table.String(), "NDCG@10") || !strings.Contains(table.String(), "0.63093") {
		t.Errorf("table:\n%s", table.String())
	}
}

func TestItemBasedByHand(t *testing.T) {
	// Users 1 and 2 liked 10-50, so 50 is similar to what user 5 liked. Film 60
	// has the most positives, but nothing in common.
	movies := moviesHeader + "10,A,Drama\n20,B,Drama\n30,C,Drama\n40,D,Drama\n50,E,Drama\n60,F,Comedy\n70,G,(no genres listed)\n"
	var ratings strings.Builder
	ratings.WriteString(ratingsHeader)
	for user := 1; user <= 2; user++ {
		for film := 10; film <= 50; film += 10 {
			fmt.Fprintf(&ratings, "%d,%d,4.0,1\n", user, film)
		}
		fmt.Fprintf(&ratings, "%d,60,4.0,9\n", user)
	}
	for film := 10; film <= 50; film += 10 {
		fmt.Fprintf(&ratings, "5,%d,4.0,%d\n", film, film)
	}
	for user := 6; user <= 9; user++ {
		fmt.Fprintf(&ratings, "%d,60,4.0,1\n", user)
	}
	data := writeArchive(t, movies, ratings.String())
	ndcg := map[string]float64{}
	for _, name := range []string{"popular", methodItemBased, methodContent} {
		output := filepath.Join(t.TempDir(), "result.json")
		if err := run([]string{"-data", data, "-method", name, "-content", "0.5", "-json", output}, io.Discard, io.Discard); err != nil {
			t.Fatal(err)
		}
		file, err := os.ReadFile(output)
		if err != nil {
			t.Fatal(err)
		}
		var got report
		if err := json.Unmarshal(file, &got); err != nil {
			t.Fatal(err)
		}
		if few := got.Metrics.SmallHistory; few == nil || few.Users != got.Split.EvaluatedUsers || few.NDCG != got.Metrics.NDCG {
			t.Errorf("%s: all users have a small history, got %+v", name, few)
		}
		wantWeight := map[string]float64{methodContent: 0.5}[name]
		if p := got.Parameters.Similarity; (p != nil) != (name != "popular") || p != nil && p.ContentWeight != wantWeight {
			t.Errorf("%s: similarity = %+v", name, p)
		}
		ndcg[name] = got.Metrics.NDCG.Mean
	}
	// User 5 gets 50 first from item-based methods and second from popularity.
	if ndcg[methodItemBased] <= ndcg["popular"] || ndcg[methodContent] != ndcg[methodItemBased] {
		t.Errorf("NDCG = %v", ndcg)
	}
}

func TestResultDoesNotDependOnThreads(t *testing.T) {
	random := rand.New(rand.NewPCG(3, 4))
	var movies, ratings strings.Builder
	movies.WriteString(moviesHeader)
	ratings.WriteString(ratingsHeader)
	for movie := range 200 {
		fmt.Fprintf(&movies, "%d,Film,%s\n", movie, []string{"Drama", "Comedy|Drama", "Action", "(no genres listed)"}[movie%4])
	}
	for user := range 300 {
		for movie := range 200 {
			if random.IntN(movie/10+2) == 0 {
				fmt.Fprintf(&ratings, "%d,%d,%.1f,%d\n", user, movie, float64(random.IntN(10)+1)/2, random.IntN(300)*secondsPerDay)
			}
		}
	}
	data := writeArchive(t, movies.String(), ratings.String())
	for name := range methods {
		baselines := []string{"popular", "popular-recent", methodALS}
		baselines = slices.DeleteFunc(baselines, func(other string) bool { return other == name })
		var first []byte
		for _, threads := range []string{"1", "1", "7"} {
			output := filepath.Join(t.TempDir(), "result.json")
			if err := run([]string{"-data", data, "-method", name, "-baseline", strings.Join(baselines, ","), "-split", splitDate, "-factors", "8",
				"-threads", threads, "-json", output}, io.Discard, io.Discard); err != nil {
				t.Fatal(err)
			}
			result, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			if first == nil {
				first = result
			} else if !bytes.Equal(first, result) {
				t.Errorf("%s with %s threads gives another result:\n%s\n%s", name, threads, first, result)
			}
		}
		var got report
		if err := json.Unmarshal(first, &got); err != nil {
			t.Fatal(err)
		}
		if got.Parameters.Date == "" || (got.Parameters.ALS != nil) != (name == methodALS) ||
			len(got.Differences) != len(baselines) || got.Differences[1].Baseline != baselines[1] || got.Metrics.Diversity <= 0 {
			t.Errorf("%s: result = %s", name, first)
		}
	}
}

func TestRunRefusesWrongInput(t *testing.T) {
	movies := moviesHeader + "1,A,Drama\n2,B,Drama\n"
	for name, test := range map[string]struct{ movies, ratings, want string }{
		"a repeated rating":   {movies, ratingsHeader + "1,1,4,1\n1,1,5,2\n", "line 3: the lines are not ordered"},
		"a user in two parts": {movies, ratingsHeader + "1,1,4,1\n2,1,5,2\n1,2,4,1\n", "line 4: the lines are not ordered"},
		"an unknown movie":    {movies, ratingsHeader + "1,3,4,1\n", "movie 3 is not in movies.csv"},
		"a wrong number":      {movies, ratingsHeader + "1,1,good,1\n", "line 2"},
		"other columns":       {movies, "user,item\n1,1\n", "the columns are"},
		"a repeated movie":    {movies + "1,A,Drama\n", ratingsHeader, "listed twice"},
		"nobody to evaluate":  {movies, ratingsHeader + "1,1,4,1\n", "no user has enough"},
	} {
		err := run([]string{"-data", writeArchive(t, test.movies, test.ratings)}, io.Discard, io.Discard)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: error %v, want %q", name, err, test.want)
		}
	}
	for _, args := range [][]string{{}, {"-method", "magic"}, {"-data", "x", "-threads", "0"}, {"-data", "x", "extra"},
		{"-data", "x", "-neighbours", "0"}, {"-data", "x", "-user-limit", "0"}, {"-data", "x", "-shrinkage", "-1"},
		{"-data", "x", "-content", "1.1"}, {"-data", "x", "-content", "NaN"},
		{"-data", "x", "-factors", "0"}, {"-data", "x", "-steps", "0"}, {"-data", "x", "-regularization", "0"},
		{"-data", "x", "-weight", "NaN"}, {"-data", "x", "-baseline", "magic"}, {"-data", "x", "-baseline", "popular"},
		{"-data", "x", "-baseline", "als,"},
		{"-data", "x", "-split", "magic"}, {"-data", "x", "-split", "date", "-validation"}, {"-data", "missing.zip"}} {
		if err := run(args, io.Discard, io.Discard); err == nil {
			t.Errorf("run(%q) must fail", args)
		}
	}
}

type fixed []int32

func (f fixed) Recommend(recommendation.Query, int) []int32 { return f }

func TestEvaluateRefusesWrongLists(t *testing.T) {
	cases := []testCase{{query: recommendation.Query{Seen: []int32{1}}, relevant: []int32{2}}}
	for name, list := range map[string]fixed{
		"too long":           {2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12},
		"repeated item":      {2, 2},
		"seen item":          {1},
		"not in the catalog": {20},
		"negative item":      {-1},
	} {
		if _, _, err := evaluate(list, cases, make([][]int32, 20), 2); err == nil {
			t.Errorf("%s: the list was accepted", name)
		}
	}
}
