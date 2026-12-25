// Package analysis runs content through all analyzers that understand it.
package analysis

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"time"
	"unicode/utf8"
)

// ErrFailed means that at least one analyzer gave no answer, so nothing can be
// said about the content.
var ErrFailed = errors.New("content analysis failed")

// ErrUnreadable is returned by an analyzer for a broken item. The other items do
// not suffer: this one gets a finding with the category CategoryUnchecked.
var ErrUnreadable = errors.New("the content cannot be read")

// CategoryUnchecked marks an item that nobody looked at, so a moderator has to.
const CategoryUnchecked = "unchecked"

const maxCategoryLen = 50

// Kind is a type of content.
type Kind string

// Types of content that clients can send.
const (
	KindText  Kind = "text"
	KindImage Kind = "image"
)

// Item is one text or one image.
type Item struct {
	Kind  Kind
	Label string
	Text  string
	// Image is the content of a JPEG, PNG or WebP file.
	Image []byte
}

// Finding is a problem that an analyzer sees in an item.
type Finding struct {
	Category string
	// Confidence is between 0 and 1.
	Confidence  float32
	Explanation string
}

// Analyzer looks for problems in one item at a time. It is called from several
// goroutines and must return when ctx is done.
type Analyzer interface {
	Name() string
	Kinds() []Kind
	Analyze(ctx context.Context, item Item) ([]Finding, error)
}

// Result is a finding together with its origin.
type Result struct {
	Finding
	Position int
	Analyzer string
}

// Dispatcher passes content to the analyzers.
type Dispatcher struct {
	analyzers []Analyzer
	timeout   time.Duration
	// slots bounds the parallel work of all requests together. Every analyzer has
	// its own, otherwise the frames of a few videos would keep all texts waiting.
	slots []chan struct{}
}

// NewDispatcher returns a dispatcher that gives all analyzers together the
// timeout for the items of one call.
func NewDispatcher(timeout time.Duration, analyzers ...Analyzer) *Dispatcher {
	d := &Dispatcher{analyzers: analyzers, timeout: timeout}
	for range analyzers {
		d.slots = append(d.slots, make(chan struct{}, runtime.GOMAXPROCS(0)))
	}
	return d
}

// Covers reports whether any analyzer understands the kind.
func (d *Dispatcher) Covers(kind Kind) bool {
	return slices.ContainsFunc(d.analyzers, func(a Analyzer) bool { return slices.Contains(a.Kinds(), kind) })
}

type answer struct {
	order   int
	results []Result
	err     error
}

// Analyze returns the findings in the order of the items. If any analyzer fails
// or is late, the error is ErrFailed and there are no findings.
func (d *Dispatcher) Analyze(ctx context.Context, items []Item) ([]Result, error) {
	ctx, cancel := context.WithTimeout(ctx, d.timeout)
	defer cancel()

	// The buffer lets a late analyzer finish when nobody waits for it any more.
	answers := make(chan answer, len(items)*len(d.analyzers))
	started := 0
	for position, item := range items {
		for i, analyzer := range d.analyzers {
			if !slices.Contains(analyzer.Kinds(), item.Kind) {
				continue
			}
			order := started
			started++
			go func() {
				results, err := d.run(ctx, d.slots[i], analyzer, position, item)
				answers <- answer{order, results, err}
			}()
		}
	}

	all := make([]answer, 0, started)
	for range started {
		select {
		case a := <-answers:
			if a.err != nil {
				return nil, fmt.Errorf("%w: %w", ErrFailed, a.err)
			}
			all = append(all, a)
		case <-ctx.Done():
			return nil, fmt.Errorf("%w: %w", ErrFailed, ctx.Err())
		}
	}
	slices.SortFunc(all, func(a, b answer) int { return cmp.Compare(a.order, b.order) })
	var results []Result
	for _, a := range all {
		results = append(results, a.results...)
	}
	return results, nil
}

func (d *Dispatcher) run(
	ctx context.Context, slots chan struct{}, analyzer Analyzer, position int, item Item,
) (results []Result, err error) {
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() {
		// A panic in a goroutine would stop the whole service.
		if v := recover(); v != nil {
			results, err = nil, fmt.Errorf("analyzer %s: panic on item %d: %v", analyzer.Name(), position, v)
		}
	}()

	findings, err := analyzer.Analyze(ctx, item)
	if err == nil {
		// An analyzer that gave up on time may forget to say so.
		err = ctx.Err()
	}
	if errors.Is(err, ErrUnreadable) {
		// The confidence is 0 because it is not a sign of a problem.
		unchecked := Finding{Category: CategoryUnchecked, Explanation: err.Error()}
		return []Result{{Finding: unchecked, Position: position, Analyzer: analyzer.Name()}}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("analyzer %s: item %d: %w", analyzer.Name(), position, err)
	}
	for _, f := range findings {
		if n := utf8.RuneCountInString(f.Category); n < 1 || n > maxCategoryLen {
			return nil, fmt.Errorf("analyzer %s: category %q is not valid", analyzer.Name(), f.Category)
		}
		if !(f.Confidence >= 0 && f.Confidence <= 1) { // also catches NaN
			return nil, fmt.Errorf("analyzer %s: confidence %v is not between 0 and 1", analyzer.Name(), f.Confidence)
		}
		results = append(results, Result{Finding: f, Position: position, Analyzer: analyzer.Name()})
	}
	return results, nil
}
