package app_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"testing"
	"time"

	"github.com/retroenv/retrogolib/app"
	"github.com/retroenv/retrogolib/assert"
)

func TestContext(t *testing.T) {
	ctx := app.Context()
	assert.NotNil(t, ctx, "Context should not be nil")

	// Test that context is not cancelled initially
	select {
	case <-ctx.Done():
		assert.Fail(t, "Context should not be cancelled initially")
	default:
		// Expected behavior - context is not cancelled
	}
}

func TestContext_SIGINT(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Skipping SIGINT test on Windows - Unix signals not supported")
	}

	ctx := app.Context()

	// Send SIGINT to current process
	process, err := os.FindProcess(os.Getpid())
	assert.NoError(t, err, "Should find current process")

	err = process.Signal(syscall.SIGINT)
	assert.NoError(t, err, "Should send SIGINT signal")

	// Context should be cancelled within reasonable time
	select {
	case <-ctx.Done():
		// Expected behavior
	case <-time.After(100 * time.Millisecond):
		assert.Fail(t, "Context should be cancelled after SIGINT")
	}

	assert.Equal(t, context.Canceled, ctx.Err(), "Context should be cancelled")
}

func TestContext_SIGTERM(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Skipping SIGTERM test on Windows - Unix signals not supported")
	}

	ctx := app.Context()

	// Send SIGTERM to current process
	process, err := os.FindProcess(os.Getpid())
	assert.NoError(t, err, "Should find current process")

	err = process.Signal(syscall.SIGTERM)
	assert.NoError(t, err, "Should send SIGTERM signal")

	// Context should be cancelled within reasonable time
	select {
	case <-ctx.Done():
		// Expected behavior
	case <-time.After(100 * time.Millisecond):
		assert.Fail(t, "Context should be cancelled after SIGTERM")
	}

	assert.Equal(t, context.Canceled, ctx.Err(), "Context should be cancelled")
}

// secondSignalChild is the environment variable that selects the child
// process of TestContext_SecondSignalStopsProcess.
const secondSignalChild = "CHILD_PROCESS"

// TestContext_SecondSignalStopsProcess starts the test binary as a child
// process. The child sends SIGINT to itself two times. The first signal
// cancels the context, and the second signal must end the child.
func TestContext_SecondSignalStopsProcess(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Skipping signal test on Windows - Unix signals not supported")
	}

	if os.Getenv(secondSignalChild) == "1" {
		runSecondSignalChild()
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestContext_SecondSignalStopsProcess$")
	cmd.Env = append(os.Environ(), secondSignalChild+"=1")
	err := cmd.Run()

	var exitErr *exec.ExitError
	assert.True(t, errors.As(err, &exitErr), "child must not exit normally")
	status, ok := exitErr.Sys().(syscall.WaitStatus)
	assert.True(t, ok)
	assert.True(t, status.Signaled(), "child must end because of a signal")
	assert.Equal(t, syscall.SIGINT, status.Signal())
}

// runSecondSignalChild is the child process. It exits with status 0 only if
// the second signal does not end the process.
func runSecondSignalChild() {
	ctx := app.Context()
	process, err := os.FindProcess(os.Getpid())
	if err != nil {
		os.Exit(2)
	}

	_ = process.Signal(syscall.SIGINT)
	<-ctx.Done()
	_ = process.Signal(syscall.SIGINT)
	time.Sleep(5 * time.Second)
	os.Exit(0)
}
