// SPDX-License-Identifier: MIT

package codemode

import (
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/internal/sessionenv"
)

// An embedded session that holds all its codemode workers leaves those of the other sessions and of the process free.
func TestEmbeddedSessionsHaveTheirOwnWorkers(t *testing.T) {
	t.Setenv("PI_CODEMODE_MAX_WORKERS", "7")
	var first, second, process Options
	first.SetSession(sessionenv.New([]string{"PI_CODEMODE_MAX_WORKERS=1"}))
	second.SetSession(sessionenv.New(nil))
	process.SetSession(nil)
	if process.workerAdmission() != codemodeWorkers {
		t.Fatal("no session does not use the process's workers")
	}
	release, outcome := first.workerAdmission().reserve(t.Context(), time.Second)
	if outcome != workerReserved {
		t.Fatalf("first reserve: %v", outcome)
	}
	defer release()
	if _, outcome := first.workerAdmission().reserve(t.Context(), 20*time.Millisecond); outcome != workerTimedOut {
		t.Fatalf("a session exceeded its limit: %v", outcome)
	}
	for range defaultMaxCodemodeWorkers {
		release, outcome := second.workerAdmission().reserve(t.Context(), 20*time.Millisecond)
		if outcome != workerReserved {
			t.Fatalf("another session's workers were taken: %v", outcome)
		}
		defer release()
	}
	if got := second.workerAdmission().limit(); got != defaultMaxCodemodeWorkers {
		t.Fatalf("limit without a variable = %v", got)
	}
}
