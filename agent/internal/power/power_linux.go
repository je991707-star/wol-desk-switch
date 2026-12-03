//go:build linux

package power

type linuxController struct{}

func NewController() Controller {
	return linuxController{}
}

func (linuxController) Shutdown() error {
	return ErrNotSupported
}

func (linuxController) Cancel() (CancelResult, error) {
	return CancelResult{}, ErrNotSupported
}
