package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// images shows how sure the image model is about every file of data/neutral.
// Nothing there is explicit, so each answer from 0.5 is a false alarm. The part
// of a file name before "-" is its group.
func images(s settings) error {
	files, err := filepath.Glob(filepath.Join(s.data, "neutral", "*.jpg"))
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return errors.New("no pictures, run neutral.py first")
	}
	model, err := loadImage(filepath.Join(s.data, "image"), s.precision, s.threads)
	if err != nil {
		return err
	}
	defer func() { _ = model.close() }()

	type tally struct{ files, from10, from50, from90 int }
	groups := map[string]*tally{}
	var order []string
	for _, name := range files {
		file, err := os.ReadFile(name) // #nosec G304 -- the user of the probe gives the path
		if err != nil {
			return err
		}
		margin, err := model.check(file)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		group, _, _ := strings.Cut(filepath.Base(name), "-")
		if groups[group] == nil {
			groups[group] = &tally{}
			order = append(order, group)
		}
		p, g := probability(margin), groups[group]
		g.files++
		for limit, count := range map[float64]*int{0.1: &g.from10, 0.5: &g.from50, 0.9: &g.from90} {
			if p >= limit {
				*count++
			}
		}
		if p >= 0.1 {
			fmt.Printf("%s %.3f\n", filepath.Base(name), p)
		}
	}
	for _, name := range order {
		g := groups[name]
		fmt.Printf("%s %s: %d files, from 0.1: %d, from 0.5: %d, from 0.9: %d\n",
			s.precision, name, g.files, g.from10, g.from50, g.from90)
	}
	return nil
}
