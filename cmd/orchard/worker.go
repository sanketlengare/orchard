package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	"github.com/sanketlengare/orchard/internal/agent"
	"github.com/sanketlengare/orchard/internal/client"
	"github.com/sanketlengare/orchard/internal/executor"
)

func runWorker(args []string, stdout io.Writer, stderr io.Writer) int {
	if len(args) != 2 || strings.TrimSpace(args[0]) == "" || strings.TrimSpace(args[1]) == "" {
		fmt.Fprintln(stderr, "usage: orchard worker-run <worker-id> <job-id>")
		return 2
	}

	api := client.New("http://127.0.0.1:8080")
	runner := agent.New(args[0], api, executor.Run)

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
	)
	defer stop()

	result, err := runner.RunJob(ctx, args[1])
	fmt.Fprint(stdout, result.Stdout)
	fmt.Fprint(stderr, result.Stderr)

	if err != nil {
		fmt.Fprintln(stderr, "worker error:", err)
		return 1
	}

	return 0
}
