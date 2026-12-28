package httperror

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

type sliceError []string

func (sliceError) Error() string { return "private" }

func TestMapper(t *testing.T) {
	missing, denied := errors.New("row missing"), errors.New("denied")
	rules := []Rule{
		{Target: denied, Status: 403, Code: 40301, Message: "无权访问"},
		{Target: missing, Status: 404, Message: "记录不存在"},
	}
	mapper, err := NewMapper(rules...)
	require.NoError(t, err)
	rules[0].Status = 500
	snapshot := mapper.Rules()
	snapshot[0].Message = "changed"

	cause := errors.Join(fmt.Errorf("private: %w", missing), denied)
	var public *Error
	mapped := mapper.MapError(cause)
	require.ErrorAs(t, mapped, &public)
	require.Equal(t, &Error{Status: 403, Code: 40301, Message: "无权访问", Err: cause}, public)
	require.Same(t, cause, errors.Unwrap(mapped))
	require.ErrorIs(t, mapped, missing)
	require.ErrorIs(t, mapped, denied)
	require.ErrorAs(t, mapper.MapError(missing), &public)
	require.Equal(t, 404, public.Code)
	require.Equal(t, 404, mapper.Rules()[1].Code)
	require.NoError(t, mapper.MapError(nil))
	for _, original := range []error{
		errors.New("other"), errors.Join(missing, context.Canceled),
		errors.Join(denied, context.DeadlineExceeded), fmt.Errorf("prior: %w", public),
	} {
		require.Same(t, original, mapper.MapError(original))
	}
}

func TestMapperRejectsInvalidRules(t *testing.T) {
	secret := errors.New("private")
	valid := Rule{Target: secret, Status: 409, Message: "冲突"}
	var typedNil *Error
	for _, rules := range [][]Rule{
		nil, {{}},
		{{Target: context.Canceled, Status: 400, Message: "bad"}},
		{{Target: &Error{Status: 400}, Status: 400, Message: "bad"}}, {{Target: typedNil, Status: 400, Message: "bad"}},
		{{Target: sliceError{"private"}, Status: 400, Message: "bad"}},
		{{Target: secret, Status: 399, Message: "bad"}},
		{{Target: secret, Status: 600, Message: "bad"}},
		{{Target: secret, Status: 400, Code: -1, Message: "bad"}},
		{{Target: secret, Status: 400, Message: "  "}},
		{{Target: secret, Status: 400, Message: "\xff"}},
		{valid, {Target: secret, Status: 400, Message: "duplicate target"}},
		{valid, {Target: errors.New("second"), Status: 409, Code: 409, Message: "duplicate code"}},
	} {
		mapper, err := NewMapper(rules...)
		require.Error(t, err)
		require.NotContains(t, err.Error(), "private")
		require.Nil(t, mapper)
	}
}
