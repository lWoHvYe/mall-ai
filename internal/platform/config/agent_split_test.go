package config

import (
	"testing"
	"time"
)

func TestAgentBoundsDefaults(t *testing.T) {
	c := &Config{}
	if err := c.validateAI(); err != nil {
		t.Fatal(err)
	}
	if c.AIAgentMaxIterations != 8 || c.AIAgentWallClock != 45*time.Second ||
		c.AIEntryWallClockTotal != 90*time.Second || c.AIMisrouteMax != 0 {
		t.Fatalf("bounds defaults drifted: %+v", c)
	}
	if c.AgentSplitEnabled {
		t.Fatal("split must default OFF")
	}
	big := &Config{AIAgentMaxIterations: 99, AIAgentWallClock: 120 * 1000000000, AIMisrouteMax: -1}
	if err := big.validateAI(); err != nil {
		t.Fatal(err)
	}
	if big.AIAgentMaxIterations != 8 || big.AIAgentWallClock != 45*time.Second || big.AIMisrouteMax != 1 {
		t.Fatalf("caps not enforced: %+v", big)
	}
}

func TestMisrouteEnvSemantics(t *testing.T) {
	t.Run("unset defaults to 1", func(t *testing.T) {
		c := &Config{}
		if err := applyEnv(c); err != nil {
			t.Fatal(err)
		}
		if c.AIMisrouteMax != 1 {
			t.Fatalf("unset AIMisrouteMax = %d, want 1", c.AIMisrouteMax)
		}
	})
	t.Run("explicit zero disables", func(t *testing.T) {
		t.Setenv("AI_MISROUTE_MAX", "0")
		c := &Config{}
		if err := applyEnv(c); err != nil {
			t.Fatal(err)
		}
		if c.AIMisrouteMax != 0 {
			t.Fatal("explicit 0 must stay 0")
		}
	})
	t.Run("out of range ignored", func(t *testing.T) {
		t.Setenv("AI_MISROUTE_MAX", "9")
		c := &Config{AIMisrouteMax: 1}
		if err := applyEnv(c); err != nil {
			t.Fatal(err)
		}
		if c.AIMisrouteMax != 1 {
			t.Fatal("out-of-range value must not apply")
		}
	})
}
