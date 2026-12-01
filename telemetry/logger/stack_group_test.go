package logger

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGroupedStackAttributeKeepsAutomaticStack(t *testing.T) {
	for _, format := range []string{"console", "json", "sls"} {
		for _, bound := range []bool{true, false} {
			t.Run(format, func(t *testing.T) {
				var output bytes.Buffer
				l := slog.New(buildHandler(Options{Format: format, StackOnError: true}, &output)).WithGroup("request")
				if bound {
					l.With("stack", "detail").Error("failure")
				} else {
					l.Error("failure", "stack", "detail")
				}
				message := output.String()
				switch format {
				case "json":
					var record struct {
						Stack   string
						Request map[string]string
					}
					require.NoError(t, json.Unmarshal(output.Bytes(), &record))
					require.True(t, strings.HasPrefix(record.Stack, "goroutine "))
					require.Equal(t, map[string]string{"stack": "detail"}, record.Request)
					require.Equal(t, 2, strings.Count(message, `"stack":`))
					return
				case "sls":
					var record slsContent
					require.NoError(t, json.Unmarshal(output.Bytes(), &record))
					message = record.Message
				}
				require.Contains(t, message, "request: { stack: 'detail' }")
				require.Contains(t, message, "\n  goroutine ")
			})
		}
	}
}

func TestGroupedStackWithBindsCustomValuesOnce(t *testing.T) {
	for _, format := range []string{"json", "console", "sls"} {
		t.Run(format, func(t *testing.T) {
			var output bytes.Buffer
			var calls atomic.Int32
			l := slog.New(buildHandler(Options{Format: format, StackOnError: true}, &output))
			base := l.WithGroup("request").With("detail", reentrantJSONValue{logger: l, calls: &calls})
			child := base.WithGroup("event").With("other", reentrantLogValue{logger: l, calls: &calls})
			require.Equal(t, int32(2), calls.Load())
			output.Reset()
			base.Info("info")
			child.Error("failure", "status", 500)
			require.Equal(t, int32(2), calls.Load())
			require.Equal(t, 3, strings.Count(output.String(), "resolved"))
			require.Contains(t, output.String(), "goroutine ")
		})
	}
}

type inlineStackValue struct{ calls *atomic.Int32 }

func (v inlineStackValue) LogValue() slog.Value {
	v.calls.Add(1)
	return slog.GroupValue(slog.String("stack", "origin"))
}

func TestAnonymousLogValueProvidesRootStack(t *testing.T) {
	for _, bound := range []bool{true, false} {
		var output bytes.Buffer
		var calls atomic.Int32
		l := slog.New(buildHandler(Options{Format: "json", StackOnError: true}, &output))
		a := slog.Group("", slog.Any("", inlineStackValue{calls: &calls}))
		if bound {
			l.With(a).WithGroup("request").Error("failed", "id", 1)
		} else {
			l.Error("failed", a)
		}
		require.Equal(t, int32(1), calls.Load())
		require.Equal(t, 1, strings.Count(output.String(), `"stack":`))
		require.Contains(t, output.String(), `"stack":"origin"`)
	}
}

func TestGroupedStackPreservesConsoleSourceLocation(t *testing.T) {
	var output bytes.Buffer
	l := slog.New(buildHandler(Options{AddSource: true, StackOnError: true}, &output)).WithGroup("request")
	l.Error("failure")
	require.Contains(t, output.String(), "request: { source: '")
}
