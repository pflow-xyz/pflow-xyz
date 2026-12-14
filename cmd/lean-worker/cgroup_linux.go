//go:build linux

package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// checkCgroups puts each lake run in its own cgroup v2 child, so one check
// is capped at memMax bytes and can be killed whole (cgroup.kill), Lean's
// children included. It needs a delegated cgroup: run under systemd with
// Delegate=yes and DelegateSubgroup=worker, so the worker lives in
// <unit>/worker and the checks go in <unit>/check-<id>.
type checkCgroups struct {
	root   string // the unit's cgroup directory
	memMax int64
}

func newCheckCgroups(memMax int64) (*checkCgroups, error) {
	b, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return nil, err
	}
	var own string
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if strings.HasPrefix(line, "0::") {
			own = strings.TrimPrefix(line, "0::")
		}
	}
	if own == "" {
		return nil, errors.New("no cgroup v2 path in /proc/self/cgroup")
	}
	if filepath.Base(own) != "worker" {
		return nil, fmt.Errorf("the worker is in %s, not a delegated .../worker subgroup (Delegate=yes, DelegateSubgroup=worker)", own)
	}
	root := filepath.Join("/sys/fs/cgroup", filepath.Dir(own))
	if err := os.WriteFile(filepath.Join(root, "cgroup.subtree_control"), []byte("+memory +pids"), 0); err != nil {
		return nil, fmt.Errorf("enable memory and pids controllers in %s: %v", root, err)
	}
	return &checkCgroups{root: root, memMax: memMax}, nil
}

func (g *checkCgroups) prepare(cmd *exec.Cmd) (func(), func() error, error) {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	dir := filepath.Join(g.root, "check-"+hex.EncodeToString(b))
	if err := os.Mkdir(dir, 0o755); err != nil {
		return nil, nil, err
	}
	kill := func() error { return os.WriteFile(filepath.Join(dir, "cgroup.kill"), []byte("1"), 0) }
	remove := func() {
		_ = kill()
		for i := 0; i < 50; i++ {
			if err := os.Remove(dir); err == nil || os.IsNotExist(err) {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	for file, v := range map[string]string{
		"memory.max":      fmt.Sprint(g.memMax),
		"memory.swap.max": "0",
		"pids.max":        "256",
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(v), 0); err != nil {
			remove()
			return nil, nil, fmt.Errorf("%s: %v", file, err)
		}
	}
	fd, err := syscall.Open(dir, syscall.O_DIRECTORY|syscall.O_RDONLY|syscall.O_CLOEXEC, 0)
	if err != nil {
		remove()
		return nil, nil, err
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{UseCgroupFD: true, CgroupFD: fd, Setpgid: true}
	cleanup := func() {
		_ = syscall.Close(fd)
		remove()
	}
	return cleanup, kill, nil
}
