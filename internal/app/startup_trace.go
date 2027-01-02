package app

import (
	"fmt"
	"os"
	"time"
)

// TraceStartup appends a timestamped milestone to the file named by
// OEN_STARTUP_TRACE. It is a no-op unless that environment variable is set,
// so normal startups pay nothing and diagnostics can capture exact cold-start
// milestones (process launch is measured externally against Unix milliseconds).
func TraceStartup(label string) {
	path := os.Getenv("OEN_STARTUP_TRACE")
	if path == "" {
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%d\t%s\n", time.Now().UnixMilli(), label)
}
