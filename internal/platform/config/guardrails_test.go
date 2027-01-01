package config

import (
	"reflect"
	"strings"
	"testing"
)

// TestGuardrailsEnabledDefault (SPEC-0044 T002/R-5): AI_GUARDRAILS_ENABLED
// must exist as a first-class config field defaulting to TRUE (security
// entries default on; disabling is a release-config event). Written via
// reflection so it compiles today and is cleanly RED until T005 lands it.
func TestGuardrailsEnabledDefault(t *testing.T) {
	cfg, err := Load("ai")
	if err != nil {
		t.Fatal(err)
	}
	field, ok := findBoolFieldByName(reflect.ValueOf(cfg).Elem(), "GuardrailsEnabled")
	if !ok {
		t.Fatal("Config lacks a GuardrailsEnabled bool field (R-5 wiring missing)")
	}
	if !field {
		t.Fatal("GuardrailsEnabled must default to true")
	}
}

func findBoolFieldByName(v reflect.Value, namePart string) (bool, bool) {
	if v.Kind() == reflect.Ptr {
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return false, false
	}
	for i := 0; i < v.NumField(); i++ {
		f := v.Field(i)
		if strings.Contains(v.Type().Field(i).Name, namePart) && f.Kind() == reflect.Bool {
			return f.Bool(), true
		}
		if f.Kind() == reflect.Struct {
			if b, ok := findBoolFieldByName(f, namePart); ok {
				return b, true
			}
		}
	}
	return false, false
}
