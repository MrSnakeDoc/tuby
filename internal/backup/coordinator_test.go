package backup

import (
	"errors"
	"testing"
	"time"
)

func TestCoordinatorWaitsForDeliveryAndInvalidatesOlderMutation(t *testing.T) {
	coordinator := NewCoordinator()
	generation := coordinator.Generation()
	release, ready := coordinator.BeginDelivery()
	if !ready {
		t.Fatal("delivery was not admitted")
	}
	operationStarted := make(chan struct{})
	pausedGeneration := make(chan uint64, 1)
	operationDone := make(chan error, 1)
	go func() {
		operationDone <- coordinator.Exclusive(func() error {
			pausedGeneration <- coordinator.Generation()
			close(operationStarted)
			if _, admitted := coordinator.BeginDelivery(); admitted {
				return errors.New("delivery admitted during restore")
			}
			return nil
		})
	}()
	select {
	case <-operationStarted:
		t.Fatal("exclusive operation started before active delivery completed")
	case <-time.After(30 * time.Millisecond):
	}
	release()
	if err := <-operationDone; err != nil {
		t.Fatal(err)
	}
	if _, admitted := coordinator.BeginMutation(generation); admitted {
		t.Fatal("mutation from the previous generation was admitted")
	}
	if _, admitted := coordinator.BeginMutation(<-pausedGeneration); admitted {
		t.Fatal("mutation started while restore was paused was admitted")
	}
}
