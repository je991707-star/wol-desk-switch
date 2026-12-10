package power

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestDelayedControllerTriggersPoweroffAfterDelay(t *testing.T) {
	var fired atomic.Int32
	done := make(chan struct{}, 1)

	ctrl := newDelayedController(
		40*time.Millisecond,
		func() error {
			fired.Add(1)
			done <- struct{}{}
			return nil
		},
		nil,
	)

	if err := ctrl.Shutdown(); err != nil {
		t.Fatalf("Shutdown failed: %v", err)
	}
	// Duplicate call while pending should be idempotent (only fire once).
	if err := ctrl.Shutdown(); err != nil {
		t.Fatalf("second Shutdown failed: %v", err)
	}

	select {
	case <-done:
	case <-time.After(1 * time.Second):
		t.Fatalf("timed out waiting for delayed poweroff")
	}

	if fired.Load() != 1 {
		t.Fatalf("expected poweroff to fire once, got %d", fired.Load())
	}
}

func TestDelayedControllerCancelPreventsPoweroff(t *testing.T) {
	var fired atomic.Int32

	ctrl := newDelayedController(
		120*time.Millisecond,
		func() error {
			fired.Add(1)
			return nil
		},
		nil,
	)

	if err := ctrl.Shutdown(); err != nil {
		t.Fatalf("Shutdown failed: %v", err)
	}

	res, err := ctrl.Cancel()
	if err != nil {
		t.Fatalf("Cancel failed: %v", err)
	}
	if !res.Cancelled {
		t.Fatalf("expected Cancelled=true, got %+v", res)
	}

	time.Sleep(180 * time.Millisecond)
	if fired.Load() != 0 {
		t.Fatalf("expected cancelled poweroff never to fire, got %d", fired.Load())
	}

	// Second cancel when idle reports Cancelled=false.
	res2, err := ctrl.Cancel()
	if err != nil {
		t.Fatalf("second Cancel failed: %v", err)
	}
	if res2.Cancelled {
		t.Fatalf("expected Cancelled=false when no pending shutdown, got %+v", res2)
	}
}
