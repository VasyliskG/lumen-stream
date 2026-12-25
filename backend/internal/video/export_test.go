package video

import "time"

// SetHeartbeat lets a test see the loss of a job without a long wait.
func (p *Processor) SetHeartbeat(d time.Duration) { p.heartbeat = d }
