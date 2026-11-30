package internal

import (
	"context"
	"fmt"
	"sync"

	"rewritetest/internal/accessibility/internal/application"
)

type scanKey struct {
	tenantID int64
	courseID int64
}

type scanCall struct {
	done        chan struct{}
	waiters     int
	stage       string
	result      application.ScanCourseResult
	err         error
	subscribers map[int64]func(string)
}

type scanCoordinator struct {
	mu    sync.Mutex
	calls map[scanKey]*scanCall
}

func newScanCoordinator() *scanCoordinator {
	return &scanCoordinator{calls: make(map[scanKey]*scanCall)}
}

func (c *scanCoordinator) Do(
	ctx context.Context,
	tenantID, userID, courseID int64,
	run func(context.Context, func(string)) (application.ScanCourseResult, error),
	publish func(string),
) (application.ScanCourseResult, error) {
	key := scanKey{tenantID: tenantID, courseID: courseID}
	c.mu.Lock()
	call, exists := c.calls[key]
	start := false
	if !exists {
		call = &scanCall{done: make(chan struct{}), stage: "starting", subscribers: make(map[int64]func(string))}
		c.calls[key] = call
		start = true
	}
	if publish != nil {
		call.subscribers[userID] = publish
	}
	call.waiters++
	stage := call.stage
	c.mu.Unlock()

	if stage != "" && publish != nil {
		publish(stage)
	}
	if start {
		// We start the scan with the background context to ensure it continues if
		// the caller's context is canceled (e.g., due to a timeout or user
		// navigation away from the page).
		go c.run(context.Background(), key, call, run)
	}

	select {
	case <-call.done:
		c.removeWaiter(call)
		return call.result, call.err
	case <-ctx.Done():
		c.removeWaiter(call)
		return application.ScanCourseResult{}, ctx.Err()
	}
}

func (c *scanCoordinator) removeWaiter(call *scanCall) {
	c.mu.Lock()
	call.waiters--
	c.mu.Unlock()
}

func (c *scanCoordinator) run(ctx context.Context, key scanKey, call *scanCall, run func(context.Context, func(string)) (application.ScanCourseResult, error)) {
	var result application.ScanCourseResult
	var err error
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("scan panicked: %v", recovered)
		}
		c.finish(key, call, result, err)
	}()
	result, err = run(ctx, func(stage string) {
		c.mu.Lock()
		call.stage = stage
		c.mu.Unlock()
		c.publishToCall(call, stage)
	})
}

func (c *scanCoordinator) finish(key scanKey, call *scanCall, result application.ScanCourseResult, err error) {
	finalStage := "complete"
	if err != nil {
		finalStage = "failed"
	}

	c.mu.Lock()
	call.result = result
	call.err = err
	call.stage = finalStage
	c.mu.Unlock()
	c.publishToCall(call, finalStage)

	c.mu.Lock()
	delete(c.calls, key)
	close(call.done)
	c.mu.Unlock()
}

func (c *scanCoordinator) publishToCall(call *scanCall, stage string) {
	c.mu.Lock()
	callbacks := make([]func(string), 0, len(call.subscribers))
	for _, publish := range call.subscribers {
		callbacks = append(callbacks, publish)
	}
	c.mu.Unlock()
	for _, publish := range callbacks {
		publish(stage)
	}
}
