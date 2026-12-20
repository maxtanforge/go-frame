package greeting

import (
	"context"
	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/router"
)

type createRequest struct {
	router.Meta `method:"POST" path:"/greetings" operationId:"greeting.create" summary:"Create a greeting"`
	Name        string `json:"name" input:"trim" v:"required,max=80" label:"姓名"`
}

// Routes compiles this feature's DTO once. The quickstart keeps its existing URL.
func Routes(service Greeter) (router.Group, error) {
	root := endpoint.NewGroup("").WithoutVersion()
	err := root.Bind(func(ctx context.Context, in *createRequest) (Greeting, error) {
		return service.Greet(ctx, in.Name)
	})
	if err != nil {
		return router.Group{}, err
	}
	return root.BuildNamed("greeting")
}
