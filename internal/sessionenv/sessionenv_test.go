// SPDX-License-Identifier: MIT

package sessionenv

import (
	"slices"
	"testing"
)

func TestContextWithoutEnvironmentReadsTheProcess(t *testing.T) {
	t.Setenv("SESSIONENV_TEST", "process")
	if v, ok := Lookup(t.Context(), "SESSIONENV_TEST"); !ok || v != "process" {
		t.Fatalf("Lookup = %q, %v", v, ok)
	}
	if !slices.Contains(Environ(t.Context()), "SESSIONENV_TEST=process") {
		t.Fatal("Environ lacks the process variable")
	}
}

func TestSessionEnvironmentReplacesTheProcess(t *testing.T) {
	t.Setenv("SESSIONENV_TEST", "process")
	ctx := With(t.Context(), []string{"A=1", "bad", "A=2=3", "B="})
	if v, ok := Lookup(ctx, "SESSIONENV_TEST"); ok {
		t.Fatalf("the process variable leaked: %q", v)
	}
	if v, _ := Lookup(ctx, "A"); v != "2=3" {
		t.Fatalf("A = %q", v)
	}
	if _, ok := Lookup(ctx, "B"); !ok {
		t.Fatal("an empty variable is set")
	}
	env := Environ(ctx)
	if !slices.Equal(env, []string{"A=2=3", "B="}) {
		t.Fatalf("Environ = %q", env)
	}
	env[0] = "A=changed"
	if v, _ := Lookup(ctx, "A"); v != "2=3" {
		t.Fatal("a caller changed the session's environment")
	}
	if len(Environ(With(t.Context(), []string{}))) != 0 {
		t.Fatal("an empty environment is not the process's")
	}
}
