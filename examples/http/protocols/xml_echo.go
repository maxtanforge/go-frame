package protocols

import (
	"context"
	"encoding/xml"
	"errors"
	"net/http"

	"github.com/maxtanforge/go-frame/http/binding"
)

// Reply is answered as a native XML document, without the JSON envelope.
type Reply struct {
	XMLName xml.Name `xml:"Reply"`
	Content string   `xml:"Content"`
}

// NewXMLEcho accepts a validated XML message and answers with XML through
// binding.XML. It suits protocols without a signature step; a protocol that
// verifies the raw payload must read it first, see NewXMLCallback.
func NewXMLEcho(echo func(context.Context, Message) (Reply, error)) (http.Handler, error) {
	if echo == nil {
		return nil, errors.New("echo requires a callback")
	}
	return binding.XML(func(ctx context.Context, message *Message) (*Reply, error) {
		reply, err := echo(ctx, *message)
		if err != nil {
			return nil, err
		}
		return &reply, nil
	})
}
