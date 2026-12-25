package reports

import (
	"context"

	"github.com/maxtanforge/go-frame/http/binding"
	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/validation/tags"
)

// WriteRoutes binds creation and partial updates with field-specific messages.
func WriteRoutes(create func(context.Context, *CreateReq) error, edit func(context.Context, *EditReq) error) (router.Group, error) {
	g := endpoint.NewGroup("/reports").Binding(binding.Options{Validation: tags.Options{Messages: map[string]string{
		"ReportFields.Name.present": "请填写报表名称",
		"ReportFields.Rank.type":    "排序必须是整数",
		"Body.Rank.type":            "排序必须是整数",
	}}})
	if err := g.BindMethods(create, edit); err != nil {
		return router.Group{}, err
	}
	return g.BuildNamed("report-writes")
}

// PeriodRoute distinguishes a missing date from a malformed one.
func PeriodRoute(check func(context.Context, *PeriodReq) (string, error)) (router.Group, error) {
	g := endpoint.NewGroup("/reports").Binding(binding.Options{Validation: tags.Options{Messages: map[string]string{
		"Start.present": "请选择开始日期",
		"Start.type":    "开始日期格式应为 YYYY-MM-DD",
	}}})
	if err := g.Bind(check); err != nil {
		return router.Group{}, err
	}
	return g.BuildNamed("report-period")
}
