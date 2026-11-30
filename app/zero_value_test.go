package app

import (
	"context"
	"fmt"
	"testing"
)

// outcome reports a returned error separately from a library panic.
func outcome(call func() error) (panicked bool, err error) {
	defer func() {
		if p := recover(); p != nil {
			panicked, err = true, fmt.Errorf("panic: %v", p)
		}
	}()
	return false, call()
}

// Each case gets its own zero value: a method that panics may leave the value
// partially initialized, which must not mask whether the next method panics.
func TestZeroValueGroupAndTaskReportInsteadOfPanicking(t *testing.T) {
	for name, fresh := range map[string]func() func() error{
		"group.Run": func() func() error { var group Group; return group.Run },
		"group.Shutdown": func() func() error {
			var group Group
			return func() error { return group.Shutdown(context.Background()) }
		},
		"group.Close":   func() func() error { var group Group; return group.Close },
		"task.Run":      func() func() error { var task Task; return task.Run },
		"task.Shutdown": func() func() error { var task Task; return func() error { return task.Shutdown(context.Background()) } },
		"task.Close":    func() func() error { var task Task; return task.Close },
	} {
		panicked, err := outcome(fresh())
		if panicked || err == nil {
			t.Errorf("%s: err=%v, panicked=%v; want an error and no panic", name, err, panicked)
		}
	}
}
