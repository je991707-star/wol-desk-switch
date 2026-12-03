//go:build darwin

package power

type darwinController struct{}

func NewController() Controller {
	return darwinController{}
}

func (darwinController) Shutdown() error {
	return ErrNotSupported
}

func (darwinController) Cancel() (CancelResult, error) {
	return CancelResult{}, ErrNotSupported
}
