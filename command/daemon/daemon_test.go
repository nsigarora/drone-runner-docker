// Copyright 2019 Drone.IO Inc. All rights reserved.
// Use of this source code is governed by the Polyform License
// that can be found in the LICENSE file.

package daemon

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/drone/drone-go/drone"
)

func TestWrapWithBuildCounter_Unlimited(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	canceled := false
	cancelFunc := func() {
		canceled = true
		cancel()
	}

	callCount := 0
	dispatch := func(ctx context.Context, stage *drone.Stage) error {
		callCount++
		return nil
	}

	// maxBuilds = 0 means unlimited
	wrapped := wrapWithBuildCounter(dispatch, 0, cancelFunc)

	// Should return original function when maxBuilds is 0
	if wrapped == nil {
		t.Fatal("wrapped function should not be nil")
	}

	// Execute 10 builds
	for i := 0; i < 10; i++ {
		err := wrapped(ctx, &drone.Stage{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}

	// Should not have canceled
	if canceled {
		t.Error("context should not be canceled with unlimited builds")
	}

	if callCount != 10 {
		t.Errorf("expected 10 calls, got %d", callCount)
	}
}

func TestWrapWithBuildCounter_SingleBuild(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	canceled := false
	cancelFunc := func() {
		canceled = true
		cancel()
	}

	callCount := 0
	dispatch := func(ctx context.Context, stage *drone.Stage) error {
		callCount++
		return nil
	}

	wrapped := wrapWithBuildCounter(dispatch, 1, cancelFunc)

	// Execute 1 build
	err := wrapped(ctx, &drone.Stage{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should have canceled after 1 build
	if !canceled {
		t.Error("context should be canceled after 1 build")
	}

	if callCount != 1 {
		t.Errorf("expected 1 call, got %d", callCount)
	}
}

func TestWrapWithBuildCounter_MultipleBuilds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	canceled := false
	cancelCount := 0
	cancelFunc := func() {
		canceled = true
		cancelCount++
		cancel()
	}

	callCount := 0
	dispatch := func(ctx context.Context, stage *drone.Stage) error {
		callCount++
		return nil
	}

	wrapped := wrapWithBuildCounter(dispatch, 3, cancelFunc)

	// Execute 3 builds
	for i := 0; i < 3; i++ {
		err := wrapped(ctx, &drone.Stage{})
		if err != nil {
			t.Fatalf("unexpected error on build %d: %v", i+1, err)
		}
	}

	// Should have canceled after 3 builds
	if !canceled {
		t.Error("context should be canceled after 3 builds")
	}

	if callCount != 3 {
		t.Errorf("expected 3 calls, got %d", callCount)
	}

	if cancelCount != 1 {
		t.Errorf("cancel should be called once, got %d", cancelCount)
	}
}

func TestWrapWithBuildCounter_UnderLimit(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	canceled := false
	cancelFunc := func() {
		canceled = true
		cancel()
	}

	callCount := 0
	dispatch := func(ctx context.Context, stage *drone.Stage) error {
		callCount++
		return nil
	}

	wrapped := wrapWithBuildCounter(dispatch, 5, cancelFunc)

	// Execute 3 builds (under the limit of 5)
	for i := 0; i < 3; i++ {
		err := wrapped(ctx, &drone.Stage{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}

	// Should not have canceled
	if canceled {
		t.Error("context should not be canceled when under limit")
	}

	if callCount != 3 {
		t.Errorf("expected 3 calls, got %d", callCount)
	}
}

func TestWrapWithBuildCounter_BuildError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	canceled := false
	cancelFunc := func() {
		canceled = true
		cancel()
	}

	callCount := 0
	buildErr := errors.New("build failed")
	dispatch := func(ctx context.Context, stage *drone.Stage) error {
		callCount++
		return buildErr
	}

	wrapped := wrapWithBuildCounter(dispatch, 2, cancelFunc)

	// Execute 2 builds, both failing
	for i := 0; i < 2; i++ {
		err := wrapped(ctx, &drone.Stage{})
		if err != buildErr {
			t.Fatalf("expected build error, got: %v", err)
		}
	}

	// Should still cancel after 2 builds even though they failed
	if !canceled {
		t.Error("context should be canceled even when builds fail")
	}

	if callCount != 2 {
		t.Errorf("expected 2 calls, got %d", callCount)
	}
}

func TestWrapWithBuildCounter_NegativeMaxBuilds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	canceled := false
	cancelFunc := func() {
		canceled = true
		cancel()
	}

	callCount := 0
	dispatch := func(ctx context.Context, stage *drone.Stage) error {
		callCount++
		return nil
	}

	// Negative maxBuilds should be treated as unlimited
	wrapped := wrapWithBuildCounter(dispatch, -1, cancelFunc)

	// Execute 5 builds
	for i := 0; i < 5; i++ {
		err := wrapped(ctx, &drone.Stage{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}

	// Should not have canceled
	if canceled {
		t.Error("context should not be canceled with negative maxBuilds")
	}

	if callCount != 5 {
		t.Errorf("expected 5 calls, got %d", callCount)
	}
}

func TestWrapWithBuildCounter_ConcurrentBuilds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	canceled := false
	var cancelMu sync.Mutex
	cancelFunc := func() {
		cancelMu.Lock()
		canceled = true
		cancelMu.Unlock()
		cancel()
	}

	var callCount int
	var callMu sync.Mutex
	dispatch := func(ctx context.Context, stage *drone.Stage) error {
		callMu.Lock()
		callCount++
		callMu.Unlock()
		return nil
	}

	wrapped := wrapWithBuildCounter(dispatch, 10, cancelFunc)

	// Execute 10 builds concurrently
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			wrapped(ctx, &drone.Stage{})
		}()
	}
	wg.Wait()

	// Should have canceled after 10 builds
	cancelMu.Lock()
	wasCanceled := canceled
	cancelMu.Unlock()

	if !wasCanceled {
		t.Error("context should be canceled after 10 concurrent builds")
	}

	callMu.Lock()
	finalCallCount := callCount
	callMu.Unlock()

	if finalCallCount != 10 {
		t.Errorf("expected 10 calls, got %d", finalCallCount)
	}
}

func TestWrapWithBuildCounter_ReachesExactLimit(t *testing.T) {
	tests := []struct {
		name       string
		maxBuilds  int
		runBuilds  int
		wantCancel bool
	}{
		{"exact limit 1", 1, 1, true},
		{"exact limit 2", 2, 2, true},
		{"exact limit 5", 5, 5, true},
		{"one below limit", 5, 4, false},
		{"one above would cancel", 3, 3, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			canceled := false
			cancelFunc := func() {
				canceled = true
				cancel()
			}

			dispatch := func(ctx context.Context, stage *drone.Stage) error {
				return nil
			}

			wrapped := wrapWithBuildCounter(dispatch, tt.maxBuilds, cancelFunc)

			// Execute the specified number of builds
			for i := 0; i < tt.runBuilds; i++ {
				wrapped(ctx, &drone.Stage{})
			}

			if canceled != tt.wantCancel {
				t.Errorf("canceled = %v, want %v", canceled, tt.wantCancel)
			}
		})
	}
}

func TestWrapWithBuildCounter_PreservesStageData(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cancelFunc := func() {
		cancel()
	}

	var receivedStage *drone.Stage
	dispatch := func(ctx context.Context, stage *drone.Stage) error {
		receivedStage = stage
		return nil
	}

	wrapped := wrapWithBuildCounter(dispatch, 5, cancelFunc)

	testStage := &drone.Stage{
		ID:     123,
		Number: 1,
		Name:   "test-stage",
	}

	err := wrapped(ctx, testStage)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if receivedStage != testStage {
		t.Error("stage data was not preserved")
	}

	if receivedStage.ID != 123 {
		t.Errorf("expected stage ID 123, got %d", receivedStage.ID)
	}
}
