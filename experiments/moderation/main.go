// Command moderation measures the moderation service as a whole through its API.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
)

const usage = `usage: moderation <command>
  texts    print the first half of the labelled texts, the only one that rules may use
  check    send all texts to the service and write the verdicts
  report   count the metrics from the verdicts
  errors   print the texts of the second half with a wrong verdict
  latency  measure the time of requests
  audio    send the recordings of experiments/speech and count the answers`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	url := flags.String("url", "http://localhost:8098", "address of the service")
	name := flags.String("variant", "both", "rules, model, both or recommended")
	out := flags.String("out", "", "file for the result")
	data := flags.String("data", "../speech/data", "audio: directory with the recordings")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	switch args[0] {
	case "texts":
		return printTexts()
	case "check":
		return checkAll(ctx, newClient(*url, os.Getenv("MODERATION_API_KEY")), *name, *out)
	case "report":
		return report(*out)
	case "errors":
		return printErrors(*name)
	case "audio":
		return checkSound(ctx, newClient(*url, os.Getenv("MODERATION_API_KEY")), *data)
	case "latency":
		return latency(ctx, newClient(*url, os.Getenv("MODERATION_API_KEY")), *out)
	}
	return errors.New(usage)
}
