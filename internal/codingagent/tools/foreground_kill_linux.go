// SPDX-License-Identifier: MIT

package tools

import (
	"os"
	"strconv"
	"strings"
	"syscall"
)

// interruptForeground asks the process group to stop. A shell starts a job with `&` with SIGINT ignored, so most of them do not notice.
func interruptForeground(p *os.Process) { _ = syscall.Kill(-p.Pid, syscall.SIGINT) }

// killForeground kills the members of the process group that are not background jobs.
func killForeground(p *os.Process) {
	if ignoresInterrupt(os.Getpid()) {
		// Every process the shell started inherited that from this program (one started with nohup or `&`), so it says nothing about them.
		_ = syscall.Kill(-p.Pid, syscall.SIGKILL)
		return
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		_ = syscall.Kill(-p.Pid, syscall.SIGKILL)
		return
	}
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		stat, err := os.ReadFile("/proc/" + entry.Name() + "/stat")
		if err != nil {
			continue
		}
		// pid (comm) state ppid pgrp; comm may hold spaces and parentheses.
		fields := strings.Fields(string(stat[strings.LastIndexByte(string(stat), ')')+1:]))
		if len(fields) > 2 && fields[2] == strconv.Itoa(p.Pid) && !ignoresInterrupt(pid) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	}
	_ = p.Kill() // the shell, which a trap can make ignore SIGINT; an exited one is left alone
}

// ignoresInterrupt reports whether the process ignores SIGINT. A non-interactive shell runs an asynchronous command that way, and exec keeps it.
func ignoresInterrupt(pid int) bool {
	status, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/status")
	if err != nil {
		return false
	}
	_, mask, _ := strings.Cut(string(status), "\nSigIgn:")
	mask, _, _ = strings.Cut(mask, "\n")
	bits, err := strconv.ParseUint(strings.TrimSpace(mask), 16, 64)
	return err == nil && bits&(1<<(uint(syscall.SIGINT)-1)) != 0
}
