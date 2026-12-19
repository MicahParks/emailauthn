package openapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestDocument(t *testing.T) {
	doc, err := New("https://auth.example.com/api")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	doc.Register(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/openapi.json", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json" || rec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("status %d, headers %v", rec.Code, rec.Header())
	}
	var served, original map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &served); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(generated, &original); err != nil {
		t.Fatal(err)
	}
	servers, _ := served["servers"].([]any)
	if len(servers) != 1 || servers[0].(map[string]any)["url"] != "https://auth.example.com/api" {
		t.Fatalf("servers %v", served["servers"])
	}
	delete(served, "servers")
	delete(original, "servers")
	if !reflect.DeepEqual(served, original) {
		t.Fatal("the served document differs from the generated one beyond servers")
	}
}
