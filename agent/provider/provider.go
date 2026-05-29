package provider

import (
	"context"

	"github.com/machacekondra/dcm/internal/structs"
)

type Result struct {
	Success bool
	Message string
	Outputs map[string]string
}

type Provider interface {
	Name() string
	Execute(ctx context.Context, task *structs.ResourceTask) (*Result, error)
}
