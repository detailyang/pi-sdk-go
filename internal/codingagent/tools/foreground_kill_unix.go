// SPDX-License-Identifier: MIT

//go:build unix && !linux

package tools

import (
	"os"
	"syscall"
)

// interruptForeground asks the process group to stop. A shell starts a job with `&` with SIGINT ignored, so most of them do not notice.
func interruptForeground(p *os.Process) { _ = syscall.Kill(-p.Pid, syscall.SIGINT) }

// killForeground kills what is left of the process group: without /proc nothing tells a background job from the foreground.
func killForeground(p *os.Process) { _ = syscall.Kill(-p.Pid, syscall.SIGKILL) }
