package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/csv"
	"fmt"
	"os"
	"strconv"
	"strings"
)

const (
	allow  = "allow"
	review = "review"
	reject = "reject"
)

// variant is one way to set up the service.
type variant struct {
	name       string
	withRules  bool
	withModel  bool
	thresholds []threshold
}

// recommended are the thresholds from the README of the project.
var variants = []variant{
	{name: "rules", withRules: true},
	{name: "model", withModel: true},
	{name: "both", withRules: true, withModel: true},
	{name: "recommended", withRules: true, withModel: true,
		thresholds: []threshold{{Category: "toxicity", ReviewAt: 0.5, RejectAt: 1}}},
}

func findVariant(name string) (variant, error) {
	for _, v := range variants {
		if v.name == name {
			return v, nil
		}
	}
	return variant{}, fmt.Errorf("unknown variant %q", name)
}

// answer is what the service said about one text.
type answer struct {
	id, verdict string
	// confidence is 0 when the model reported nothing, that is, below 0.1.
	confidence float64
	// rules are the values of the rules that the text breaks.
	rules []string
}

func checkAll(ctx context.Context, c *client, name, out string) error {
	v, err := findVariant(name)
	if err != nil {
		return err
	}
	all, err := examplesWithTexts()
	if err != nil {
		return err
	}
	rules, err := readRules()
	if err != nil {
		return err
	}
	if err := c.configure(ctx, v, rules); err != nil {
		return err
	}

	run := rand.Text()
	answers := make([]answer, 0, len(all))
	for _, e := range all {
		verdict, findings, err := c.check(ctx, run+":"+e.id, []item{{Kind: "text", Label: "comment", Text: e.text}})
		if err != nil {
			return fmt.Errorf("%s: %w", e.id, err)
		}
		answers = append(answers, newAnswer(e.id, verdict, findings))
	}
	if !v.withModel {
		// Without this check a wrong address would silently measure the model.
		for _, a := range answers {
			if a.confidence > 0 {
				return fmt.Errorf("%s: the service at %s has a model, the variant %s needs one without it", a.id, c.url, v.name)
			}
		}
	}
	if out == "" {
		out = resultFile(v.name)
	}
	return writeAnswers(out, answers)
}

func newAnswer(id, verdict string, findings []finding) answer {
	a := answer{id: id, verdict: verdict}
	for _, f := range findings {
		if f.RuleID == nil {
			a.confidence = max(a.confidence, f.Confidence)
			continue
		}
		value := f.Category
		if _, quoted, ok := strings.Cut(f.Explanation, "stop word "); ok {
			if word, err := strconv.Unquote(quoted); err == nil {
				value = word
			}
		}
		a.rules = append(a.rules, value)
	}
	return a
}

func resultFile(name string) string { return "results/" + name + ".csv" }

func writeAnswers(name string, answers []answer) error {
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	_ = w.Write([]string{"id", "verdict", "confidence", "rules"})
	for _, a := range answers {
		_ = w.Write([]string{
			a.id, a.verdict, strconv.FormatFloat(a.confidence, 'f', 6, 64), strings.Join(a.rules, "|"),
		})
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return err
	}
	return os.WriteFile(name, b.Bytes(), 0o600)
}

func readAnswers(name string) (map[string]answer, error) {
	rows, err := readTable(name)
	if err != nil {
		return nil, err
	}
	answers := make(map[string]answer, len(rows))
	for _, row := range rows {
		confidence, err := strconv.ParseFloat(row["confidence"], 64)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		a := answer{id: row["id"], verdict: row["verdict"], confidence: confidence}
		if row["rules"] != "" {
			a.rules = strings.Split(row["rules"], "|")
		}
		answers[a.id] = a
	}
	return answers, nil
}

func printErrors(name string) error {
	all, err := examplesWithTexts()
	if err != nil {
		return err
	}
	answers, err := readAnswers(resultFile(name))
	if err != nil {
		return err
	}
	for _, e := range all {
		a := answers[e.id]
		if !e.tuning && e.violation != (a.verdict != allow) {
			fmt.Printf("%s\t%s\t%s\t%.3f\t%v\t%s\n", e.id, labelName(e.violation), a.verdict, a.confidence, a.rules, e.text)
		}
	}
	return nil
}
