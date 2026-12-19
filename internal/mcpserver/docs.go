package mcpserver

import (
	"cmp"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	docsScheme    = "emailauthn://docs/"
	searchResults = 8
	excerptRunes  = 240
	bodyCap       = 6
)

//go:embed docs
var docsFS embed.FS

type page struct {
	Path        string `json:"path"`
	Title       string `json:"title"`
	Description string `json:"description"`
	content     string
}

type searchInput struct {
	Query string `json:"query" jsonschema:"words to look for, such as verify access token or SMTP"`
}

type readDocInput struct {
	Path string `json:"path" jsonschema:"the page, as search_docs returns it: emailauthn://docs/quickstart.md, or just quickstart.md"`
}

type searchHit struct {
	URI         string `json:"uri"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Excerpt     string `json:"excerpt,omitempty"`
}

func loadDocs() ([]page, error) {
	index, err := docsFS.ReadFile("docs/index.json")
	if err != nil {
		return nil, fmt.Errorf("read the embedded docs index: %w", err)
	}
	var pages []page
	if err := json.Unmarshal(index, &pages); err != nil {
		return nil, fmt.Errorf("parse the embedded docs index: %w", err)
	}
	for i := range pages {
		content, err := docsFS.ReadFile("docs/" + pages[i].Path)
		if err != nil {
			return nil, fmt.Errorf("read the embedded docs page %s: %w", pages[i].Path, err)
		}
		pages[i].content = string(content)
	}
	return pages, nil
}

func (s *Server) addDocs() error {
	pages, err := loadDocs()
	if err != nil {
		return err
	}
	for _, p := range pages {
		uri := docsScheme + p.Path
		s.mcp.AddResource(&mcp.Resource{
			URI:         uri,
			Name:        p.Path,
			Title:       p.Title,
			Description: p.Description,
			MIMEType:    "text/markdown",
			Size:        int64(len(p.content)),
		}, func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: uri, MIMEType: "text/markdown", Text: p.content}}}, nil
		})
	}
	addDocTool(s, tool{
		name:        "search_docs",
		title:       "Search the docs",
		description: "Finds pages of this server's own version of the EmailAuthn documentation by words, best first, with each page's URI and the line that matched. Read one with read_doc.",
	}, func(in searchInput) (string, error) {
		hits := search(pages, in.Query)
		if len(hits) == 0 {
			return "", fmt.Errorf("no page matches %q; try fewer or broader words", in.Query)
		}
		text, err := json.Marshal(map[string][]searchHit{"results": hits})
		return string(text), err
	})
	addDocTool(s, tool{
		name:        "read_doc",
		title:       "Read a docs page",
		description: "Returns one page of the EmailAuthn documentation as Markdown. Start with emailauthn://docs/quickstart.md and emailauthn://docs/sdks.md; search_docs finds the rest. The same pages are resources under emailauthn://docs/.",
	}, func(in readDocInput) (string, error) {
		return readDoc(pages, in.Path)
	})
	return nil
}

func readDoc(pages []page, path string) (string, error) {
	want := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(path), docsScheme), "/")
	if !strings.HasSuffix(want, ".md") {
		want += ".md"
	}
	for _, p := range pages {
		if p.Path == want {
			return p.content, nil
		}
	}
	return "", fmt.Errorf("no page %q; search_docs finds pages by topic", path)
}

func addDocTool[In any](s *Server, t tool, answer func(In) (string, error)) {
	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        t.name,
		Title:       t.title,
		Description: t.description,
		Annotations: &mcp.ToolAnnotations{
			Title:           t.title,
			ReadOnlyHint:    true,
			DestructiveHint: new(false),
			IdempotentHint:  true,
			OpenWorldHint:   new(false),
		},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		start := time.Now()
		text, err := answer(in)
		s.metrics.ToolCall(t.name, err, time.Since(start))
		if err != nil {
			return nil, nil, err
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
	})
}

func searchTerms(query string) []string {
	var terms []string
	for _, word := range strings.FieldsFunc(strings.ToLower(query), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_'
	}) {
		if len([]rune(word)) > 1 && !slices.Contains(terms, word) {
			terms = append(terms, word)
		}
	}
	return terms
}

func search(pages []page, query string) []searchHit {
	terms := searchTerms(query)
	if len(terms) == 0 {
		return nil
	}
	type ranked struct {
		hit     searchHit
		matched int
		score   int
	}
	var found []ranked
	for _, p := range pages {
		title, description, body := strings.ToLower(p.Title), strings.ToLower(p.Description), strings.ToLower(p.content)
		r := ranked{hit: searchHit{URI: docsScheme + p.Path, Title: p.Title, Description: p.Description}}
		for _, term := range terms {
			n := 8*strings.Count(title, term) + 4*strings.Count(description, term) + min(strings.Count(body, term), bodyCap)
			if n > 0 {
				r.matched++
				r.score += n
			}
		}
		if r.matched == 0 {
			continue
		}
		r.hit.Excerpt = excerpt(p.content, terms)
		found = append(found, r)
	}
	slices.SortStableFunc(found, func(a, b ranked) int {
		return cmp.Or(cmp.Compare(b.matched, a.matched), cmp.Compare(b.score, a.score))
	})
	hits := make([]searchHit, 0, min(len(found), searchResults))
	for _, r := range found[:min(len(found), searchResults)] {
		hits = append(hits, r.hit)
	}
	return hits
}

func excerpt(content string, terms []string) string {
	best, bestCount := "", 0
	for line := range strings.Lines(content) {
		line = strings.TrimSpace(line)
		lower, count := strings.ToLower(line), 0
		for _, term := range terms {
			if strings.Contains(lower, term) {
				count++
			}
		}
		if count > bestCount {
			best, bestCount = line, count
		}
	}
	if runes := []rune(best); len(runes) > excerptRunes {
		return string(runes[:excerptRunes]) + "…"
	}
	return best
}
