//go:build !windows && !linux

package metrics

type gpuProbe struct{}

func newGPUProbe() *gpuProbe {
	return &gpuProbe{}
}

func (g *gpuProbe) Reset() {}

func (g *gpuProbe) Read(_ func(source string, err error)) *GPUMetrics {
	return nil
}

func (g *gpuProbe) Close() {}
