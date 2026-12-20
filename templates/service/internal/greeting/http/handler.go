// Package greetinghttp adapts the greeting business service to HTTP.
package greetinghttp

import (
	"context"

	"example.com/service/internal/greeting"
)

// Handler maps validated request DTOs to the greeting service and response VO.
type Handler struct {
	service greeting.Service
}

func (h Handler) Greet(ctx context.Context, input *Input) (*GreetingVO, error) {
	result, err := h.service.Greet(ctx, input.Name)
	if err != nil {
		return nil, httpError(err)
	}
	return &GreetingVO{Message: result.Message}, nil
}
