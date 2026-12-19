package mcpserver

import (
	"strings"
	"testing"
)

func TestSearch(t *testing.T) {
	pages, err := loadDocs()
	if err != nil {
		t.Fatal(err)
	}
	tests := map[string]struct {
		query string
		first string
	}{
		"title outranks a long page": {query: "verify access token", first: "concepts/access-tokens.md"},
		"case is ignored":            {query: "SMTP", first: "manage/email-providers.md"},
		"punctuation splits words":   {query: "webhook-signature?", first: "integrate/webhooks.md"},
		"one page owns the topic":    {query: "encryption key rotation", first: "self-hosting/encryption-keys.md"},
		"nothing matches":            {query: "zqxvjk"},
		"no words":                   {query: " - . "},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			hits := search(pages, tc.query)
			if tc.first == "" {
				if len(hits) != 0 {
					t.Fatalf("%d hits, first %s", len(hits), hits[0].URI)
				}
				return
			}
			if len(hits) == 0 || hits[0].URI != docsScheme+tc.first {
				t.Fatalf("hits %v", hits)
			}
			if len(hits) > searchResults || hits[0].Excerpt == "" || hits[0].Title == "" {
				t.Fatalf("%d hits, first %+v", len(hits), hits[0])
			}
		})
	}
}

func TestReadDoc(t *testing.T) {
	pages, err := loadDocs()
	if err != nil {
		t.Fatal(err)
	}
	tests := map[string]struct {
		path  string
		found bool
	}{
		"resource URI":     {path: "emailauthn://docs/quickstart.md", found: true},
		"bare path":        {path: "quickstart.md", found: true},
		"no extension":     {path: "self-hosting/licenses", found: true},
		"leading slash":    {path: "/integrate/webhooks.md", found: true},
		"missing page":     {path: "nothing.md"},
		"escape attempt":   {path: "../index.json"},
		"the index itself": {path: "index.json"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			text, err := readDoc(pages, tc.path)
			if tc.found != (err == nil) {
				t.Fatalf("found %v, error %v", tc.found, err)
			}
			if tc.found && !strings.HasPrefix(text, "# ") {
				t.Fatalf("page starts %.40q", text)
			}
		})
	}
}
