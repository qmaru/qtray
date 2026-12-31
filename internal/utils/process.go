package utils

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

func BuildExePath(name, path string) (string, error) {
	var exePath string

	if path == "" {
		exePath = name
	} else if filepath.IsAbs(path) {
		exePath = path
	} else {
		exePath = filepath.Join(path, name)
		exePath = os.ExpandEnv(exePath)
		if !filepath.IsAbs(exePath) {
			exePath, _ = filepath.Abs(exePath)
		}
	}

	if path != "" && !filepath.IsAbs(path) {
		if _, err := os.Stat(exePath); err != nil {
			return "", fmt.Errorf("executable %s not found in %s", name, path)
		}
	}

	return exePath, nil
}

func ExpandArgs(args []string) []string {
	replacedArgs := make([]string, len(args))
	for i, v := range args {
		replacedArgs[i] = os.ExpandEnv(v)
	}
	return replacedArgs
}

func NewCommand(ctx context.Context, command Command) (*exec.Cmd, error) {
	exePath, err := BuildExePath(command.Name, command.Path)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, exePath, ExpandArgs(command.Args)...)
	cmd.Dir = filepath.Dir(exePath)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd, nil
}

// RunCommand is for the short-lived check and stop commands only.
func RunCommand(ctx context.Context, command Command) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd, err := NewCommand(ctx, command)
	if err != nil {
		return err
	}
	err = cmd.Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}
