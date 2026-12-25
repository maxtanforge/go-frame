// Package model defines the public report requests.
package model

import "github.com/maxtanforge/go-frame/http/router"

type PreviewReq struct {
	router.Meta `method:"POST" path:"/preview" operationId:"report.preview" summary:"预览"`
	Reference   string `json:"reference" v:"required"`
	Filters     string `json:"filters" input:"accept=json,null=omit"`
}
type DownloadReq struct {
	router.Meta `method:"GET" path:"/download" operationId:"report.download"`
}
