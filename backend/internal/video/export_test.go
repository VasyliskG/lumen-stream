package video

import "time"

// SetHeartbeat lets a test see the loss of a job without a long wait.
func (p *Processor) SetHeartbeat(d time.Duration) { p.heartbeat = d }

// SetRepackPause lets a test move several videos without waiting.
func (p *Processor) SetRepackPause(d time.Duration) { p.repackPause = d }
