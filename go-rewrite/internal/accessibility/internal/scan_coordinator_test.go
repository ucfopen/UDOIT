package internal

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"rewritetest/internal/accessibility/internal/application"
	"rewritetest/internal/accessibility/internal/domain"
)

func TestScanCoordinatorSharesInFlightResult(t *testing.T) {
	coordinator := newScanCoordinator()
	started := make(chan struct{})
	release := make(chan struct{})
	var executions atomic.Int32
	issue := domain.RehydrateHTMLIssue(1, 2, "rule", "/html/body", domain.IssueStatusActive, domain.IssueSeverityError, 0, time.Time{}, nil, time.Now(), time.Now())
	run := func(context.Context, func(string)) (application.ScanCourseResult, error) {
		executions.Add(1)
		close(started)
		<-release
		return application.ScanCourseResult{Issues: []*domain.HTMLIssue{issue}}, nil
	}
	results := make(chan application.ScanCourseResult, 2)
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		i := i
		go func() {
			result, err := coordinator.Do(context.Background(), 7, int64(17+i), 42, run, nil)
			results <- result
			errs <- err
		}()
		if i == 0 {
			<-started
			waitForScanWaiters(t, coordinator, scanKey{tenantID: 7, courseID: 42}, 1)
		}
	}
	waitForScanWaiters(t, coordinator, scanKey{tenantID: 7, courseID: 42}, 2)
	close(release)
	for i := 0; i < 2; i++ {
		if err := <-errs; err != nil {
			t.Fatalf("Do returned error: %v", err)
		}
		result := <-results
		if len(result.Issues) != 1 || result.Issues[0] != issue {
			t.Fatalf("callers did not receive the same result: %+v", result)
		}
	}
	if got := executions.Load(); got != 1 {
		t.Fatalf("expected one scan execution, got %d", got)
	}
}

func TestScanCoordinatorRunsDifferentCoursesIndependently(t *testing.T) {
	coordinator := newScanCoordinator()
	started := make(chan int64, 2)
	release := make(chan struct{})
	run := func(courseID int64) func(context.Context, func(string)) (application.ScanCourseResult, error) {
		return func(context.Context, func(string)) (application.ScanCourseResult, error) {
			started <- courseID
			<-release
			return application.ScanCourseResult{}, nil
		}
	}
	for _, courseID := range []int64{42, 43} {
		courseID := courseID
		go func() { _, _ = coordinator.Do(context.Background(), 7, 17, courseID, run(courseID), nil) }()
	}
	seen := map[int64]bool{}
	for range 2 {
		select {
		case courseID := <-started:
			seen[courseID] = true
		case <-time.After(time.Second):
			t.Fatal("different course scans were serialized")
		}
	}
	close(release)
	if !seen[42] || !seen[43] {
		t.Fatalf("unexpected started course IDs: %v", seen)
	}
}

func TestScanCoordinatorSharesFailure(t *testing.T) {
	coordinator := newScanCoordinator()
	wantErr := errors.New("scan failed")
	started := make(chan struct{})
	release := make(chan struct{})
	var executions atomic.Int32
	run := func(context.Context, func(string)) (application.ScanCourseResult, error) {
		executions.Add(1)
		close(started)
		<-release
		return application.ScanCourseResult{}, wantErr
	}
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		i := i
		go func() {
			_, err := coordinator.Do(context.Background(), 7, int64(17+i), 42, run, nil)
			errs <- err
		}()
		if i == 0 {
			<-started
			waitForScanWaiters(t, coordinator, scanKey{tenantID: 7, courseID: 42}, 1)
		}
	}
	waitForScanWaiters(t, coordinator, scanKey{tenantID: 7, courseID: 42}, 2)
	close(release)
	for range 2 {
		if err := <-errs; !errors.Is(err, wantErr) {
			t.Fatalf("expected shared scan failure %v, got %v", wantErr, err)
		}
	}
	if got := executions.Load(); got != 1 {
		t.Fatalf("expected one failed scan execution, got %d", got)
	}
}

func TestScanCoordinatorPublishesProgressOnlyToParticipatingUsers(t *testing.T) {
	coordinator := newScanCoordinator()
	started := make(chan struct{})
	release := make(chan struct{})
	firstEvents := make(chan string, 8)
	secondEvents := make(chan string, 8)
	run := func(_ context.Context, progress func(string)) (application.ScanCourseResult, error) {
		close(started)
		progress("scanning")
		<-release
		return application.ScanCourseResult{}, nil
	}
	results := make(chan error, 2)
	go func() {
		_, err := coordinator.Do(context.Background(), 7, 17, 42, run, func(stage string) { firstEvents <- stage })
		results <- err
	}()
	<-started
	waitForScanWaiters(t, coordinator, scanKey{tenantID: 7, courseID: 42}, 1)
	go func() {
		_, err := coordinator.Do(context.Background(), 7, 18, 42, run, func(stage string) { secondEvents <- stage })
		results <- err
	}()
	waitForScanWaiters(t, coordinator, scanKey{tenantID: 7, courseID: 42}, 2)
	close(release)
	for range 2 {
		if err := <-results; err != nil {
			t.Fatalf("Do returned error: %v", err)
		}
	}
	for _, item := range []struct {
		user     int64
		expected []string
		events   <-chan string
	}{{17, []string{"starting", "scanning", "complete"}, firstEvents}, {18, []string{"scanning", "complete"}, secondEvents}} {
		gotStages := map[string]bool{}
		for len(gotStages) < len(item.expected) {
			select {
			case stage := <-item.events:
				gotStages[stage] = true
			case <-time.After(time.Second):
				t.Fatalf("user %d did not receive scan progress: %v", item.user, gotStages)
			}
		}
		for _, stage := range item.expected {
			if !gotStages[stage] {
				t.Errorf("user %d missing %q event: %v", item.user, stage, gotStages)
			}
		}
	}
}

func TestScanCoordinatorKeepsRunningWhenOneWaiterDisconnects(t *testing.T) {
	coordinator := newScanCoordinator()
	started := make(chan struct{})
	release := make(chan struct{})
	issue := domain.RehydrateHTMLIssue(1, 2, "rule", "/html/body", domain.IssueStatusActive, domain.IssueSeverityError, 0, time.Time{}, nil, time.Now(), time.Now())
	run := func(context.Context, func(string)) (application.ScanCourseResult, error) {
		close(started)
		<-release
		return application.ScanCourseResult{Issues: []*domain.HTMLIssue{issue}}, nil
	}
	firstCtx, cancelFirst := context.WithCancel(context.Background())
	firstResult := make(chan error, 1)
	go func() {
		_, err := coordinator.Do(firstCtx, 7, 17, 42, run, nil)
		firstResult <- err
	}()
	<-started
	waitForScanWaiters(t, coordinator, scanKey{tenantID: 7, courseID: 42}, 1)
	secondResult := make(chan error, 1)
	go func() {
		got, err := coordinator.Do(context.Background(), 7, 18, 42, run, nil)
		if err == nil && (len(got.Issues) != 1 || got.Issues[0] != issue) {
			err = errors.New("second waiter received a different result")
		}
		secondResult <- err
	}()
	waitForScanWaiters(t, coordinator, scanKey{tenantID: 7, courseID: 42}, 2)
	cancelFirst()
	if err := <-firstResult; !errors.Is(err, context.Canceled) {
		t.Fatalf("expected first waiter cancellation, got %v", err)
	}
	close(release)
	if err := <-secondResult; err != nil {
		t.Fatalf("remaining waiter did not receive scan result: %v", err)
	}
}

func waitForScanWaiters(t *testing.T, coordinator *scanCoordinator, key scanKey, want int) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		coordinator.mu.Lock()
		call := coordinator.calls[key]
		got := 0
		if call != nil {
			got = call.waiters
		}
		coordinator.mu.Unlock()
		if got == want {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("scan did not reach %d waiters", want)
}
