// SPDX-License-Identifier: MIT

// Package sessionenv carries the environment of one embedded session.
//
// Pi runs one session per process, so process.env is the session's
// environment. A program that embeds several sessions in one process gives
// each its own: the environment travels in the context, and everything that
// would read process.env for the session, or start a child with it, reads it
// here. A context without one means the process environment, as in Pi.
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

type key struct{}

// With returns ctx carrying env, KEY=VALUE entries that replace the process
// environment for the session. A later entry of the same name wins. A nil env
// returns ctx unchanged; an empty one is an empty environment.
func With(ctx context.Context, env []string) context.Context {
	if env == nil {
		return ctx
	}
	return context.WithValue(ctx, key{}, Normalize(env))
}

// Normalize returns env with one entry per name, at its first position with
// its last value. Entries without "=" are dropped. Nil stays nil.
func Normalize(env []string) []string {
	if env == nil {
		return nil
	}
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

// From returns the session's environment, or false when ctx carries none.
// The caller owns the slice.
func From(ctx context.Context) ([]string, bool) {
	env, ok := ctx.Value(key{}).([]string)
	return slices.Clone(env), ok
}

// Environ is the session's environment, or the process's when ctx carries
// none. The caller owns the slice.
func Environ(ctx context.Context) []string {
	if env, ok := From(ctx); ok {
		return env
	}
	return nodespawn.ProcessEnv()
}

// Lookup is os.LookupEnv for the session.
func Lookup(ctx context.Context, name string) (string, bool) {
	env, ok := ctx.Value(key{}).([]string)
	if !ok {
		return os.LookupEnv(name)
	}
	for _, entry := range env {
		if k, v, _ := strings.Cut(entry, "="); k == name {
			return v, true
		}
	}
	return "", false
}
