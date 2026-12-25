package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
)

// grid are the thresholds of the curve. The model reports nothing below 0.1.
var grid = []float64{0.1, 0.2, 0.3, 0.4, 0.5, 0.6, 0.7, 0.8, 0.9, 0.95, 0.99, 0.995, 0.999, 1}

// maxRejectedClean is the share of good texts that may be hidden without a person.
const maxRejectedClean = 0.01

func report(out string) error {
	all, err := examples()
	if err != nil {
		return err
	}
	rules, err := readRules()
	if err != nil {
		return err
	}
	actions := map[string]string{}
	for _, r := range rules {
		key := r.Value
		if r.Kind != "stop_word" {
			key = r.Kind
		}
		actions[key] = r.Action
	}

	results := map[string][]judged{}
	for _, v := range variants {
		answers, err := readAnswers(resultFile(v.name))
		if err != nil {
			return err
		}
		for _, e := range all {
			a, ok := answers[e.id]
			if !ok {
				return fmt.Errorf("%s has no %s", resultFile(v.name), e.id)
			}
			results[v.name] = append(results[v.name], judged{e, a})
		}
	}
	if err := checkRepeated(results, actions); err != nil {
		return err
	}

	var b strings.Builder
	b.WriteString("# Results\n\nMade by `moderation report`, do not edit. The words are explained in [README.md](../README.md).\n\n")
	writeLabels(&b, all)
	writeVariants(&b, results)
	writeKinds(&b, results)
	writeCurve(&b, results["both"], actions)
	if out == "" {
		out = "results/report.md"
	}
	return os.WriteFile(out, []byte(b.String()), 0o600)
}

// checkRepeated compares the verdicts of the service with the same decision made
// here. The curve is counted, not measured, so the two must never differ.
func checkRepeated(results map[string][]judged, actions map[string]string) error {
	for _, v := range variants {
		reviewAt, rejectAt := 0.5, 0.9
		if v.thresholds != nil {
			reviewAt, rejectAt = v.thresholds[0].ReviewAt, v.thresholds[0].RejectAt
		}
		for _, i := range results[v.name] {
			if got := judge(i.answer, actions, reviewAt, rejectAt); got != i.verdict {
				return fmt.Errorf("%s, %s: the service says %s, the report %s", v.name, i.example.id, i.verdict, got)
			}
		}
	}
	return nil
}

func half(items []judged, tuning bool) []judged {
	return slices.DeleteFunc(slices.Clone(items), func(i judged) bool { return i.tuning != tuning })
}

// source returns the comments of real people or the hard examples.
func source(items []judged, comments bool) []judged {
	return slices.DeleteFunc(slices.Clone(items), func(i judged) bool { return (i.kind == kindComments) != comments })
}

func writeLabels(b *strings.Builder, all []example) {
	hard, confirmed := 0, 0
	for _, e := range all {
		if e.kind == kindComments {
			continue
		}
		hard++
		if e.confirmed {
			confirmed++
		}
	}
	state := "**The labels of the hard examples are a proposal, the numbers may change.**"
	if confirmed == hard {
		state = "All labels are confirmed by a person."
	}
	fmt.Fprintf(b, "Confirmed labels of the hard examples: %d of %d. %s\n", confirmed, hard, state)
}

func writeVariants(b *strings.Builder, results map[string][]judged) {
	b.WriteString("\n## Variants\n\nOnly the second half of the texts, which neither the rules nor the thresholds have seen. " +
		"In brackets is the 95 % interval.\n")
	for _, comments := range []bool{true, false} {
		title := "Hard examples"
		if comments {
			title = "Comments of real people"
		}
		first := count(source(half(results["both"], false), comments))
		fmt.Fprintf(b, "\n### %s: %d violations, %d good texts\n\n", title, first.violations, first.clean)
		b.WriteString("| Variant | Precision | Recall | F1 | Good texts rejected | Good texts stopped | Violations missed | Sent to a moderator |\n" +
			"| --- | --- | --- | --- | --- | --- | --- | --- |\n")
		for _, v := range variants {
			items := source(half(results[v.name], false), comments)
			c := count(items)
			low, high := bootstrapF1(items)
			fmt.Fprintf(b, "| `%s` | %s | %s | %s | %s | %s | %s | %s |\n", v.name,
				share(c.found, c.found+c.falseAlarms), share(c.found, c.violations),
				interval(c.f1(), low, high),
				share(c.rejectedClean, c.clean), share(c.falseAlarms, c.clean),
				share(c.violations-c.found, c.violations), share(c.reviewed, len(items)))
		}
	}
}

func writeKinds(b *strings.Builder, results map[string][]judged) {
	b.WriteString("\n## Kinds of difficulty\n\nAll hard examples, both halves: 20 texts of a kind are too few to divide. " +
		"The rules were made from a half of them, so the columns with rules are a little too good.\n\n" +
		"| Kind | Violations | Missed: `rules` | `model` | `both` | Good texts | Stopped: `rules` | `model` | `both` |\n" +
		"| --- | --- | --- | --- | --- | --- | --- | --- | --- |\n")
	var kinds []string
	for _, i := range results["both"] {
		if i.kind != kindComments && !slices.Contains(kinds, i.kind) {
			kinds = append(kinds, i.kind)
		}
	}
	for _, kind := range kinds {
		of := func(name string) counts {
			return count(slices.DeleteFunc(slices.Clone(results[name]), func(i judged) bool { return i.kind != kind }))
		}
		r, m, both := of("rules"), of("model"), of("both")
		fmt.Fprintf(b, "| %s | %d | %d | %d | %d | %d | %d | %d | %d |\n", kind,
			both.violations, r.violations-r.found, m.violations-m.found, both.violations-both.found,
			both.clean, r.falseAlarms, m.falseAlarms, both.falseAlarms)
	}
}

func rejudge(items []judged, actions map[string]string, reviewAt, rejectAt float64) counts {
	items = slices.Clone(items)
	for i := range items {
		items[i].verdict = judge(items[i].answer, actions, reviewAt, rejectAt)
	}
	return count(items)
}

// never is above every confidence: the model alone rejects nothing.
const never = 2

// choose takes the thresholds from the first half. For review it is the best F1,
// for reject the lowest one that hides at most maxRejectedClean of the good texts.
func choose(tuning []judged, actions map[string]string) (reviewAt, rejectAt float64, err error) {
	best := math.Inf(-1)
	for _, t := range grid {
		if f1 := rejudge(tuning, actions, t, never).f1(); f1 > best {
			best, reviewAt = f1, t
		}
	}
	if math.IsInf(best, -1) {
		return 0, 0, errors.New("the first half has no violations")
	}
	for _, t := range grid {
		if t < reviewAt {
			continue
		}
		c := rejudge(tuning, actions, reviewAt, t)
		if ratio(c.rejectedClean, c.clean) <= maxRejectedClean {
			return reviewAt, t, nil
		}
	}
	return reviewAt, never, nil
}

func writeCurve(b *strings.Builder, items []judged, actions map[string]string) {
	b.WriteString("\n## Thresholds of the model\n\nRules and model, all texts of a half together. " +
		"\"Stopped\", \"missed\" and F1 are for the threshold as `reviewAt`, together with the rules. " +
		"\"Rejected\" is for the threshold as `rejectAt`: good texts that are hidden without a person.\n\n" +
		"| Threshold | First half: good stopped | Violations missed | F1 | Good rejected | Second half: good stopped | Violations missed | F1 | Good rejected |\n" +
		"| --- | --- | --- | --- | --- | --- | --- | --- | --- |\n")
	first, second := half(items, true), half(items, false)
	for _, t := range grid {
		fmt.Fprintf(b, "| %g |", t)
		for _, texts := range [][]judged{first, second} {
			c, hidden := rejudge(texts, actions, t, never), rejudge(texts, actions, t, t)
			fmt.Fprintf(b, " %s | %s | %.3f | %s |", percent(c.falseAlarms, c.clean),
				percent(c.violations-c.found, c.violations), c.f1(), percent(hidden.rejectedClean, hidden.clean))
		}
		b.WriteString("\n")
	}

	reviewAt, rejectAt, err := choose(first, actions)
	if err != nil {
		fmt.Fprintf(b, "\nNo thresholds: %s.\n", err)
		return
	}
	fmt.Fprintf(b, "\nChosen on the first half: review from %s, reject from %s. On the second half:\n\n"+
		"| Thresholds | Good texts rejected | Good texts stopped | Violations missed | Violations rejected | Sent to a moderator |\n"+
		"| --- | --- | --- | --- | --- | --- |\n", limitName(reviewAt), limitName(rejectAt))
	for _, row := range []struct {
		name               string
		reviewAt, rejectAt float64
	}{{"default", 0.5, 0.9}, {"README", 0.5, 1}, {"chosen", reviewAt, rejectAt}} {
		c := rejudge(second, actions, row.reviewAt, row.rejectAt)
		fmt.Fprintf(b, "| %s: %s and %s | %s | %s | %s | %s | %s |\n", row.name, limitName(row.reviewAt), limitName(row.rejectAt),
			share(c.rejectedClean, c.clean), share(c.falseAlarms, c.clean), share(c.violations-c.found, c.violations),
			share(c.rejectedBad, c.violations), share(c.reviewed, len(second)))
	}
}

func limitName(t float64) string {
	if t >= never {
		return "never"
	}
	return fmt.Sprintf("%g", t)
}

func percent(part, whole int) string {
	if whole == 0 {
		return "-"
	}
	return fmt.Sprintf("%.1f %%", 100*ratio(part, whole))
}

func share(part, whole int) string {
	if whole == 0 {
		return "-"
	}
	low, high := wilson(part, whole)
	return interval(ratio(part, whole), low, high)
}

func interval(value, low, high float64) string {
	return fmt.Sprintf("%.2f (%.2f-%.2f)", value, low, high)
}
