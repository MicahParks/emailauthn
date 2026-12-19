package openapi

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
)

//go:embed openapi.json
var generated []byte

type server struct {
	URL         string `json:"url"`
	Description string `json:"description"`
}

type document struct {
	OpenAPI      json.RawMessage `json:"openapi"`
	Info         json.RawMessage `json:"info"`
	ExternalDocs json.RawMessage `json:"externalDocs"`
	Servers      json.RawMessage `json:"servers"`
	Security     json.RawMessage `json:"security"`
	Tags         json.RawMessage `json:"tags"`
	Paths        json.RawMessage `json:"paths"`
	Webhooks     json.RawMessage `json:"webhooks"`
	Components   json.RawMessage `json:"components"`
}

type Document struct {
	body []byte
}

func New(apiURL string) (*Document, error) {
	decoder := json.NewDecoder(bytes.NewReader(generated))
	decoder.DisallowUnknownFields()
	var doc document
	if err := decoder.Decode(&doc); err != nil {
		return nil, fmt.Errorf("parse the embedded OpenAPI document: %w", err)
	}
	servers, err := json.Marshal([]server{{URL: apiURL, Description: "This instance."}})
	if err != nil {
		return nil, fmt.Errorf("encode the OpenAPI servers: %w", err)
	}
	doc.Servers = servers
	body, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode the OpenAPI document: %w", err)
	}
	return &Document{body: append(body, '\n')}, nil
}

func (d *Document) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /openapi.json", func(w http.ResponseWriter, _ *http.Request) {
		h := w.Header()
		h.Set("Content-Type", "application/json")
		h.Set("Cache-Control", "public, max-age=300")
		h.Set("Access-Control-Allow-Origin", "*")
		_, _ = w.Write(d.body)
	})
}
