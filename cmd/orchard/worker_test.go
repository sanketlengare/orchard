package main

import (
	"bytes"
	"testing"
)

func TestRunWorkerInvalidArguments(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "missing IDs", args: nil},
		{name: "missing job ID", args: []string{"worker1"}},
		{name: "blank worker ID", args: []string{" ", "job1"}},
		{name: "blank job ID", args: []string{"worker1", "\t"}},
		{name: "extra argument", args: []string{"worker1", "job1", "extra"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := runWorker(tt.args, &stdout, &stderr)

			if code != 2 {
				t.Errorf("exit code = %d, want 2", code)
			}
			if got := stdout.String(); got != "" {
				t.Errorf("stdout = %q, want empty", got)
			}
			if got, want := stderr.String(), "usage: orchard worker-run <worker-id> <job-id>\n"; got != want {
				t.Errorf("stderr = %q, want %q", got, want)
			}
		})
	}
}
