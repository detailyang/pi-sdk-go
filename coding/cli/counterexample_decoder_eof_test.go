// SPDX-License-Identifier: MIT

package cli

import "testing"

func TestCounterexampleRPCCommandDecoderEOF(t *testing.T) {
	const (
		controlBody   = `{"id":"r1","type":"get_state"}`
		secondReqBody = `{"id":"r2","type":"get_state"}`
	)

	t.Run("valid control", func(t *testing.T) {
		env, err := parseRPCCommand([]byte(controlBody + "\n"))
		if err != nil {
			t.Fatalf("parseRPCCommand(control): unexpected error: %v", err)
		}
		if string(env.ID) != `"r1"` || env.Type != RPCCommandGetState {
			t.Fatalf("got ID=%s Type=%q, want \"r1\" and %q", env.ID, env.Type, RPCCommandGetState)
		}
	})

	t.Run("appended second valid request before newline is refused", func(t *testing.T) {
		env, err := parseRPCCommand([]byte(controlBody + secondReqBody + "\n"))
		if err == nil {
			t.Fatalf("expected error for trailing request on same line, got env=%+v", env)
		}
		if env.ID != nil || env.Type != "" || env.Raw != nil {
			t.Fatalf("expected zero envelope on refusal, got %+v", env)
		}
	})

	t.Run("appended second valid request on second line is refused", func(t *testing.T) {
		env, err := parseRPCCommand([]byte(controlBody + "\n" + secondReqBody + "\n"))
		if err == nil {
			t.Fatalf("expected error for trailing request on second line, got env=%+v", env)
		}
		if env.ID != nil || env.Type != "" || env.Raw != nil {
			t.Fatalf("expected zero envelope on refusal, got %+v", env)
		}
	})

	t.Run("minimal shrunk trailing payload is refused", func(t *testing.T) {
		// Shrunk extra payload keeping final '\n': "{\n" (0x7b 0x0a).
		env, err := parseRPCCommand([]byte(controlBody + "{\n"))
		if err == nil {
			t.Fatalf("expected error for minimal shrunk trailing payload, got env=%+v", env)
		}
		if env.ID != nil || env.Type != "" || env.Raw != nil {
			t.Fatalf("expected zero envelope on refusal, got %+v", env)
		}
	})

	t.Run("1-byte-shorter boundary restores valid control", func(t *testing.T) {
		// Deleting '{' from "{\n" leaves "\n", restoring the valid control input.
		env, err := parseRPCCommand([]byte(controlBody + "\n"))
		if err != nil {
			t.Fatalf("parseRPCCommand(1-byte-shorter): unexpected error: %v", err)
		}
		if string(env.ID) != `"r1"` || env.Type != RPCCommandGetState {
			t.Fatalf("got ID=%s Type=%q, want \"r1\" and %q", env.ID, env.Type, RPCCommandGetState)
		}
	})
}
