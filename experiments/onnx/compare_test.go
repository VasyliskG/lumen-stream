package main

import (
	"strings"
	"testing"
)

func TestReadLabels(t *testing.T) {
	rows, err := readLabels(strings.NewReader("\ufefftoxic,text\n1,\"так, перший\"\n0,другий\n"))
	if err != nil || len(rows) != 2 || rows[0].Toxic != 1 || rows[0].Text != "так, перший" || rows[1].Toxic != 0 {
		t.Errorf("readLabels() = %+v, %v", rows, err)
	}
	for _, file := range []string{"", "text,toxic\nа,1\n", "toxic,text\n,без мітки\n"} {
		if rows, err := readLabels(strings.NewReader(file)); err == nil {
			t.Errorf("readLabels(%q) = %+v, want an error", file, rows)
		}
	}
}

func TestCount(t *testing.T) {
	rows := []row{{Toxic: 1}, {Toxic: 1}, {Toxic: 0}, {Toxic: 0}}
	margins := []float64{5, 1, 1, -5}
	if got, want := count(rows, margins, 0.5), (confusion{2, 1, 0, 1}); got != want {
		t.Errorf("from 0.5: %+v, want %+v", got, want)
	}
	if got, want := count(rows, margins, 0.9), (confusion{1, 0, 1, 2}); got != want {
		t.Errorf("from 0.9: %+v, want %+v", got, want)
	}
}
