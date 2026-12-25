// SPDX-License-Identifier: MIT

// Package sessionenv is the process state of one embedded session: its
// environment, and the identity its child processes are tracked under.
//
// Pi runs one session per process, so process.env is the session's
// environment and a process exit ends its children. A program that embeds
// several sessions in one process gives each a [Session]. The services and
// tools of the session hold it, and it travels in the context below a tool
// call. No Session means the process's own state, as in Pi.
//
// pig additive (D671): Pi has no in-process embedding with separate environments.
package sessionenv

import (
	"context"
	"os"
	"slices"
	"strings"

	"github.com/Pi-in-Go/PiG/internal/nodespawn"
)

// Session is one embedded session. A nil *Session is the process itself.
type Session struct{ env []string }

// New returns a session whose environment is env, KEY=VALUE entries that
// replace the process environment. A later entry of the same name wins.
func New(env []string) *Session { return &Session{env: normalize(env)} }

// Environ is the session's environment. The caller owns the slice.
func (s *Session) Environ() []string {
	if s == nil {
		return nodespawn.ProcessEnv()
	}
	return slices.Clone(s.env)
}

// Lookup is os.LookupEnv for the session.
func (s *Session) Lookup(name string) (string, bool) {
	if s == nil {
		return os.LookupEnv(name)
	}
	for _, entry := range s.env {
		if k, v, _ := strings.Cut(entry, "="); k == name {
			return v, true
		}
	}
	return "", false
}

// Overlay is the entries whose value differs from the process environment:
// what a reader that falls back to the process environment has to be given.
// It is nil when there are none.
func (s *Session) Overlay() map[string]string {
	if s == nil {
		return nil
	}
	var out map[string]string
	for _, entry := range s.env {
		k, v, _ := strings.Cut(entry, "=")
		if process, ok := os.LookupEnv(k); ok && process == v {
			continue
		}
		if out == nil {
			out = map[string]string{}
		}
		out[k] = v
	}
	return out
}

// normalize returns env with one entry per name, at its first position with
// its last value. Entries without "=" or a name are dropped.
func normalize(env []string) []string {
	out := make([]string, 0, len(env))
	index := make(map[string]int, len(env))
	for _, entry := range env {
		name, _, ok := strings.Cut(entry, "=")
		if !ok || name == "" {
			continue
		}
		if i, seen := index[name]; seen {
			out[i] = entry
			continue
		}
		index[name] = len(out)
		out = append(out, entry)
	}
	return out
}

type key struct{}

// With returns ctx carrying s; a nil s returns ctx unchanged.
func With(ctx context.Context, s *Session) context.Context {
	if s == nil {
		return ctx
	}
	return context.WithValue(ctx, key{}, s)
}

// From is the session ctx carries, or nil. A nil ctx carries none.
func From(ctx context.Context) *Session {
	if ctx == nil {
		return nil
	}
	s, _ := ctx.Value(key{}).(*Session)
	return s
}
