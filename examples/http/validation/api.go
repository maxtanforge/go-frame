package reports

import (
	"context"
	"errors"
	"net/http"

	"github.com/maxtanforge/go-frame/http/httperror"
	"github.com/maxtanforge/go-frame/http/openapi"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/http/router"
)

// ErrNameTaken is returned by the service for both creation and renaming.
var ErrNameTaken = errors.New("report name already in use")

// NewWriteAPI shares one startup mapping across the router and its two documented operations.
func NewWriteAPI(create func(context.Context, *CreateReq) error, edit func(context.Context, *EditReq) error) (*router.Declared, []byte, error) {
	group, err := WriteRoutes(create, edit)
	if err != nil {
		return nil, nil, err
	}
	conflicts, err := httperror.NewMapper(httperror.Rule{
		Target: ErrNameTaken, Status: http.StatusConflict, Code: 40901, Message: "报表名称已存在",
	})
	if err != nil {
		return nil, nil, err
	}
	api, err := router.NewDeclared(nil, router.DeclaredOptions{
		Router: router.Options{Errors: &respond.ErrorPolicy{MapError: conflicts.MapError}},
		Groups: []router.Group{group},
	})
	if err != nil {
		return nil, nil, err
	}
	doc, err := openapi.Generate(api, openapi.Options{
		Title: "报表写入", Version: "v1", OperationIDs: []string{"reports.create", "reports.edit"},
		ErrorEnvelope:  true,
		BusinessErrors: map[string]*httperror.Mapper{"reports.create": conflicts, "reports.edit": conflicts},
	})
	if err != nil {
		return nil, nil, err
	}
	return api, doc, nil
}
