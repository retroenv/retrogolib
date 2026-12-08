package log

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/retroenv/retrogolib/assert"
)

const (
	closingFailedMsg  = "closing failed"
	closingTimeoutMsg = "closing with timeout"
)

func TestLoggerCloser(t *testing.T) {
	cfg := DefaultConfig()
	var buf bytes.Buffer
	cfg.Output = &buf
	cfg.TimeFormat = "-"

	logger := NewWithConfig(cfg)
	closer := testCloser{}
	msg := closingFailedMsg

	// Test successful close (no error)
	logger.Closer(closer, msg)
	output := buf.String()
	assert.NotContains(t, output, "ERROR")
	assert.NotContains(t, output, msg)

	// Test error close
	errMsg := "failure"
	closer.err = errors.New(errMsg)
	logger.Closer(closer, msg)
	output = buf.String()
	assert.Contains(t, output, "ERROR")
	assert.Contains(t, output, msg)
	assert.Contains(t, output, errMsg)
}

func TestLoggerCloserIgnoresExpectedErrors(t *testing.T) {
	cfg := DefaultConfig()
	var buf bytes.Buffer
	cfg.Output = &buf
	cfg.TimeFormat = "-"

	logger := NewWithConfig(cfg)
	msg := closingFailedMsg

	expectedErrors := []error{
		os.ErrClosed,
		net.ErrClosed,
		io.EOF,
		syscall.EBADF,
		syscall.EINVAL,
		&net.OpError{Err: errors.New("use of closed network connection")},
		&net.OpError{Err: errors.New("broken pipe")},
		&net.OpError{Err: errors.New("connection reset by peer")},
	}

	for _, expectedErr := range expectedErrors {
		buf.Reset()
		closer := testCloser{err: expectedErr}
		logger.Closer(closer, msg)
		output := buf.String()
		assert.NotContains(t, output, "ERROR", "Expected error %v should be ignored", expectedErr)
	}
}

func TestLoggerCloserCtx(t *testing.T) {
	cfg := DefaultConfig()
	var buf bytes.Buffer
	cfg.Output = &buf
	cfg.TimeFormat = "-"

	logger := NewWithConfig(cfg)
	ctx := context.Background()
	closer := testCloserCtx{}
	msg := "closing failed"

	// Test successful close (no error)
	logger.CloserCtx(ctx, closer, msg)
	output := buf.String()
	assert.NotContains(t, output, "ERROR")
	assert.NotContains(t, output, msg)

	// Test error close
	errMsg := "failure"
	closer.err = errors.New(errMsg)
	logger.CloserCtx(ctx, closer, msg)
	output = buf.String()
	assert.Contains(t, output, "ERROR")
	assert.Contains(t, output, msg)
	assert.Contains(t, output, errMsg)
}

func TestLoggerCloserCtxTimeout(t *testing.T) {
	cfg := DefaultConfig()
	var buf bytes.Buffer
	cfg.Output = &buf
	cfg.TimeFormat = "-"

	logger := NewWithConfig(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()

	// Closer that takes longer than timeout
	closer := testCloserCtx{sleepTime: 50 * time.Millisecond}
	msg := closingTimeoutMsg

	logger.CloserCtx(ctx, closer, msg)
	output := buf.String()
	assert.Contains(t, output, "ERROR")
	assert.Contains(t, output, msg)
	assert.Contains(t, output, "context deadline exceeded")
	assert.Contains(t, output, "reason")
}

func TestLoggerCloserCtxCanceled(t *testing.T) {
	cfg := DefaultConfig()
	var buf bytes.Buffer
	cfg.Output = &buf
	cfg.TimeFormat = "-"

	logger := NewWithConfig(cfg)
	ctx, cancel := context.WithCancel(context.Background())

	// Closer that respects cancellation
	closer := testCloserCtx{sleepTime: 50 * time.Millisecond}
	msg := "closing with cancellation"

	// Cancel immediately to trigger cancellation
	cancel()

	logger.CloserCtx(ctx, closer, msg)
	output := buf.String()
	assert.Contains(t, output, "ERROR")
	assert.Contains(t, output, msg)
	assert.Contains(t, output, "context canceled")
	assert.Contains(t, output, "reason")
}

func TestLoggerMultiCloser(t *testing.T) {
	cfg := DefaultConfig()
	var buf bytes.Buffer
	cfg.Output = &buf
	cfg.TimeFormat = "-"

	logger := NewWithConfig(cfg)
	msg := "closing multiple resources"

	// Test with all successful closers
	closers := []io.Closer{
		testCloser{},
		testCloser{},
		testCloser{},
	}
	logger.MultiCloser(msg, closers...)
	output := buf.String()
	assert.NotContains(t, output, "ERROR")

	// Test with some failing closers
	buf.Reset()
	closers = []io.Closer{
		testCloser{},
		testCloser{err: errors.New("first failure")},
		testCloser{},
		testCloser{err: errors.New("second failure")},
	}
	logger.MultiCloser(msg, closers...)
	output = buf.String()
	assert.Contains(t, output, "ERROR")
	assert.Contains(t, output, "first failure")
	assert.Contains(t, output, "second failure")
	assert.Contains(t, output, "closer_index")
	assert.Contains(t, output, "1") // First failure at index 1
	assert.Contains(t, output, "3") // Second failure at index 3
}

func TestLoggerMultiCloserWithNilClosers(t *testing.T) {
	cfg := DefaultConfig()
	var buf bytes.Buffer
	cfg.Output = &buf
	cfg.TimeFormat = "-"

	logger := NewWithConfig(cfg)
	msg := "closing with nil closers"

	// Test with nil closers mixed in
	closers := []io.Closer{
		testCloser{},
		nil,
		testCloser{err: errors.New("failure")},
		nil,
	}
	logger.MultiCloser(msg, closers...)
	output := buf.String()
	assert.Contains(t, output, "ERROR")
	assert.Contains(t, output, "failure")
	assert.Contains(t, output, "closer_index")
	assert.Contains(t, output, "2") // Failure at index 2
}

func TestLoggerCloserWithNilCloser(t *testing.T) {
	logger := NewNop()
	logger.Closer(nil, "ignored")
	logger.CloserCtx(context.Background(), nil, "ignored")
}

func TestLoggerMultiCloserCtx(t *testing.T) {
	cfg := DefaultConfig()
	var buf bytes.Buffer
	cfg.Output = &buf
	cfg.TimeFormat = "-"

	logger := NewWithConfig(cfg)
	ctx := context.Background()
	msg := "closing multiple context resources"

	// Test with all successful closers
	closers := []closerCtx{
		testCloserCtx{},
		testCloserCtx{},
		testCloserCtx{},
	}
	logger.MultiCloserCtx(ctx, msg, closers...)
	output := buf.String()
	assert.NotContains(t, output, "ERROR")

	// Test with some failing closers
	buf.Reset()
	closers = []closerCtx{
		testCloserCtx{},
		testCloserCtx{err: errors.New("first failure")},
		testCloserCtx{},
		testCloserCtx{err: errors.New("second failure")},
	}
	logger.MultiCloserCtx(ctx, msg, closers...)
	output = buf.String()
	assert.Contains(t, output, "ERROR")
	assert.Contains(t, output, "first failure")
	assert.Contains(t, output, "second failure")
	assert.Contains(t, output, "closer_index")
}

func TestLoggerMultiCloserCtxTimeout(t *testing.T) {
	cfg := DefaultConfig()
	var buf bytes.Buffer
	cfg.Output = &buf
	cfg.TimeFormat = "-"

	logger := NewWithConfig(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	msg := closingTimeoutMsg

	// Test with some closers that timeout
	closers := []closerCtx{
		testCloserCtx{},
		testCloserCtx{sleepTime: 50 * time.Millisecond}, // This will timeout
		testCloserCtx{},
	}
	logger.MultiCloserCtx(ctx, msg, closers...)
	output := buf.String()
	assert.Contains(t, output, "ERROR")
	assert.Contains(t, output, "context deadline exceeded")
	assert.Contains(t, output, "closer_index")
	assert.Contains(t, output, "1") // Timeout at index 1
}

func TestShouldIgnoreCloseError(t *testing.T) {
	// Test nil error
	assert.True(t, shouldIgnoreCloseError(nil))

	// Test expected errors
	expectedErrors := []error{
		os.ErrClosed,
		net.ErrClosed,
		io.EOF,
		syscall.EBADF,
		syscall.EINVAL,
	}

	for _, err := range expectedErrors {
		assert.True(t, shouldIgnoreCloseError(err), "Should ignore %v", err)
	}

	// Test network operation errors
	networkErrors := []*net.OpError{
		{Err: errors.New("use of closed network connection")},
		{Err: errors.New("broken pipe")},
		{Err: errors.New("connection reset by peer")},
	}

	for _, err := range networkErrors {
		assert.True(t, shouldIgnoreCloseError(err), "Should ignore %v", err)
	}

	// Test errors that should NOT be ignored
	unexpectedErrors := []error{
		errors.New("unexpected error"),
		&net.OpError{Err: errors.New("some other network error")},
	}

	for _, err := range unexpectedErrors {
		assert.False(t, shouldIgnoreCloseError(err), "Should NOT ignore %v", err)
	}
}

func TestLoggerCloserIntegrationWithRealTypes(t *testing.T) {
	cfg := DefaultConfig()
	var buf bytes.Buffer
	cfg.Output = &buf
	cfg.TimeFormat = "-"

	logger := NewWithConfig(cfg)

	// Create a simple closer that behaves like a real resource

	type realCloser struct {
		closed bool
	}

	rc := &realCloser{}
	closer := &struct {
		*realCloser
		io.Closer
	}{
		realCloser: rc,
		Closer: closerFunc(func() error {
			if rc.closed {
				return os.ErrClosed
			}
			rc.closed = true
			return nil
		}),
	}

	// First close should succeed without logging
	logger.Closer(closer, "closing real resource")
	output := buf.String()
	assert.NotContains(t, output, "ERROR")

	// Second close should be ignored (os.ErrClosed)
	buf.Reset()
	logger.Closer(closer, "closing already closed resource")
	output = buf.String()
	assert.NotContains(t, output, "ERROR")
}

// TestCloserCallerInfo checks that the closer methods report the file of
// their caller, not closer.go.
func TestCloserCallerInfo(t *testing.T) {
	cfg := DefaultConfig()
	var buf bytes.Buffer
	cfg.CallerInfo = true
	cfg.Output = &buf
	cfg.TimeFormat = "-"
	logger := NewWithConfig(cfg)

	failing := testCloser{err: errors.New("failure")}
	failingCtx := testCloserCtx{err: errors.New("failure")}
	calls := map[string]func(){
		"Closer": func() {
			logger.Closer(failing, closingFailedMsg)
		},
		"CloserCtx": func() {
			logger.CloserCtx(context.Background(), failingCtx, closingFailedMsg)
		},
		"MultiCloser": func() {
			logger.MultiCloser(closingFailedMsg, failing)
		},
		"MultiCloserCtx": func() {
			logger.MultiCloserCtx(context.Background(), closingFailedMsg, failingCtx)
		},
	}

	for name, call := range calls {
		buf.Reset()
		call()
		output := buf.String()
		assert.Contains(t, output, "closer_test.go:", name)
		assert.NotContains(t, output, "closer.go:", name)
	}
}

type testCloser struct {
	err error
}

type testCloserCtx struct {
	err       error
	sleepTime time.Duration
}

// closerFunc is a function type that implements io.Closer
type closerFunc func() error

func (t testCloser) Close() error {
	return t.err
}

func (t testCloserCtx) Close(ctx context.Context) error {
	if t.sleepTime > 0 {
		select {
		case <-time.After(t.sleepTime):
		case <-ctx.Done():
			return fmt.Errorf("context done: %w", ctx.Err())
		}
	}
	return t.err
}

func (f closerFunc) Close() error {
	return f()
}
