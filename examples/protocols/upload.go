// Package protocols demonstrates protocol adapters with business-owned effects.
package protocols

import (
	"context"
	"errors"
	"net/http"

	"github.com/maxtanforge/go-frame/http/binding"
	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/httperror"
	"github.com/maxtanforge/go-frame/http/request"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/http/router"
)

// UploadInput carries the validated form fields beside the streamed file.
type UploadInput struct {
	Title string `v:"required,max=100" label:"标题"`
}

// NewUploadHandler owns per-request staging in a caller-provisioned private
// directory. Save must consume/copy the files synchronously; paths are removed
// before returning. Authentication/authorization are mounted by the application.
func NewUploadHandler(tempDir string, save func(context.Context, UploadInput, []binding.StagedFile) (any, error)) (http.Handler, error) {
	if tempDir == "" || save == nil {
		return nil, errors.New("upload requires staging directory and save callback")
	}
	limits := request.MultipartOptions{FileFields: []string{"file"}, MaxFiles: 1}
	decoder, err := binding.PrepareMultipart[UploadInput](binding.MultipartOptions{Upload: limits})
	if err != nil {
		return nil, err
	}
	return respond.Adapter(func(w http.ResponseWriter, r *http.Request) (any, error) {
		return binding.WithStagedFiles(w, r, decoder, tempDir, func(ctx context.Context, input UploadInput, files []binding.StagedFile) (any, error) {
			if len(files) != 1 {
				return nil, &httperror.Error{Status: 400, Message: "请选择文件"}
			}
			return save(ctx, input, files)
		})
	}), nil
}

type attachRequest struct {
	router.Meta `method:"POST" path:"/attachments" operationId:"document.attach"`
	Title       string `form:"title" input:"trim" v:"required,max=100"`
}

// AttachmentRoutes registers an authenticated upload with a typed response.
func AttachmentRoutes(dir string, save func(context.Context, string, binding.StagedFile) (string, error)) (router.Group, error) {
	if save == nil {
		return router.Group{}, errors.New("upload requires a save callback")
	}
	g := endpoint.NewGroup("/documents").RequireAuth()
	limits := request.MultipartOptions{
		FileFields: []string{"file"}, MaxFiles: 1,
		FileLimits: map[string]request.FileLimits{"file": {Min: 1, MaxBytes: 2 << 20}},
	}
	upload := g.WithMultipart(dir, limits)
	if err := upload.Bind(func(ctx context.Context, in *attachRequest, files []binding.StagedFile) (string, error) {
		return save(ctx, in.Title, files[0])
	}); err != nil {
		return router.Group{}, err
	}
	return g.Build()
}
