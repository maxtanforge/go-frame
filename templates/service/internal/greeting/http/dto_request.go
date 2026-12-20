package greetinghttp

import "github.com/maxtanforge/go-frame/http/router"

// Input declares the HTTP request shape; business rules remain in Service.
type Input struct {
	router.Meta `method:"POST" path:"/greetings" operationId:"greeting.create"`
	Name        string `json:"name" v:"present" label:"姓名"`
}
