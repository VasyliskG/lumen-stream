package moderation

import "time"

// SetHearPause makes the tests of a busy service fast.
func (c *Checker) SetHearPause(pause time.Duration) { c.hearPause = pause }
