package scenario

import (
	"os"

	"gopkg.in/yaml.v3"
)

// LoadFile loads a single YAML scenario.
func LoadFile(path string) (Scenario, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Scenario{}, err
	}
	var sc Scenario
	if err := yaml.Unmarshal(raw, &sc); err != nil {
		return Scenario{}, err
	}
	return sc, nil
}
