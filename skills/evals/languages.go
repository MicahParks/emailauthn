package main

import (
	"fmt"
	"regexp"
	"strings"
)

type language struct {
	name       string
	title      string
	sdk        string
	todo       string
	toolchain  string
	port       int
	extensions []string
	manifest   map[string]*regexp.Regexp
	imports    *regexp.Regexp
}

var languages = []language{
	{
		name:       "go",
		title:      "Go",
		sdk:        "emailauthn-go",
		todo:       "main.go",
		extensions: []string{".go"},
		manifest: map[string]*regexp.Regexp{
			"go.mod": regexp.MustCompile(`(?m)github\.com/MicahParks/emailauthn-go\s+=>\s+\.\./emailauthn-go`),
		},
		imports: regexp.MustCompile(`"github\.com/MicahParks/emailauthn-go"`),
	},
	{
		name:       "typescript",
		title:      "TypeScript",
		sdk:        "emailauthn-js",
		todo:       "src/server.ts",
		toolchain:  " (Node runs the TypeScript directly)",
		extensions: []string{".ts", ".mts", ".js", ".mjs"},
		manifest: map[string]*regexp.Regexp{
			"package.json": regexp.MustCompile(`"emailauthn"\s*:\s*"(file:)?\.\./emailauthn-js/?"`),
		},
		imports: regexp.MustCompile(`from\s+["']emailauthn["']`),
	},
	{
		name:       "python",
		title:      "Python",
		sdk:        "emailauthn-python",
		todo:       "app.py",
		toolchain:  " (uv)",
		extensions: []string{".py"},
		manifest: map[string]*regexp.Regexp{
			"pyproject.toml": regexp.MustCompile(`(?s)emailauthn.*\.\./emailauthn-python`),
		},
		imports: regexp.MustCompile(`(?m)^\s*(import emailauthn|from emailauthn)`),
	},
	{
		name:       "kotlin",
		title:      "Kotlin",
		sdk:        "emailauthn-kotlin",
		todo:       "src/main/kotlin/notes/Main.kt",
		toolchain:  ": Gradle and the JVM run in Docker (`gradle:9.8.2-jdk21`), since neither is installed here",
		extensions: []string{".kt", ".kts"},
		manifest: map[string]*regexp.Regexp{
			"settings.gradle.kts": regexp.MustCompile(`includeBuild\(\s*"\.\./emailauthn-kotlin"\s*\)`),
			"build.gradle.kts":    regexp.MustCompile(`"com\.emailauthn:emailauthn"`),
		},
		imports: regexp.MustCompile(`(?m)^import com\.emailauthn\.`),
	},
	{
		name:       "swift",
		title:      "Swift",
		sdk:        "emailauthn-swift",
		todo:       "Sources/Notes/main.swift",
		toolchain:  ": Swift runs in Docker (`swift:6.4.2`), and `build.sh` swaps in a copy of connect-swift patched to build on Linux",
		extensions: []string{".swift"},
		manifest: map[string]*regexp.Regexp{
			"Package.swift": regexp.MustCompile(`\.package\(\s*path:\s*"\.\./emailauthn-swift"\s*\)`),
		},
		imports: regexp.MustCompile(`(?m)^import EmailAuthn$`),
	},
	{
		name:       "dart",
		title:      "Dart",
		sdk:        "emailauthn-dart",
		todo:       "bin/server.dart",
		toolchain:  ": the Dart SDK runs in Docker (`dart:stable`), and `build.sh` compiles a native executable",
		extensions: []string{".dart"},
		manifest: map[string]*regexp.Regexp{
			"pubspec.yaml": regexp.MustCompile(`(?s)emailauthn:\s*\n\s*path:\s*\.\./emailauthn-dart`),
		},
		imports: regexp.MustCompile(`package:emailauthn/`),
	},
	{
		name:       "rust",
		title:      "Rust",
		sdk:        "emailauthn-rust",
		todo:       "src/main.rs",
		toolchain:  " (cargo)",
		extensions: []string{".rs"},
		manifest: map[string]*regexp.Regexp{
			"Cargo.toml": regexp.MustCompile(`emailauthn\s*=\s*\{[^}]*path\s*=\s*"\.\./emailauthn-rust"`),
		},
		imports: regexp.MustCompile(`\bemailauthn::`),
	},
}

func selectLanguages(names []string, ports int) ([]language, error) {
	for i := range languages {
		languages[i].port = ports + 1 + i
	}
	if len(names) == 0 {
		return languages, nil
	}
	var selected []language
	for _, name := range names {
		found := false
		for _, lang := range languages {
			if lang.name == name {
				selected = append(selected, lang)
				found = true
			}
		}
		if !found {
			return nil, fmt.Errorf("unknown language %q: one of %s", name, strings.Join(languageNames(), ", "))
		}
	}
	return selected, nil
}
