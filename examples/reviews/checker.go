package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"
)

const (
	pauseWithoutService = 15 * time.Second
	maxPause            = 5 * time.Minute
	firstRetry          = 5 * time.Second
	// Reading a result also counts against the request limit of the client, so all
	// waiting reviews share one request per this time.
	pollInterval = 30 * time.Second
	idle         = time.Hour
)

// Checker sends new reviews to the moderation service and asks about the waiting ones.
// It is the only one that sends reviews, one at a time.
type Checker struct {
	store      *Store
	moderation *Moderation
	wake       chan struct{}
	now        func() time.Time

	// Only the goroutine of Run uses the fields below. After a restart everything is
	// tried again at once, that is safe because of the idempotency key.
	pausedUntil time.Time
	nextPoll    time.Time
	lastPolled  map[string]time.Time
	retries     map[string]retry
}

type retry struct {
	delay time.Duration
	at    time.Time
}

// NewChecker returns a checker, Run starts it.
func NewChecker(store *Store, moderation *Moderation) *Checker {
	return &Checker{
		store:      store,
		moderation: moderation,
		wake:       make(chan struct{}, 1),
		now:        time.Now,
		lastPolled: map[string]time.Time{},
		retries:    map[string]retry{},
	}
}

// Wake tells the checker about a new review.
func (c *Checker) Wake() {
	select {
	case c.wake <- struct{}{}:
	default: // it is going to look anyway
	}
}

// Run works until the context ends.
func (c *Checker) Run(ctx context.Context) {
	for ctx.Err() == nil {
		timer := time.NewTimer(c.step(ctx))
		select {
		case <-ctx.Done():
		case <-c.wake:
		case <-timer.C:
		}
		timer.Stop()
	}
}

// step makes at most one request and returns the time until the next one.
func (c *Checker) step(ctx context.Context) time.Duration {
	now := c.now()
	if now.Before(c.pausedUntil) {
		return c.pausedUntil.Sub(now)
	}

	wait := idle
	for _, review := range c.store.List(StateUnchecked) {
		at := c.retries[review.ID].at
		if !now.Before(at) {
			c.send(ctx, review)
			return 0
		}
		wait = min(wait, at.Sub(now))
	}

	awaiting := c.store.List(StateAwaiting)
	if len(awaiting) == 0 {
		return wait
	}
	if now.Before(c.nextPoll) {
		return min(wait, c.nextPoll.Sub(now))
	}
	oldest := awaiting[0]
	for _, review := range awaiting[1:] {
		if c.lastPolled[review.ID].Before(c.lastPolled[oldest.ID]) {
			oldest = review
		}
	}
	c.nextPoll = now.Add(pollInterval)
	c.lastPolled[oldest.ID] = now
	c.poll(ctx, oldest)
	return 0
}

func (c *Checker) send(ctx context.Context, review Review) {
	var photo []byte
	var err error
	if review.PhotoType != "" {
		photo, err = c.store.Photo(review.ID)
	}
	var check Check
	if err == nil {
		check, err = c.moderation.Check(ctx, review, photo)
	}
	if err == nil {
		// An immediate poll would tell nothing new.
		c.lastPolled[review.ID] = c.now()
		err = c.apply(review.ID, check)
	}
	if err != nil {
		c.postpone(ctx, review.ID, err)
		return
	}
	delete(c.retries, review.ID)
}

func (c *Checker) poll(ctx context.Context, review Review) {
	check, err := c.moderation.Get(ctx, review.CheckID)
	switch {
	case hasStatus(err, http.StatusNotFound):
		slog.Warn("the service has lost a check, sending the review again", "review", review.ID)
		err = sendAgain(c.store, review.ID)
	case err == nil:
		err = c.apply(review.ID, check)
	}
	if err != nil {
		c.pauseAfter(ctx, err)
		slog.Warn("cannot read a check", "review", review.ID, "error", err)
	}
}

func (c *Checker) apply(id string, check Check) error {
	review, err := c.store.Update(id, func(r *Review) error { return r.apply(check) })
	if err == nil && review.final() {
		delete(c.lastPolled, id)
	}
	return err
}

// postpone keeps the review unpublished and plans the next attempt.
func (c *Checker) postpone(ctx context.Context, id string, err error) {
	if ctx.Err() != nil {
		return // the program stops, the review waits in the file
	}
	if !c.pauseAfter(ctx, err) {
		// The trouble may be in this review only, so the others do not wait for it.
		delay := min(max(c.retries[id].delay*2, firstRetry), maxPause)
		c.retries[id] = retry{delay: delay, at: c.now().Add(delay)}
	}
	slog.Warn("the review waits for a check", "review", id, "error", err)
}

// pauseAfter stops all requests for a while if the next one would fail in the same way:
// the limit is reached, the key does not work or the service is not reachable.
func (c *Checker) pauseAfter(ctx context.Context, err error) bool {
	var answer *StatusError
	pause := pauseWithoutService
	if errors.As(err, &answer) {
		switch answer.Status {
		case http.StatusTooManyRequests:
			if answer.RetryAfter > 0 {
				pause = min(answer.RetryAfter, maxPause)
			}
		case http.StatusUnauthorized, http.StatusForbidden:
		default:
			return false
		}
	} else if !isUnreachable(err) || ctx.Err() != nil {
		return false
	}
	c.pausedUntil = c.now().Add(pause)
	return true
}

// sendAgain returns a review to the start after the service has lost its check.
func sendAgain(store *Store, id string) error {
	_, err := store.Update(id, func(r *Review) error {
		if r.State == StateAwaiting {
			r.State, r.CheckID = StateUnchecked, ""
		}
		return nil
	})
	return err
}
