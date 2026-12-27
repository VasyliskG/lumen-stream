package main

import (
	"cmp"
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
)

// video is a line of demo.tsv, a copy of the texts from backend/cmd/demo.
type video struct {
	title, description string
	// features are the category and the tags, all with the same weight, as on
	// the platform.
	features []string
	asked    bool
}

func (v video) text() string { return v.title + ". " + v.description }

func readVideos(name string) ([]video, error) {
	file, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	reader := csv.NewReader(file)
	reader.Comma, reader.LazyQuotes = '\t', true
	rows, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) < 2 || !slices.Equal(rows[0], []string{"asked", "category", "title", "description", "tags"}) {
		return nil, errors.New("wrong columns or no videos")
	}
	var videos []video
	for _, row := range rows[1:] {
		v := video{title: row[2], description: row[3], asked: row[0] == "yes", features: []string{"category:" + row[1]}}
		for tag := range strings.SplitSeq(row[4], "|") {
			v.features = append(v.features, "tag:"+tag)
		}
		videos = append(videos, v)
	}
	return videos, nil
}

func jaccard(a, b []string) float64 {
	common := 0
	for _, feature := range a {
		if slices.Contains(b, feature) {
			common++
		}
	}
	return float64(common) / float64(len(a)+len(b)-common)
}

func dot(a, b []float32) float64 {
	sum := 0.0
	for i := range a {
		sum += float64(a[i]) * float64(b[i])
	}
	return sum
}

// demo prints a table for a look by eye, it is not a metric.
func demo(s settings) error {
	videos, err := readVideos(s.input)
	if err != nil {
		return err
	}
	e, err := load(s)
	if err != nil {
		return err
	}
	defer func() { _ = e.close() }()
	texts := make([]string, len(videos))
	for i, v := range videos {
		texts[i] = v.text()
	}
	vectors, err := e.encodeAll(texts, s.batch, func(int) {})
	if err != nil {
		return err
	}
	fmt.Println("| Video | Category and tags | Embeddings of the title and the description |")
	fmt.Println("| --- | --- | --- |")
	for i, v := range videos {
		if !v.asked {
			continue
		}
		byFeatures := closest(videos, i, func(other int) float64 { return jaccard(v.features, videos[other].features) })
		byText := closest(videos, i, func(other int) float64 { return dot(vectors[i], vectors[other]) })
		fmt.Printf("| %s | %s | %s |\n", v.title, byFeatures, byText)
	}
	return nil
}

// closest lists three videos. Those with nothing in common are left out.
func closest(videos []video, own int, score func(other int) float64) string {
	var others []int
	for i := range videos {
		if i != own && score(i) > 0 {
			others = append(others, i)
		}
	}
	slices.SortStableFunc(others, func(a, b int) int { return cmp.Compare(score(b), score(a)) })
	var names []string
	for _, i := range others[:min(len(others), 3)] {
		names = append(names, fmt.Sprintf("%s (%.2f)", videos[i].title, score(i)))
	}
	if len(names) == 0 {
		return "nothing in common"
	}
	return strings.Join(names, "<br>")
}
