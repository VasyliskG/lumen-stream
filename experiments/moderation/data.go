package main

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

const (
	hardFile   = "hard.csv"
	labelsFile = "../onnx/python/labels.csv"
	// textsFile is made by sample.py. The texts are posts of real people, so the
	// repository has only their hashes.
	textsFile = "data/labelling.csv"
	rulesFile = "rules.json"

	kindComments = "comments"
)

// example is a labelled text. Text is empty when only the hash is known.
type example struct {
	id, kind, text string
	violation      bool
	confirmed      bool
	// tuning marks the half that rules and thresholds may be chosen on.
	tuning bool
}

type rule struct {
	Kind      string `json:"kind"`
	Value     string `json:"value"`
	Action    string `json:"action"`
	IsEnabled bool   `json:"isEnabled"`
}

func readRules() ([]rule, error) {
	data, err := os.ReadFile(rulesFile)
	if err != nil {
		return nil, err
	}
	var rules []rule
	if err := json.Unmarshal(data, &rules); err != nil {
		return nil, fmt.Errorf("%s: %w", rulesFile, err)
	}
	for i := range rules {
		rules[i].IsEnabled = true
	}
	return rules, nil
}

// readTable returns the rows of a CSV file by the names of the columns.
func readTable(name string) ([]map[string]string, error) {
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(data), "\ufeff"))).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("%s is empty", name)
	}
	table := make([]map[string]string, 0, len(rows)-1)
	for _, row := range rows[1:] {
		item := make(map[string]string, len(row))
		for i, value := range row {
			item[rows[0][i]] = value
		}
		table = append(table, item)
	}
	return table, nil
}

// examples returns all labelled texts, always in the same order.
func examples() ([]example, error) {
	comments, err := readTable(labelsFile)
	if err != nil {
		return nil, err
	}
	hard, err := readTable(hardFile)
	if err != nil {
		return nil, err
	}
	all := make([]example, 0, len(comments)+len(hard))
	for _, row := range comments {
		e, err := newComment(row["sha256"], row["toxic"])
		if err != nil {
			return nil, err
		}
		all = append(all, e)
	}
	for _, row := range hard {
		e, err := newHard(row)
		if err != nil {
			return nil, err
		}
		all = append(all, e)
	}
	return all, nil
}

func newComment(hash, toxic string) (example, error) {
	if len(hash) != 16 || toxic != "0" && toxic != "1" {
		return example{}, fmt.Errorf("%s: bad row %q", labelsFile, hash)
	}
	number, err := strconv.ParseUint(hash[:8], 16, 32)
	if err != nil {
		return example{}, err
	}
	return example{
		id: hash, kind: kindComments, violation: toxic == "1", confirmed: true, tuning: number%2 == 0,
	}, nil
}

// newHard takes the confirmed label and, until there is one, the proposed.
func newHard(row map[string]string) (example, error) {
	id, label := row["id"], row["proposed"]
	if row["confirmed"] != "" {
		label = row["confirmed"]
	}
	if label != "violation" && label != "ok" {
		return example{}, fmt.Errorf("%s: %s has the label %q, not violation or ok", hardFile, id, label)
	}
	_, number, _ := strings.Cut(id, "-")
	n, err := strconv.Atoi(number)
	if err != nil {
		return example{}, fmt.Errorf("%s: bad id %q", hardFile, id)
	}
	return example{
		id: id, kind: row["kind"], text: row["text"],
		violation: label == "violation", confirmed: row["confirmed"] != "", tuning: n%2 == 1,
	}, nil
}

// examplesWithTexts adds the downloaded comments.
func examplesWithTexts() ([]example, error) {
	all, err := examples()
	if err != nil {
		return nil, err
	}
	rows, err := readTable(textsFile)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%w; make it with sample.py, see README.md", err)
	}
	if err != nil {
		return nil, err
	}
	texts := make(map[string]string, len(rows))
	for _, row := range rows {
		texts[shortHash(row["text"])] = row["text"]
	}
	for i, e := range all {
		if e.kind == kindComments {
			all[i].text = texts[e.id]
		}
		if all[i].text == "" {
			return nil, fmt.Errorf("no text for %s", e.id)
		}
	}
	return all, nil
}

func shortHash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])[:16]
}

func printTexts() error {
	all, err := examplesWithTexts()
	if err != nil {
		return err
	}
	for _, e := range all {
		if e.tuning {
			fmt.Printf("%s\t%s\t%s\n", e.id, labelName(e.violation), e.text)
		}
	}
	return nil
}

func labelName(violation bool) string {
	if violation {
		return "violation"
	}
	return "ok"
}
