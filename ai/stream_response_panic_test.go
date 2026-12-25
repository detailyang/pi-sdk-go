// SPDX-License-Identifier: MIT

package ai

import (
	"strings"
	"testing"
)

func TestProviderStreamPanicIsTheStreamsError(t *testing.T) {
	err := recoverResponse(func() error { panic("bad frame") })
	if err == nil || !strings.HasPrefix(err.Error(), "provider stream panicked: bad frame") {
		t.Fatalf("err = %v", err)
	}
}
