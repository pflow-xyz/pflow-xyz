//go:build !linux

package main

import (
	"errors"
	"os/exec"
)

type checkCgroups struct{}

func newCheckCgroups(int64) (*checkCgroups, error) {
	return nil, errors.New("per-check cgroups need Linux")
}

func (g *checkCgroups) prepare(*exec.Cmd) (func(), func() error, error) {
	return func() {}, nil, nil
}
