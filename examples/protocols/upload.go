// Package protocols demonstrates protocol adapters with business-owned effects.
package protocols

import (
	"context"
	"errors"
	"net/http"

	"github.com/maxtanforge/go-frame/http/binding"
	"github.com/maxtanforge/go-frame/http/httperror"
	"github.com/maxtanforge/go-frame/http/request"
	"github.com/maxtanforge/go-frame/http/respond"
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
	decoder, err := binding.PrepareMultipart[UploadInput](binding.MultipartOptions{Upload: request.MultipartOptions{FileFields: []string{"file"}, MaxFiles: 1}})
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
