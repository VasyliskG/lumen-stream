package subtitle

import (
	"fmt"
	"strings"
)

var escaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// webVTT renders the lines in the format that browsers read.
func webVTT(lines []Line) string {
	var b strings.Builder
	b.WriteString("WEBVTT\n")
	for _, l := range lines {
		fmt.Fprintf(&b, "\n%s --> %s\n%s\n", timestamp(l.StartMs), timestamp(l.EndMs),
			escaper.Replace(strings.Join(rows(l.Text), "\n")))
	}
	return b.String()
}

func timestamp(ms int32) string {
	return fmt.Sprintf("%02d:%02d:%02d.%03d", ms/3_600_000, ms/60_000%60, ms/1000%60, ms%1000)
}
