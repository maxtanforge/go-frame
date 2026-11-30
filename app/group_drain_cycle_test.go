package app

import (
	"context"
	"testing"
	"time"
)

// Cyclic membership is accepted by Add and tolerated by Close and diagnostics;
// draining a cycle must likewise return instead of waiting for its own workers.
func TestGroupShutdownReturnsForCyclicMembership(t *testing.T) {
	t.Run("self", func(t *testing.T) {
		group, err := NewGroup()
		if err != nil {
			t.Fatal(err)
		}
		if err := group.Add(NamedService{Name: "recursive", Service: group}); err != nil {
			t.Fatal(err)
		}
		assertShutdownReturns(t, group)
	})
	t.Run("mutual", func(t *testing.T) {
		first, err := NewGroup()
		if err != nil {
			t.Fatal(err)
		}
		second, err := NewGroup()
		if err != nil {
			t.Fatal(err)
		}
		if err := first.Add(NamedService{Name: "second", Service: second}); err != nil {
			t.Fatal(err)
		}
		if err := second.Add(NamedService{Name: "first", Service: first}); err != nil {
			t.Fatal(err)
		}
		assertShutdownReturns(t, first)
		assertShutdownReturns(t, second)
	})
}

func assertShutdownReturns(t *testing.T, group *Group) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- group.Shutdown(context.Background()) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("shutdown returned %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cyclic group blocked Shutdown")
	}
}
