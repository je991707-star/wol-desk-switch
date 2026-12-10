package power

import (
	"sync"
	"time"
)

const defaultShutdownDelay = 10 * time.Second

// delayedController implements a thread-safe cancellable delayed shutdown scheduler.
// Used on Linux where `shutdown -h` only has 1-minute granularity, keeping exact 10-second
// parity with Windows `shutdown /s /t 10` and `shutdown /a`.
type delayedController struct {
	mu           sync.Mutex
	delay        time.Duration
	timer        *time.Timer
	pending      bool
	execPoweroff func() error
	execCancel   func() (CancelResult, error)
}

func newDelayedController(
	delay time.Duration,
	execPoweroff func() error,
	execCancel func() (CancelResult, error),
) *delayedController {
	if delay <= 0 {
		delay = defaultShutdownDelay
	}
	return &delayedController{
		delay:        delay,
		execPoweroff: execPoweroff,
		execCancel:   execCancel,
	}
}

func (c *delayedController) Shutdown() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.pending {
		return nil
	}
	c.pending = true
	c.timer = time.AfterFunc(c.delay, func() {
		c.mu.Lock()
		if !c.pending {
			c.mu.Unlock()
			return
		}
		c.pending = false
		c.timer = nil
		c.mu.Unlock()

		if c.execPoweroff != nil {
			_ = c.execPoweroff()
		}
	})
	return nil
}

func (c *delayedController) Cancel() (CancelResult, error) {
	c.mu.Lock()
	if c.pending {
		if c.timer != nil {
			c.timer.Stop()
		}
		c.timer = nil
		c.pending = false
		c.mu.Unlock()
		return CancelResult{
			Cancelled: true,
			ExitCode:  0,
			Message:   "已取消關機排程",
		}, nil
	}
	c.mu.Unlock()

	if c.execCancel != nil {
		return c.execCancel()
	}
	return CancelResult{
		Cancelled: false,
		ExitCode:  0,
		Message:   "目前沒有進行中的關機排程",
	}, nil
}
