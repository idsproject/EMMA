// Command emma-index is the entry point for the EMMA Unified Index service
// (the Search and Ingest APIs the EMMA web service calls). With the
// "migrate" argument it applies the index migrations (the gateway compose
// stack runs it as a one-shot service before the main container starts);
// otherwise it serves HTTP, exiting non-zero if the server fails to start
// or shut down cleanly.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/idsproject/emma/internal/index/app"
)

func main() {
	os.Exit(mainErr())
}

func mainErr() int {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}

	return 0
}

// run starts the application with a cancellable background context.
func run(ctx context.Context, args []string) error {
	if len(args) > 0 && args[0] == "migrate" {
		return app.RunMigrations(ctx)
	}
	return app.Run(ctx)
}
