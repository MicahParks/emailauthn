package securitylog

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/wire"
)

func TestCatalogCoversEveryType(t *testing.T) {
	known := map[string]bool{}
	for value, name := range emailauthnv1.EventType_name {
		if value == 0 {
			continue
		}
		text := wire.EventTypeText(emailauthnv1.EventType(value))
		known[text] = true
		if _, ok := catalog[text]; !ok {
			t.Errorf("%s (%s) is not in catalog.json", text, name)
		}
	}
	for text, keys := range catalog {
		if !known[text] {
			t.Errorf("catalog.json names %s, which is not an event type", text)
		}
		if slices.Contains(keys, "") || len(slices.Compact(slices.Sorted(slices.Values(keys)))) != len(keys) {
			t.Errorf("%s lists an empty or repeated key", text)
		}
	}
}

func TestDetailKeysAtCallSites(t *testing.T) {
	root := filepath.Join("..", "..")
	checked := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "node_modules", "gen", ".git", "frontend", "clients", "emails", "skills", "docs":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, src, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			var eventType string
			var details []*ast.CompositeLit
			switch n := n.(type) {
			case *ast.CompositeLit:
				for _, elt := range n.Elts {
					kv, ok := elt.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					switch key, _ := kv.Key.(*ast.Ident); {
					case key == nil:
					case key.Name == "Type":
						eventType = eventTypeName(kv.Value)
					case key.Name == "Detail":
						if lit, ok := kv.Value.(*ast.CompositeLit); ok {
							details = append(details, lit)
						}
					}
				}
			case *ast.CallExpr:
				for _, arg := range n.Args {
					if name := eventTypeName(arg); name != "" {
						eventType = name
					}
					if lit, ok := arg.(*ast.CompositeLit); ok && isDetailMap(lit) {
						details = append(details, lit)
					}
				}
			}
			if eventType == "" || len(details) == 0 {
				return true
			}
			value, ok := emailauthnv1.EventType_value[eventType]
			if !ok {
				t.Errorf("%s: %s is not an event type", path, eventType)
				return true
			}
			text := wire.EventTypeText(emailauthnv1.EventType(value))
			for _, lit := range details {
				for _, elt := range lit.Elts {
					kv, ok := elt.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					basic, ok := kv.Key.(*ast.BasicLit)
					if !ok {
						continue
					}
					key, err := strconv.Unquote(basic.Value)
					if err != nil {
						continue
					}
					checked++
					if !slices.Contains(catalog[text], key) {
						t.Errorf("%s: %s writes detail key %q, which catalog.json does not list", path, text, key)
					}
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked < 50 {
		t.Fatalf("checked %d detail keys; the walk is not finding the call sites", checked)
	}
}

func eventTypeName(e ast.Expr) string {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok || !strings.HasPrefix(sel.Sel.Name, "EventType_EVENT_TYPE_") {
		return ""
	}
	return strings.TrimPrefix(sel.Sel.Name, "EventType_")
}

func isDetailMap(lit *ast.CompositeLit) bool {
	m, ok := lit.Type.(*ast.MapType)
	if !ok {
		return false
	}
	key, ok := m.Key.(*ast.Ident)
	return ok && key.Name == "string"
}

func TestAllowedDetail(t *testing.T) {
	tests := map[string]struct {
		typeText string
		fields   map[string]any
		strict   bool
		want     map[string]any
		wantErr  bool
	}{
		"listed keys pass":             {typeText: "user.created", fields: map[string]any{"source": "api"}, want: map[string]any{"source": "api"}},
		"an unlisted key fails a test": {typeText: "user.created", fields: map[string]any{"password": "x"}, strict: true, wantErr: true},
		"an unlisted key is dropped":   {typeText: "user.created", fields: map[string]any{"source": "api", "password": "x"}, want: map[string]any{"source": "api"}},
		"no detail":                    {typeText: "user.deleted"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			was := strictDetail
			strictDetail = tc.strict
			defer func() { strictDetail = was }()
			got, err := allowedDetail(tc.typeText, tc.fields)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, want error %v", err, tc.wantErr)
			}
			if !tc.wantErr && len(got) != len(tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
			for k, v := range tc.want {
				if got[k] != v {
					t.Fatalf("got %v, want %v", got, tc.want)
				}
			}
		})
	}
}
