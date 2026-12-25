// SPDX-License-Identifier: MIT

package sessionenv

import (
	"context"
	"reflect"
	"slices"
	"testing"
)

func TestSessionReplacesTheProcessEnvironment(t *testing.T) {
	t.Setenv("SESSIONENV_PROCESS", "p")
	s := New([]string{"A=1", "B=2", "broken", "=x", "A=3"})
	if got := s.Environ(); !slices.Equal(got, []string{"A=3", "B=2"}) {
		t.Fatalf("Environ = %q", got)
	}
	if _, ok := s.Lookup("SESSIONENV_PROCESS"); ok {
		t.Fatal("a session sees a process variable it was not given")
	}
	s.Environ()[0] = "A=changed"
	if v, _ := s.Lookup("A"); v != "3" {
		t.Fatalf("a caller changed the session's environment: A=%q", v)
	}
}

func TestNilSessionIsTheProcess(t *testing.T) {
	t.Setenv("SESSIONENV_PROCESS", "p")
	var s *Session
	if v, ok := s.Lookup("SESSIONENV_PROCESS"); !ok || v != "p" {
		t.Fatalf("Lookup = %q, %v", v, ok)
	}
	if !slices.Contains(s.Environ(), "SESSIONENV_PROCESS=p") || s.Overlay() != nil {
		t.Fatal("a nil session is not the process environment")
	}
}

func TestOverlayIsWhatDiffersFromTheProcess(t *testing.T) {
	t.Setenv("SESSIONENV_SAME", "x")
	t.Setenv("SESSIONENV_OTHER", "x")
	got := New([]string{"SESSIONENV_SAME=x", "SESSIONENV_OTHER=y", "SESSIONENV_NEW=z"}).Overlay()
	if want := map[string]string{"SESSIONENV_OTHER": "y", "SESSIONENV_NEW": "z"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Overlay = %v, want %v", got, want)
	}
}

func TestContextCarriesTheSession(t *testing.T) {
	ctx := context.Background()
	if From(ctx) != nil || With(ctx, nil) != ctx {
		t.Fatal("a context without a session carries one")
	}
	if s := New(nil); From(With(ctx, s)) != s {
		t.Fatal("the session was lost")
	}
}
