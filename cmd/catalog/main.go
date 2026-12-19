package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/MicahParks/emailauthn/internal/config"
)

type variable struct {
	Name     string `json:"name"`
	Secret   bool   `json:"secret,omitempty"`
	Required string `json:"required,omitempty"`
	Default  string `json:"default,omitempty"`
}

var needs = map[config.Need]string{
	config.Required:                 "always",
	config.RequiredOutsideLocalMode: "outside local mode",
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "catalog:", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) != 2 {
		return fmt.Errorf("usage: catalog <variables.json>")
	}
	variables := make([]variable, len(config.Variables))
	for i, v := range config.Variables {
		variables[i] = variable{Name: v.Name, Secret: v.Secret, Required: needs[v.Need], Default: v.Default}
	}
	raw, err := json.MarshalIndent(variables, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(os.Args[1], append(raw, '\n'), 0o644)
}
