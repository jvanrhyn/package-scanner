package osv

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestQueryPackage_Success(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify request body
		var query struct {
			Package struct {
				Name      string `json:"name"`
				Ecosystem string `json:"ecosystem"`
			} `json:"package"`
			Version string `json:"version"`
		}
		if err := json.NewDecoder(r.Body).Decode(&query); err != nil {
			t.Errorf("failed to decode request body: %v", err)
		}
		if query.Package.Name != "test-package" {
			t.Errorf("expected package name 'test-package', got %s", query.Package.Name)
		}

		resp := map[string]interface{}{
			"vulns": []map[string]interface{}{
				{
					"id":      "GHSA-test-1234",
					"summary": "Test vulnerability",
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	server := httptest.NewServer(handler)
	defer server.Close()

	client := NewClient(server.URL)
	ctx := context.Background()

	results, body, err := client.QueryPackage(ctx, "test-package", "1.0.0", "npm")
	if err != nil {
		t.Fatalf("QueryPackage failed: %v", err)
	}
	if len(body) == 0 {
		t.Error("expected non-empty body")
	}
	if len(results.Vulnerabilities) != 1 {
		t.Fatalf("expected 1 vulnerability, got %d", len(results.Vulnerabilities))
	}
	if results.Vulnerabilities[0].ID != "GHSA-test-1234" {
		t.Errorf("expected vuln ID 'GHSA-test-1234', got %s", results.Vulnerabilities[0].ID)
	}
}

func TestQueryPackage_NoVulnerabilities(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{}`))
	})

	server := httptest.NewServer(handler)
	defer server.Close()

	client := NewClient(server.URL)
	ctx := context.Background()

	results, _, err := client.QueryPackage(ctx, "safe-package", "1.0.0", "npm")
	if err != nil {
		t.Fatalf("QueryPackage failed: %v", err)
	}
	if len(results.Vulnerabilities) != 0 {
		t.Errorf("expected 0 vulnerabilities, got %d", len(results.Vulnerabilities))
	}
}

func TestQueryPackage_ServerError(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`internal server error`))
	})

	server := httptest.NewServer(handler)
	defer server.Close()

	client := NewClient(server.URL)
	ctx := context.Background()

	_, _, err := client.QueryPackage(ctx, "test-package", "1.0.0", "npm")
	if err == nil {
		t.Fatal("expected error for server error response, got nil")
	}
}

func TestQueryPackage_ContextCancellation(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(5 * time.Second)
		w.WriteHeader(http.StatusOK)
	})

	server := httptest.NewServer(handler)
	defer server.Close()

	client := NewClient(server.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	_, _, err := client.QueryPackage(ctx, "test-package", "1.0.0", "npm")
	if err == nil {
		t.Fatal("expected error for cancelled context, got nil")
	}
}

func TestNewClient_DefaultURL(t *testing.T) {
	client := NewClient("")
	if client.apiURL != defaultOSVAPIURL {
		t.Errorf("expected default URL %q, got %q", defaultOSVAPIURL, client.apiURL)
	}
}

func TestNewClient_CustomURL(t *testing.T) {
	customURL := "https://custom.api.example.com/v1/query"
	client := NewClient(customURL)
	if client.apiURL != customURL {
		t.Errorf("expected URL %q, got %q", customURL, client.apiURL)
	}
}
