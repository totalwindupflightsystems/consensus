// SG-7 T10 probe sidecar: runs the consensus production ToolExecutor
// (internal/harness.NewToolExecutor → PollOnce loop) against the live
// scratch DB, because the serve binary never starts it (finding T10-F1).
// This is probe infrastructure only — NOT product code; it lives in /tmp.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/wojons/consensus/internal/db"
	"github.com/wojons/consensus/internal/db/driver"
	"github.com/wojons/consensus/internal/harness"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: t10-executor <sqlite-db-url>")
		os.Exit(2)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	database, err := driver.Open(ctx, db.Config{URL: os.Args[1], MaxOpenConns: 1})
	if err != nil {
		fmt.Fprintf(os.Stderr, "executor: open db: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = database.Close() }()

	executor := harness.NewToolExecutor(database, harness.ToolExecutorConfig{
		PollMS:  500,
		Timeout: 30 * time.Second,
	})
	go executor.Start(ctx)
	fmt.Println("t10-executor: started, polling every 500ms")

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			executor.Stop()
			fmt.Println("t10-executor: stopped")
			return
		case <-ticker.C:
			n, err := executor.PollOnce(ctx)
			if err != nil {
				fmt.Fprintf(os.Stderr, "t10-executor: poll: %v\n", err)
				continue
			}
			if n > 0 {
				fmt.Printf("t10-executor: processed %d tool request(s)\n", n)
			}
		}
	}
}
