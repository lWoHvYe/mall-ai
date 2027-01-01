package config

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

// TestConfigRuntimeNS (SPEC-0043 T002/BL-1): AI_RUNTIME_NS must be a first-class
// config field (default "d"), observable through Load. Written via reflection so
// it COMPILES TODAY and is cleanly RED until T006 lands the field.
func TestConfigRuntimeNS(t *testing.T) {
	t.Setenv("AI_RUNTIME_NS", "canary-ns")
	cfg, err := Load("ai")
	if err != nil {
		t.Fatal(err)
	}
	v, ok := findStringFieldByName(reflect.ValueOf(cfg).Elem(), "RuntimeNS")
	if !ok {
		t.Fatal("Config lacks a RuntimeNS string field (AI_RUNTIME_NS wiring missing)")
	}
	if v != "canary-ns" {
		t.Fatalf("RuntimeNS = %q, want canary-ns", v)
	}

	os.Unsetenv("AI_RUNTIME_NS")
	cfg2, err := Load("ai")
	if err != nil {
		t.Fatal(err)
	}
	v2, ok := findStringFieldByName(reflect.ValueOf(cfg2).Elem(), "RuntimeNS")
	if !ok {
		t.Fatal("Config lacks a RuntimeNS string field (default path)")
	}
	if v2 != "d" {
		t.Fatalf("default RuntimeNS = %q, want d", v2)
	}
}

func findStringFieldByName(v reflect.Value, namePart string) (string, bool) {
	if v.Kind() == reflect.Ptr {
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return "", false
	}
	for i := 0; i < v.NumField(); i++ {
		f := v.Field(i)
		if strings.Contains(v.Type().Field(i).Name, namePart) && f.Kind() == reflect.String {
			return f.String(), true
		}
		if f.Kind() == reflect.Struct {
			if s, ok := findStringFieldByName(f, namePart); ok {
				return s, true
			}
		}
	}
	return "", false
}
