package creator

import "time"

// SetTestTiming overrides internal polling deadlines during offline tests.
func (d *Session) SetTestTiming(fill, configure, submit, receipt, receiptStep, poll time.Duration) {
	d.fillTimeout = fill
	d.configureTimeout = configure
	d.submitTimeout = submit
	d.receiptTimeout = receipt
	d.receiptInterval = receiptStep
	d.pollInterval = poll
}

// TestSession exposes the embedded session for offline origin and timing fixtures.
func (d *Session) TestSession() *Session { return d }
