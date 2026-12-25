// Package reports demonstrates create, patch and date validation.
package reports

import (
	"strconv"
	"time"

	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/optional"
	"github.com/maxtanforge/go-frame/validation"
)

// ReportFields holds only fields that clients may change.
type ReportFields struct {
	Name    optional.Field[string] `json:"name" label:"报表名称" input:"trim" v:"required,max=80"`
	Enabled optional.Field[bool]   `json:"enabled" label:"启用状态" msg:"请指定启用状态"`
	Rank    optional.Field[int]    `json:"rank" input:"accept=string" v:"gte=0"`
	Note    optional.Field[string] `json:"note" nullable:"true" input:"trim"`
}

// CreateReq requires the name and switch even when the switch is false.
type CreateReq struct {
	router.Meta  `method:"POST" path:"/create" operationId:"reports.create"`
	ReportFields `present:"Name,Enabled"`
	Priority     int      `json:"priority" label:"优先级" input:"trim,empty=omit,null=omit,accept=string" d:"10" v:"gte=0,lte=100"`
	Codes        []string `json:"codes" input:"accept=integer"`
	Format       string   `json:"format" input:"trim,empty=omit,null=omit" d:"csv" v:"oneof=csv pdf"`
}

// EditReq separates the route identifier from writable body fields.
type EditReq struct {
	router.Meta `method:"PATCH" path:"/{id}" operationId:"reports.edit"`
	ID          int `path:"id" v:"gt=0"`
	Body        ReportFields
}

// Validate rejects patches that would leave every field unchanged.
func (r *EditReq) Validate(c *validation.Context) {
	if !c.AnyPresent("Body.Name", "Body.Enabled", "Body.Rank", "Body.Note") {
		c.Add("", "empty", "请至少修改一个字段")
	}
}

// PeriodReq accepts two required calendar dates.
type PeriodReq struct {
	router.Meta `method:"POST" path:"/period" operationId:"report.period"`
	Start       time.Time `json:"start" input:"time=date" v:"present" label:"开始日期"`
	End         time.Time `json:"end" input:"time=date" v:"present" label:"结束日期"`
}

// Validate checks ordering only after both dates have decoded.
func (q *PeriodReq) Validate(c *validation.Context) {
	if c.Valid("Start") && c.Valid("End") && q.End.Before(q.Start) {
		c.Add("End", "validation", "结束日期不能早于开始日期")
	}
}

// MonthQuery shares the same calendar check between HTTP and scheduled jobs.
type MonthQuery struct {
	Month *int `query:"month"`
}

// Validate distinguishes an absent month from an invalid year or month.
func (q *MonthQuery) Validate(c *validation.Context) {
	if c.Invalid("Month") {
		return
	}
	if q.Month == nil {
		c.Add("Month", "required", "统计月份必填")
		return
	}
	if _, err := time.Parse("200601", strconv.Itoa(*q.Month)); err != nil {
		c.Add("Month", "validation", "统计月份格式错误")
	}
}

// HistoryReq defaults the start date when the query parameter is absent.
type HistoryReq struct {
	router.Meta `method:"GET" path:"/{id}/history" operationId:"report.history"`
	ID          int64     `path:"id" v:"gte=1" label:"报表编号"`
	Since       time.Time `query:"since" input:"time=date" d:"2026-01-01"`
}
