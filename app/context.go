// Package app implements common application/service helpers.
package app

import (
	"context"
	"os"
	"os/signal"
	"syscall"
)

// Context returns a context that is cancelled automatically when a SIGINT,
// SIGQUIT or SIGTERM signal is received.
//
// After the first signal, Context stops the signal delivery to its channel
// and then cancels the context. Thus a second signal, for example a second
// Ctrl-C, ends the process with the default action, if no other code receives
// the signal.
func Context() context.Context {
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTERM)

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-sig
		signal.Stop(sig)
		cancel()
	}()

	return ctx
}
