package osv

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/squarehole/package-scanner/pkg/models"
)

const defaultOSVAPIURL = "https://api.osv.dev/v1/query"

// Client represents an OSV API client
type Client struct {
	apiURL     string
	httpClient *http.Client
}

// PackageQuery represents the request structure for the OSV API
type PackageQuery struct {
	Version string       `json:"version"`
	Package *PackageInfo `json:"package"`
}

// PackageInfo represents the package part of an OSV query
type PackageInfo struct {
	Name      string `json:"name"`
	Ecosystem string `json:"ecosystem"`
}

// NewClient creates a new OSV API client with a default 30-second timeout
func NewClient(apiURL string) *Client {
	// Use default URL if not provided
	if apiURL == "" {
		apiURL = defaultOSVAPIURL
	}

	return &Client{
		apiURL: apiURL,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// QueryPackage queries the OSV API for vulnerabilities in a package.
// The provided context controls cancellation and timeouts.
func (c *Client) QueryPackage(ctx context.Context, packageName, packageVersion, packageEcosystem string) (models.ScanResults, []byte, error) {
	// Create the query payload
	query := PackageQuery{
		Version: packageVersion,
		Package: &PackageInfo{
			Name:      packageName,
			Ecosystem: packageEcosystem,
		},
	}

	// Convert the query to JSON
	queryJSON, err := json.Marshal(query)
	if err != nil {
		return models.ScanResults{}, nil, fmt.Errorf("error marshaling query to JSON: %w", err)
	}

	// Create an HTTP request with context for cancellation support
	req, err := http.NewRequestWithContext(ctx, "POST", c.apiURL, bytes.NewBuffer(queryJSON))
	if err != nil {
		return models.ScanResults{}, nil, fmt.Errorf("error creating HTTP request: %w", err)
	}

	// Set headers
	req.Header.Set("Content-Type", "application/json")

	// Send the request using the client with timeout
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return models.ScanResults{}, nil, fmt.Errorf("error sending request to OSV API: %w", err)
	}
	defer resp.Body.Close()

	// Read the response
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return models.ScanResults{}, nil, fmt.Errorf("error reading response body: %w", err)
	}

	// Check if the response was successful
	if resp.StatusCode != http.StatusOK {
		return models.ScanResults{}, body, fmt.Errorf("API request failed with status code %d: %s", resp.StatusCode, body)
	}

	// Parse the response into our vulnerability model
	var results models.ScanResults
	if err := json.Unmarshal(body, &results); err != nil {
		// Handle different response formats
		var rawResponse map[string]interface{}
		if jsonErr := json.Unmarshal(body, &rawResponse); jsonErr == nil {
			// If the response has a "vulns" field, try to extract it
			if vulns, ok := rawResponse["vulns"]; ok {
				vulnsJSON, _ := json.Marshal(vulns)
				var vulnerabilities []models.Vulnerability
				if err := json.Unmarshal(vulnsJSON, &vulnerabilities); err == nil {
					results.Vulnerabilities = vulnerabilities
				}
			} else {
				// If "vulns" not present, check if the response is directly an array of vulnerabilities
				var vulnerabilities []models.Vulnerability
				if err := json.Unmarshal(body, &vulnerabilities); err == nil {
					results.Vulnerabilities = vulnerabilities
				}
			}
		}
	}

	return results, body, nil
}
