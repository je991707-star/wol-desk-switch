package power

import "errors"

var ErrNotSupported = errors.New("power control is not supported on this platform")

type CancelResult struct {
	Cancelled bool
	ExitCode  int
	Message   string
}

type Controller interface {
	Shutdown() error
	Cancel() (CancelResult, error)
}
