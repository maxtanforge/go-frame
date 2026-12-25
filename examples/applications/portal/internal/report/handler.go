package report

import (
	"context"
	"io"

	"github.com/maxtanforge/go-frame/examples/applications/portal/internal/report/model"
	"github.com/maxtanforge/go-frame/http/respond"
	operationhttp "github.com/maxtanforge/go-frame/telemetry/operation/http"
)

type Handler struct{}

func (*Handler) Preview(ctx context.Context, in *model.PreviewReq) (string, error) {
	if err := operationhttp.SetFields(ctx, map[string]any{"reference": in.Reference}); err != nil {
		return "", err
	}
	return in.Reference, nil
}

func (*Handler) Download(context.Context, *model.DownloadReq) (respond.GeneratedFile, error) {
	return respond.GeneratedFile{
		Name: "示例.txt", ContentType: "text/plain; charset=utf-8",
		Write: func(_ context.Context, w io.Writer) error {
			_, err := io.WriteString(w, "example\n")
			return err
		},
	}, nil
}
