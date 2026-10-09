package scenario

import (
	"embed"
	"fmt"
	"io/fs"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// Scenario defines a terminal exercise.
type Scenario struct {
	ID               string      `yaml:"id" json:"id"`
	Title            string      `yaml:"title" json:"title"`
	Type             string      `yaml:"type" json:"type"`
	Tier             string      `yaml:"tier" json:"tier"`
	Instructions     string      `yaml:"instructions" json:"instructions"`
	Hints            []string    `yaml:"hints" json:"hints"`
	RequiredCommands []string    `yaml:"required_commands" json:"required_commands"`
	WorkspaceCheck   []FileCheck `yaml:"workspace_check" json:"workspace_check"`
}

type FileCheck struct {
	Path     string `yaml:"path" json:"path"`
	Contains string `yaml:"contains" json:"contains"`
}

//go:embed data/*
var data embed.FS

// Load reads all YAML scenarios from a directory.
func Load() ([]Scenario, error) {
	var scenarios []Scenario

	err := fs.WalkDir(data, "data", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".yaml" {
			return err
		}

		b, err := fs.ReadFile(data, path)
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}

		var s Scenario
		if err := yaml.Unmarshal(b, &s); err != nil {
			return fmt.Errorf("parse %s: %w", path, err)
		}

		scenarios = append(scenarios, s)
		return nil
	})

	return scenarios, err
}
