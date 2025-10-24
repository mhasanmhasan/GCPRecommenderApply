package apply

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/api/compute/v1"
	"google.golang.org/api/option"
)

type Compute struct {
	s *compute.Service
}

func NewCompute(ctx context.Context, opts ...option.ClientOption) (*Compute, error) {
	s, err := compute.NewService(ctx, opts...)
	if err != nil {
		return nil, err
	}
	return &Compute{s: s}, nil
}

func (c *Compute) GetInstanceLabels(ctx context.Context, project, zone, name string) (map[string]string, error) {
	inst, err := c.s.Instances.Get(project, zone, name).Context(ctx).Do()
	if err != nil {
		return nil, err
	}
	return inst.Labels, nil
}

func (c *Compute) StopInstance(ctx context.Context, project, zone, name string) error {
	op, err := c.s.Instances.Stop(project, zone, name).Context(ctx).Do()
	if err != nil {
		return err
	}
	return c.waitZonal(ctx, project, zone, op.Name)
}

func (c *Compute) StartInstance(ctx context.Context, project, zone, name string) error {
	op, err := c.s.Instances.Start(project, zone, name).Context(ctx).Do()
	if err != nil {
		return err
	}
	return c.waitZonal(ctx, project, zone, op.Name)
}

func (c *Compute) SetMachineType(ctx context.Context, project, zone, name, machineType string) error {
	req := &compute.InstancesSetMachineTypeRequest{
		MachineType: fmt.Sprintf("zones/%s/machineTypes/%s", zone, machineType),
	}
	op, err := c.s.Instances.SetMachineType(project, zone, name, req).Context(ctx).Do()
	if err != nil {
		return err
	}
	return c.waitZonal(ctx, project, zone, op.Name)
}

func (c *Compute) waitZonal(ctx context.Context, project, zone, opName string) error {
	for {
		op, err := c.s.ZoneOperations.Get(project, zone, opName).Context(ctx).Do()
		if err != nil {
			return err
		}
		if op.Status == "DONE" {
			if op.Error != nil && len(op.Error.Errors) > 0 {
				return fmt.Errorf(op.Error.Errors[0].Message)
			}
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func (c *Compute) MachineTypeExists(ctx context.Context, project, zone, mt string) bool {
	_, err := c.s.MachineTypes.Get(project, zone, mt).Context(ctx).Do()
	return err == nil
}
