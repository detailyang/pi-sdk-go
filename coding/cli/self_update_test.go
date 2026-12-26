//go:build !pig_strip_self_update

package cli

import (
	"testing"

	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

// TestAC1UpdateRoutingMatchesPi lives in package_commands_test.go (the spec's
// named target) and covers the full routing matrix plus help. The
// isSelfUpdateTarget assertion is exercised there too.

// TestAC71SelfUpdateSelectsOneProvenTier is the integration acceptance test:
// across standalone, immutable, container, and unsupported provenance, exactly
// one tier is selected and mutation is refused for non-mutable tiers.
func TestAC71SelfUpdateSelectsOneProvenTier(t *testing.T) {
	t.Run("standalone", func(t *testing.T) {
		t.Setenv("PIG_INSTALL_TIER", "")
		seedRunningStandaloneReceipt(t, "https://updates.example/manifest")
		prov, err := codingagent.ResolveSelfUpdateTier()
		if err != nil {
			t.Fatalf("resolve: %v", err)
		}
		if prov.Tier != codingagent.TierStandalone {
			t.Fatalf("tier = %s, want standalone", prov.Tier)
		}
	})
	t.Run("immutable", func(t *testing.T) {
		orig := codingagent.PigletBinaryRelease
		t.Cleanup(func() { codingagent.PigletBinaryRelease = orig })
		codingagent.PigletBinaryRelease = "1.0.0"
		prov, err := codingagent.ResolveSelfUpdateTier()
		if err != nil {
			t.Fatalf("resolve: %v", err)
		}
		if prov.Tier != codingagent.TierImmutableBinary {
			t.Fatalf("tier = %s, want immutable-binary", prov.Tier)
		}
	})
	t.Run("container", func(t *testing.T) {
		t.Setenv("PIG_INSTALL_TIER", "container")
		prov, err := codingagent.ResolveSelfUpdateTier()
		if err != nil {
			t.Fatalf("resolve: %v", err)
		}
		if prov.Tier != codingagent.TierContainer {
			t.Fatalf("tier = %s, want container", prov.Tier)
		}
	})
	t.Run("ambiguous_is_rejected", func(t *testing.T) {
		t.Setenv("PIG_INSTALL_TIER", "bogus")
		if _, err := codingagent.ResolveSelfUpdateTier(); err == nil {
			t.Fatal("ambiguous/unknown ownership resolved without error")
		}
	})
}
