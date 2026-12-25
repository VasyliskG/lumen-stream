package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

// workload is one kind of request and how many of them are sent.
type workload struct {
	name     string
	parallel []int
	requests int
	// items returns the content of the request number n.
	items func(n int) []item
}

// The service sees 4600 characters as in the README of the project.
const descriptionRunes = 4600

func workloads() ([]workload, error) {
	all, err := examples()
	if err != nil {
		return nil, err
	}
	var comments []string
	for _, e := range all {
		if e.kind != kindComments {
			comments = append(comments, e.text)
		}
	}
	frames := make([]item, 20)
	for i := range frames {
		data, err := frame(i)
		if err != nil {
			return nil, err
		}
		frames[i] = item{Kind: "image", Label: "frame", Data: data}
	}
	text := func(label, text string) item { return item{Kind: "text", Label: label, Text: text} }
	return []workload{
		{"comment", []int{1, 4, 8}, 400, func(n int) []item {
			return []item{text("comment", comments[n%len(comments)])}
		}},
		{"description, 4600 characters", []int{1, 4}, 100, func(n int) []item {
			return []item{text("description", description(n, descriptionRunes))}
		}},
		{"video, 20 frames", []int{1, 4}, 100, func(int) []item { return frames }},
		// The platform takes at most 12 frames and adds the texts.
		{"video of the platform, 12 frames and 3 texts", []int{1, 4}, 100, func(n int) []item {
			return append([]item{
				text("title", "Подорож Карпатами: три дні з наметом"),
				text("description", description(n, 500)),
				text("tags", "карпати, подорожі, намет"),
			}, frames[:12]...)
		}},
	}, nil
}

// description is a calm text. Different numbers start from different sentences.
func description(n, runes int) string {
	sentences := []string{
		"У цьому відео ми йдемо маршрутом від села до полонини.",
		"Показую, що взяти з собою, скільки води потрібно і де ночувати.",
		"На сьомій хвилині видно, як змінюється погода біля вершини.",
		"Карту маршруту і список речей залишив у закріпленому коментарі.",
		"Дякую всім, хто поділився порадами після минулого випуску!",
		"Наступного разу спробуємо пройти той самий шлях узимку.",
		"Музика в ролику має вільну ліцензію, автор указаний у титрах.",
	}
	var b strings.Builder
	for length := 0; length < runes; n++ {
		sentence := sentences[n%len(sentences)] + " "
		b.WriteString(sentence)
		length += utf8.RuneCountInString(sentence)
	}
	return strings.TrimSpace(string([]rune(b.String())[:runes]))
}

// frame draws a 1280x720 picture. The time depends on the size, not on what is there.
func frame(n int) ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	for y := range 720 {
		for x := range 1280 {
			img.SetRGBA(x, y, color.RGBA{
				uint8((x/5 + n*10) % 256), uint8((y/3 + n*7) % 256), uint8((x ^ y) % 256), 255, // #nosec G115
			})
		}
	}
	var b bytes.Buffer
	err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 85})
	return b.Bytes(), err
}

func latency(ctx context.Context, c *client, out string) error {
	loads, err := workloads()
	if err != nil {
		return err
	}
	rules, err := readRules()
	if err != nil {
		return err
	}
	both, err := findVariant("both")
	if err != nil {
		return err
	}
	if err := c.configure(ctx, both, rules); err != nil {
		return err
	}

	var b strings.Builder
	b.WriteString("# Latency\n\nMade by `moderation latency`, do not edit. Rules and both models, time in milliseconds from the start of the request to the end of the answer.\n\n" +
		"| Request | At the same time | Requests | p50 | p95 | p99 | Longest | Requests per second |\n" +
		"| --- | --- | --- | --- | --- | --- | --- | --- |\n")
	run := rand.Text()
	for i, load := range loads {
		// The first requests open connections and fill caches.
		for n := range 5 {
			if _, _, err := c.check(ctx, fmt.Sprintf("%s:%d:warm:%d", run, i, n), load.items(n)); err != nil {
				return err
			}
		}
		for _, parallel := range load.parallel {
			times, total, err := measure(load.requests, parallel, func(n int) error {
				_, _, err := c.check(ctx, fmt.Sprintf("%s:%d:%d:%d", run, i, parallel, n), load.items(n))
				return err
			})
			if err != nil {
				return fmt.Errorf("%s: %w", load.name, err)
			}
			row := fmt.Sprintf("| %s | %d | %d | %.0f | %.0f | %.0f | %.0f | %.1f |\n", load.name, parallel, load.requests,
				percentile(times, 50), percentile(times, 95), percentile(times, 99), times[len(times)-1],
				float64(load.requests)/total.Seconds())
			fmt.Print(row)
			b.WriteString(row)
		}
	}
	if out == "" {
		out = "results/latency.md"
	}
	return os.WriteFile(out, []byte(b.String()), 0o600)
}

// measure sends requests so that always the same number of them is on the way. It
// returns the sorted times in milliseconds.
func measure(requests, parallel int, send func(n int) error) ([]float64, time.Duration, error) {
	times, failures := make([]float64, requests), make([]error, requests)
	var next atomic.Int64
	var group sync.WaitGroup
	start := time.Now()
	for range parallel {
		group.Go(func() {
			for {
				n := int(next.Add(1)) - 1
				if n >= requests {
					return
				}
				begin := time.Now()
				failures[n] = send(n)
				times[n] = float64(time.Since(begin).Microseconds()) / 1000
			}
		})
	}
	group.Wait()
	total := time.Since(start)
	slices.Sort(times)
	return times, total, errors.Join(failures...)
}
