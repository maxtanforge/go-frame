package greeting

import (
	"context"

	"example.com/service/internal/greeting/model"
)

// Handler maps validated request DTOs to the greeting service and response VO.
type Handler struct {
	service Service
}

func (h Handler) Greet(ctx context.Context, input *model.Input) (*model.GreetingVO, error) {
	result, err := h.service.Greet(ctx, input.Name)
	if err != nil {
		return nil, httpError(err)
	}
	return &model.GreetingVO{Message: result.Message}, nil
}
