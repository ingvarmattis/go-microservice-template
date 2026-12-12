package example

import (
	"context"
	"errors"
	"fmt"

	repoexample "github.com/ingvarmattis/example/src/repositories/example"
)

var ErrNotFound = errors.New("not found")

type storage interface {
	ServiceName(ctx context.Context) (string, error)
	RegisterService(ctx context.Context, name string) error
	Exists(ctx context.Context, name string) (bool, error)
}

type Service struct {
	storage storage
}

func NewService(ctx context.Context, serviceName string, storage storage) (*Service, error) {
	if err := storage.RegisterService(ctx, serviceName); err != nil {
		return nil, fmt.Errorf("register service | %w", err)
	}

	return &Service{storage: storage}, nil
}

func (s *Service) ServiceName(ctx context.Context) (string, error) {
	name, err := s.storage.ServiceName(ctx)
	if errors.Is(err, repoexample.ErrNotFound) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("service name | %w", err)
	}

	return name, nil
}

func (s *Service) Exists(ctx context.Context, name string) (bool, error) {
	exists, err := s.storage.Exists(ctx, name)
	if err != nil {
		return false, fmt.Errorf("exists | %w", err)
	}

	return exists, nil
}
