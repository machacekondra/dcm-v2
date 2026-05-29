package provider

import (
	"context"
	"fmt"
	"time"

	"github.com/machacekondra/dcm/internal/structs"
)

type KubeVirtProvider struct{}

func (p *KubeVirtProvider) Name() string { return "kubevirt" }

func (p *KubeVirtProvider) Execute(_ context.Context, task *structs.ResourceTask) (*Result, error) {
	// Stub: simulate work.
	time.Sleep(2 * time.Second)
	return &Result{
		Success: true,
		Message: fmt.Sprintf("kubevirt stub executed task %s successfully", task.ID),
		Outputs: map[string]string{
			"vm_id": "stub-vm-" + task.ID,
		},
	}, nil
}
