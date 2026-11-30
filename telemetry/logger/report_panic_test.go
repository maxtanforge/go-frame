package logger

import (
	"bytes"
	"errors"
	"io"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

// A panicking OnError callback must not hide the write failure it was meant to
// report: the fallback still reaches the default stderr sink.
func TestErrorCallbackPanicKeepsFailureObservable(t *testing.T) {
	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	var reported bytes.Buffer
	copied := make(chan struct{})
	go func() {
		_, _ = io.Copy(&reported, reader)
		close(copied)
	}()
	previous := os.Stderr
	os.Stderr = writer
	r, err := Open(RuntimeOptions{OnError: func(error) { panic("callback failed") }})
	if err != nil {
		os.Stderr = previous
		t.Fatal(err)
	}
	r.report(errors.New("disk full"))
	os.Stderr = previous
	require.NoError(t, writer.Close())
	<-copied
	require.NoError(t, r.Close())
	require.Contains(t, reported.String(), "disk full")
	require.Contains(t, reported.String(), "callback failed")
}
