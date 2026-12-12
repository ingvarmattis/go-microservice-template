package example

import (
	"context"
	"errors"
	"strings"
	"unicode"

	"google.golang.org/protobuf/types/known/emptypb"

	servergrpc "github.com/ingvarmattis/example/gen/servergrpc/example"
	"github.com/ingvarmattis/example/src/services"
)

const maxServiceNameBytes = 63

var ErrInvalidServiceName = errors.New("service name must be 1 to 63 characters without spaces")

type Handlers struct {
	Service services.SvcLayer
}

func (h *Handlers) ServiceName(ctx context.Context, _ *emptypb.Empty) (*servergrpc.ServiceNameResponse, error) {
	name, err := h.Service.ExampleService.ServiceName(ctx)
	if err != nil {
		return nil, err
	}

	return &servergrpc.ServiceNameResponse{Name: name}, nil
}

func (h *Handlers) Status(ctx context.Context, req *servergrpc.StatusRequest) (*servergrpc.StatusResponse, error) {
	if err := validateServiceName(req.GetServiceName()); err != nil {
		return nil, err
	}

	exists, err := h.Service.ExampleService.Exists(ctx, req.GetServiceName())
	if err != nil {
		return nil, err
	}

	if !exists {
		return &servergrpc.StatusResponse{Status: servergrpc.Status_NOT_REGISTERED}, nil
	}

	return &servergrpc.StatusResponse{Status: servergrpc.Status_REGISTERED}, nil
}

func validateServiceName(name string) error {
	if name == "" || len(name) > maxServiceNameBytes || strings.ContainsFunc(name, unicode.IsSpace) {
		return ErrInvalidServiceName
	}

	return nil
}
