// Command receval measures a recommendation method on a MovieLens archive.
// "receval texts" and "receval cold" are about films without likes.
// The protocol is described in experiments/recommendations/README.md.
package main

import (
	"encoding/json"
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
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/VasyliskG/lumen-stream/backend/internal/recommendation"
)

// report is the JSON result. It has no times or thread counts: two runs on the
// same data must give the same file.
type report struct {
	Method     string     `json:"method"`
	Dataset    dataset    `json:"dataset"`
	Parameters parameters `json:"parameters"`
	Split      splitStats `json:"split"`
	Metrics    metrics    `json:"metrics"`
	// Differences are this method minus every baseline.
	Differences []difference `json:"differences,omitempty"`
}

type dataset struct {
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
	Items  int    `json:"catalogItems"`
}

type parameters struct {
	K             int     `json:"k"`
	PositiveFrom  float64 `json:"positiveFrom"`
	TestShare     float64 `json:"testShare"`
	MinPositives  int     `json:"minPositives"`
	Resamples     int     `json:"bootstrapResamples"`
	BootstrapSeed int     `json:"bootstrapSeed"`
	// Validation tells that the numbers are not about the test.
	Validation bool `json:"validation,omitempty"`
	// Date is the common boundary of all users, if there is one.
	Date       string                     `json:"date,omitempty"`
	Similarity *recommendation.Parameters `json:"similarity,omitempty"`
	ALS        *alsParameters             `json:"als,omitempty"`
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, "receval:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	if len(args) > 0 {
		switch args[0] {
		case "texts":
			return runTexts(args[1:], stderr)
		case "cold":
			return runCold(args[1:], stdout, stderr)
		}
	}
	names := strings.Join(slices.Sorted(maps.Keys(methods)), ", ")
	flags := flag.NewFlagSet("receval", flag.ContinueOnError)
	flags.SetOutput(stderr)
	data := flags.String("data", "", "MovieLens archive, for example ml-32m.zip")
	name := flags.String("method", "popular", "one of: "+names)
	output := flags.String("json", "", "file for the result in JSON (optional)")
	threads := flags.Int("threads", runtime.GOMAXPROCS(0), "number of threads; it does not change the result")
	validation := flags.Bool("validation", false, "hide the test and measure on the last fifth of the rest; for choosing parameters")
	baseline := flags.String("baseline", "", "methods to compare with on the same users, separated by commas (optional)")
	boundary := flags.String("split", splitUser, splitUser+": every user has an own boundary; "+splitDate+": one date for all")
	similarity := recommendation.DefaultParameters
	flags.IntVar(&similarity.Neighbours, "neighbours", similarity.Neighbours, "similar items per item, for item-based methods")
	flags.Float64Var(&similarity.Shrinkage, "shrinkage", similarity.Shrinkage, "correction for few common users, for item-based methods")
	flags.Float64Var(&similarity.ContentWeight, "content", similarity.ContentWeight, "weight of genres from 0 to 1, for "+methodContent)
	flags.IntVar(&similarity.UserLimit, "user-limit", similarity.UserLimit, "latest positives of one user that count, for item-based methods")
	factors := defaultALS
	flags.IntVar(&factors.Factors, "factors", factors.Factors, "length of a vector, for "+methodALS)
	flags.Float64Var(&factors.Regularization, "regularization", factors.Regularization, "penalty for long vectors, for "+methodALS)
	flags.Float64Var(&factors.Weight, "weight", factors.Weight, "additional weight of a positive interaction, for "+methodALS)
	flags.IntVar(&factors.Steps, "steps", factors.Steps, "steps of the training, for "+methodALS)
	if err := flags.Parse(args); err != nil {
		return err
	}
	build, known := methods[*name]
	var baselines []string
	if *baseline != "" {
		baselines = strings.Split(*baseline, ",")
	}
	wrongBaseline := func(other string) bool { return methods[other] == nil || other == *name }
	switch {
	case flags.NArg() > 0:
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	case !known:
		return fmt.Errorf("unknown method %q, want one of: %s", *name, names)
	case slices.ContainsFunc(baselines, wrongBaseline):
		return fmt.Errorf("-baseline %q must have only other methods of: %s", *baseline, names)
	case *boundary != splitUser && *boundary != splitDate:
		return fmt.Errorf("unknown split %q", *boundary)
	case *boundary == splitDate && *validation:
		return errors.New("nothing is chosen on the split by date, so it has no -validation")
	case *data == "":
		return errors.New("-data is not set")
	case *threads < 1:
		return errors.New("-threads must be at least 1")
	case similarity.Neighbours < 1 || similarity.UserLimit < 1:
		return errors.New("-neighbours and -user-limit must be at least 1")
	case !(similarity.Shrinkage >= 0) || !(similarity.ContentWeight >= 0 && similarity.ContentWeight <= 1):
		return errors.New("-shrinkage must not be negative, -content must be from 0 to 1")
	case factors.Factors < 1 || factors.Steps < 1:
		return errors.New("-factors and -steps must be at least 1")
	case !(factors.Regularization > 0) || !(factors.Weight >= 0):
		return errors.New("-regularization must be positive, -weight must not be negative")
	}

	start := time.Now()
	source, genres, parts, err := load(*data, *validation, *boundary == splitDate)
	if err != nil {
		return fmt.Errorf("%s: %w", *data, err)
	}
	loaded := time.Now()
	learned := training{events: parts.train, genres: genres}
	options := settings{similarity: similarity, als: factors, threads: *threads, progress: func(step int, loss float64) {
		_, _ = fmt.Fprintf(stderr, "step %d: loss %.0f, %.1fs\n", step, loss, time.Since(loaded).Seconds())
	}}
	m := build(learned, options)
	built := time.Now()
	measured, users, err := evaluate(m, parts.cases, genres, *threads)
	if err != nil {
		return fmt.Errorf("%s: %w", *name, err)
	}
	chosen := parameters{
		K: cutoff, PositiveFrom: positiveFrom, TestShare: 1.0 / testShare, MinPositives: minPositives,
		Resamples: resamples, BootstrapSeed: bootstrapSeed, Validation: *validation,
	}
	if parts.date != 0 {
		chosen.Date = time.Unix(parts.date, 0).UTC().Format(time.DateOnly)
	}
	switch *name {
	case methodItemBased:
		similarity.ContentWeight = 0
		chosen.Similarity = &similarity
	case methodContent:
		chosen.Similarity = &similarity
	case methodALS:
		chosen.ALS = &factors
	}
	result := report{
		Method:     *name,
		Dataset:    source,
		Parameters: chosen,
		Split:      parts.stats,
		Metrics:    measured,
	}
	_, _ = fmt.Fprintf(stderr, "read and split %.1fs, build %.1fs, evaluate %.1fs, total %.1fs, peak memory %d MiB\n",
		loaded.Sub(start).Seconds(), built.Sub(loaded).Seconds(), time.Since(built).Seconds(),
		time.Since(start).Seconds(), peakMemory())
	median, slow := answerTimes(m, parts.cases)
	_, _ = fmt.Fprintf(stderr, "one answer: median %.3f ms, 99 %% within %.3f ms\n",
		float64(median.Microseconds())/1000, float64(slow.Microseconds())/1000)

	// The baselines come after the measurement of memory and time.
	for _, other := range baselines {
		_, others, err := evaluate(methods[other](learned, options), parts.cases, genres, *threads)
		if err != nil {
			return fmt.Errorf("%s: %w", other, err)
		}
		result.Differences = append(result.Differences, compare(users, others, other, parts.cases, *threads))
	}

	if *output != "" {
		if err := writeJSON(*output, result); err != nil {
			return err
		}
	}
	return printTable(stdout, result)
}

// Values of -split.
const (
	splitUser = "user"
	splitDate = "date"
)

func load(name string, validation, byDate bool) (dataset, [][]int32, *split, error) {
	sum, err := checksum(name)
	if err != nil {
		return dataset{}, nil, nil, err
	}
	files, err := openArchive(name)
	if err != nil {
		return dataset{}, nil, nil, err
	}
	defer func() { _ = files.Close() }()
	catalog, _, err := files.readFilms()
	if err != nil {
		return dataset{}, nil, nil, err
	}
	parts := &split{validation: validation}
	if byDate {
		days := dayCounter{}
		if err := files.readRatings(catalog, days.add); err != nil {
			return dataset{}, nil, nil, err
		}
		parts.date = days.date()
	}
	if err := files.readRatings(catalog, parts.add); err != nil {
		return dataset{}, nil, nil, err
	}
	genres := make([][]int32, len(catalog))
	for i, f := range catalog {
		genres[i] = f.genres
	}
	return dataset{File: filepath.Base(name), SHA256: sum, Items: len(catalog)}, genres, parts, nil
}

func writeJSON(name string, result any) error {
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(name, append(data, '\n'), 0o644) //nolint:gosec // the result is public
}

func printTable(w io.Writer, r report) error {
	table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintf(table, "Method\t%s\n", r.Method)
	_, _ = fmt.Fprintf(table, "Dataset\t%s, %d items\n", r.Dataset.File, r.Dataset.Items)
	_, _ = fmt.Fprintf(table, "Users\t%d evaluated, %d dropped\n", r.Split.EvaluatedUsers, r.Split.DroppedUsers)
	_, _ = fmt.Fprintf(table, "Positives\t%d train, %d test\n\n", r.Split.TrainPositive, r.Split.TestPositive)
	_, _ = fmt.Fprintf(table, "Metric\tMean\t95%% interval\n")
	for _, row := range []struct {
		name  string
		value interval
	}{
		{"Precision", r.Metrics.Precision}, {"Recall", r.Metrics.Recall}, {"NDCG", r.Metrics.NDCG},
	} {
		_, _ = fmt.Fprintf(table, "%s@%d\t%.5f\t%.5f-%.5f\n",
			row.name, cutoff, row.value.Mean, row.value.Low, row.value.High)
	}
	_, _ = fmt.Fprintf(table, "Coverage\t%.5f\t%d items\n", r.Metrics.Coverage, r.Metrics.RecommendedItems)
	_, _ = fmt.Fprintf(table, "Diversity\t%.5f\n", r.Metrics.Diversity)
	if few := r.Metrics.SmallHistory; few != nil {
		_, _ = fmt.Fprintf(table, "\nAt most %d known positives\t%d users\n", few.MaxPositives, few.Users)
		_, _ = fmt.Fprintf(table, "Precision@%d\t%.5f\nRecall@%d\t%.5f\nNDCG@%d\t%.5f\n",
			cutoff, few.Precision.Mean, cutoff, few.Recall.Mean, cutoff, few.NDCG.Mean)
	}
	for _, d := range r.Differences {
		_, _ = fmt.Fprintf(table, "\nMinus %s\tMean\t95%% interval\n", d.Baseline)
		_, _ = fmt.Fprintf(table, "NDCG@%d\t%+.5f\t%+.5f to %+.5f\n", cutoff, d.NDCG.Mean, d.NDCG.Low, d.NDCG.High)
	}
	return table.Flush()
}

// peakMemory returns the largest resident size of the process in MiB. Linux
// counts it in KiB.
func peakMemory() int64 {
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		return 0
	}
	return usage.Maxrss / 1024
}
