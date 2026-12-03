package metrics

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

const (
	DefaultSampleInterval  = 1 * time.Second
	DefaultIdlePauseAfter  = 30 * time.Second
	DefaultFirstWaitLimit  = 1500 * time.Millisecond
	DefaultWarmupDelay     = 250 * time.Millisecond
)

type Sampler struct {
	collector Collector
	logger    *slog.Logger

	sampleInterval time.Duration
	idlePauseAfter time.Duration
	firstWaitLimit time.Duration
	warmupDelay    time.Duration

	mu          sync.Mutex
	active      bool
	lastReqAt   time.Time
	latest      *Snapshot
	firstWaitCh chan struct{}
	wakeCh      chan struct{}
}

func NewSampler(collector Collector, logger *slog.Logger) *Sampler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Sampler{
		collector:      collector,
		logger:         logger,
		sampleInterval: DefaultSampleInterval,
		idlePauseAfter: DefaultIdlePauseAfter,
		firstWaitLimit: DefaultFirstWaitLimit,
		warmupDelay:    DefaultWarmupDelay,
		wakeCh:         make(chan struct{}, 1),
	}
}

func (s *Sampler) Run(ctx context.Context) {
	defer s.collector.Close()

	for {
		select {
		case <-ctx.Done():
			return
		case <-s.wakeCh:
			if !s.hasRecentRequest() {
				continue
			}
			s.runActiveLoop(ctx)
		}
	}
}

func (s *Sampler) GetSnapshot(ctx context.Context) Snapshot {
	s.mu.Lock()
	s.lastReqAt = time.Now()
	var waitCh chan struct{}
	if !s.active || s.latest == nil {
		if s.firstWaitCh == nil {
			s.firstWaitCh = make(chan struct{})
		}
		waitCh = s.firstWaitCh
		select {
		case s.wakeCh <- struct{}{}:
		default:
		}
	}
	s.mu.Unlock()

	if waitCh != nil {
		timer := time.NewTimer(s.firstWaitLimit)
		defer timer.Stop()
		select {
		case <-waitCh:
		case <-timer.C:
		case <-ctx.Done():
		}
	}

	s.mu.Lock()
	snap := s.latest
	s.mu.Unlock()

	if snap != nil {
		return *snap
	}
	return Snapshot{
		Ts: time.Now().UTC().Format(time.RFC3339),
	}
}

func (s *Sampler) runActiveLoop(ctx context.Context) {
	s.logger.Info("metrics sampler resumed on-demand")
	s.mu.Lock()
	s.active = true
	s.mu.Unlock()

	s.collector.Reset()
	// Prime delta-based probes (CPU, network, PDH GPU)
	_ = s.collector.Collect(ctx)

	warmup := time.NewTimer(s.warmupDelay)
	select {
	case <-ctx.Done():
		warmup.Stop()
		return
	case <-warmup.C:
	}

	ticker := time.NewTicker(s.sampleInterval)
	defer ticker.Stop()

	for {
		if ctx.Err() != nil || !s.hasRecentRequest() {
			break
		}

		snap := s.collector.Collect(ctx)
		s.mu.Lock()
		s.latest = &snap
		if s.firstWaitCh != nil {
			close(s.firstWaitCh)
			s.firstWaitCh = nil
		}
		s.mu.Unlock()

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}

	s.mu.Lock()
	s.active = false
	s.latest = nil
	s.mu.Unlock()
	s.logger.Info("metrics sampler paused after idle period")
}

func (s *Sampler) hasRecentRequest() bool {
	s.mu.Lock()
	last := s.lastReqAt
	s.mu.Unlock()
	if last.IsZero() {
		return false
	}
	return time.Since(last) < s.idlePauseAfter
}
