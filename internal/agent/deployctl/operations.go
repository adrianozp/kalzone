package deployctl

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/adrianozp/kalzone/pkg/agentapi"
)

func (r Runtime) Run(ctx context.Context, op agentapi.Operation) error {
	container, err := r.liveContainer(op.Workload)
	if err != nil {
		return err
	}
	args, err := operationArgs(op, container)
	if err != nil {
		return err
	}
	return r.docker(ctx, args...)
}

func (r Runtime) liveContainer(workload string) (string, error) {
	live, found, err := r.loadState(workload)
	if err != nil {
		return "", err
	}
	if !found {
		return "", fmt.Errorf("no live container for %s", workload)
	}
	return workload + "-" + live.Colour, nil
}

func operationArgs(op agentapi.Operation, container string) ([]string, error) {
	switch op.Kind {
	case "restart":
		return []string{"restart", container}, nil
	case "resize":
		return append(append([]string{"update"}, resizeFlags(op)...), container), nil
	}
	return nil, fmt.Errorf("unknown operation kind %q", op.Kind)
}

func resizeFlags(op agentapi.Operation) []string {
	flags := []string{}
	if op.CPUMillis != nil {
		flags = append(flags, "--cpus", unlimitedAsZero(cpusOf(*op.CPUMillis)))
	}
	if op.MemoryMB != nil {
		memory := fmt.Sprintf("%dm", *op.MemoryMB)
		flags = append(flags, "--memory", memory, "--memory-swap", memory)
	}
	return flags
}

func unlimitedAsZero(cpus string) string {
	if cpus == "" {
		return "0"
	}
	return cpus
}

func (r Runtime) docker(ctx context.Context, args ...string) error {
	var output bytes.Buffer
	cmd := exec.CommandContext(ctx, r.Docker, args...)
	cmd.Stdout, cmd.Stderr = &output, &output
	if err := cmd.Run(); err != nil {
		return errors.New("docker " + args[0] + ": " + strings.TrimSpace(output.String()))
	}
	return nil
}
