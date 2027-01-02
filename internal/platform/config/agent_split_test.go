package config

import (
	"os"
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
	t.Run("illegal values fall back to plan default", func(t *testing.T) {
		for _, v := range []string{"9", "abc", "-1"} {
			t.Setenv("AI_MISROUTE_MAX", v)
			c := &Config{}
			if err := applyEnv(c); err != nil {
				t.Fatal(err)
			}
			if c.AIMisrouteMax != 1 {
				t.Fatalf("AI_MISROUTE_MAX=%q must not silent-disable reroute, got %d", v, c.AIMisrouteMax)
			}
		}
	})
}

func TestPrerouteEnvSemantics(t *testing.T) {
	// unset => enabled (AIPrerouteOff=false)
	t.Setenv("AI_PREROUTE", "")
	os.Unsetenv("AI_PREROUTE")
	c := &Config{}
	if err := applyEnv(c); err != nil {
		t.Fatal(err)
	}
	if c.AIPrerouteOff {
		t.Fatal("unset AI_PREROUTE must enable pre-route (0047 default inside split)")
	}
	// explicit empty string => enabled (MN-5 pinned semantics)
	t.Setenv("AI_PREROUTE", "")
	ce := &Config{}
	if err := applyEnv(ce); err != nil {
		t.Fatal(err)
	}
	if ce.AIPrerouteOff {
		t.Fatal(`empty-string AI_PREROUTE must enable pre-route`)
	}
	// explicit escape hatch
	for _, v := range []string{"off", "FALSE", " 0 "} {
		t.Setenv("AI_PREROUTE", v)
		c := &Config{}
		if err := applyEnv(c); err != nil {
			t.Fatal(err)
		}
		if !c.AIPrerouteOff {
			t.Fatalf("AI_PREROUTE=%q must disable pre-route", v)
		}
		os.Unsetenv("AI_PREROUTE")
	}
	// illegal value => enabled (never silently back to the 55% path)
	t.Setenv("AI_PREROUTE", "garbage")
	c2 := &Config{}
	if err := applyEnv(c2); err != nil {
		t.Fatal(err)
	}
	if c2.AIPrerouteOff {
		t.Fatal("illegal AI_PREROUTE must not disable pre-route")
	}
}

func TestLoadAgentSplitDefaultOn(t *testing.T) {
	clearConfigEnv(t)
	c, err := Load("test")
	if err != nil {
		t.Fatal(err)
	}
	if !c.AgentSplitEnabled {
		t.Fatal("SPEC-0047 B1-a: loader default must be split-ON")
	}
	t.Setenv("AI_AGENT_SPLIT", "false")
	c2, err := Load("test")
	if err != nil {
		t.Fatal(err)
	}
	if c2.AgentSplitEnabled {
		t.Fatal("AI_AGENT_SPLIT=false rollback arm must hold")
	}
}
