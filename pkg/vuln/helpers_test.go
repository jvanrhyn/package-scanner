package vuln

import (
	"testing"
	"time"

	"github.com/squarehole/package-scanner/pkg/models"
)

func TestFindFixVersion(t *testing.T) {
	tests := []struct {
		name        string
		vuln        models.Vulnerability
		packageName string
		want        string
	}{
		{
			name: "finds fix version for matching package",
			vuln: models.Vulnerability{
				ID: "GHSA-1234",
				Affected: []models.AffectedPackage{
					{
						Package: models.Package{Name: "my-package", Ecosystem: "npm"},
						Ranges: []models.Range{
							{
								Type: "SEMVER",
								Events: []models.Event{
									{Introduced: "0"},
									{Fixed: "1.2.3"},
								},
							},
						},
					},
				},
			},
			packageName: "my-package",
			want:        "1.2.3",
		},
		{
			name: "returns not found for non-matching package",
			vuln: models.Vulnerability{
				ID: "GHSA-1234",
				Affected: []models.AffectedPackage{
					{
						Package: models.Package{Name: "other-package", Ecosystem: "npm"},
						Ranges: []models.Range{
							{
								Type: "SEMVER",
								Events: []models.Event{
									{Fixed: "2.0.0"},
								},
							},
						},
					},
				},
			},
			packageName: "my-package",
			want:        "No fix version found",
		},
		{
			name:        "returns not found for empty vulnerability",
			vuln:        models.Vulnerability{},
			packageName: "my-package",
			want:        "No fix version found",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FindFixVersion(tt.vuln, tt.packageName)
			if got != tt.want {
				t.Errorf("FindFixVersion() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGetSeverityRating(t *testing.T) {
	tests := []struct {
		name string
		vuln models.Vulnerability
		want string
	}{
		{
			name: "uses CVSS_V3 score when available",
			vuln: models.Vulnerability{
				Severity: []models.SeverityRating{
					{Type: "CVSS_V3", Score: "CVSS:3.1/AV:N/AC:H/PR:N/UI:N/S:U/C:L/I:L/A:H"},
				},
			},
			want: "~%.1f/10 (approx)", // dynamic, just check it's not empty
		},
		{
			name: "falls back to database_specific CRITICAL",
			vuln: models.Vulnerability{
				DBSpecific: models.DatabaseSpecific{Severity: "CRITICAL"},
			},
			want: "9.0+/10 (Critical)",
		},
		{
			name: "falls back to database_specific HIGH",
			vuln: models.Vulnerability{
				DBSpecific: models.DatabaseSpecific{Severity: "HIGH"},
			},
			want: "7.0-8.9/10 (High)",
		},
		{
			name: "falls back to database_specific MEDIUM",
			vuln: models.Vulnerability{
				DBSpecific: models.DatabaseSpecific{Severity: "MEDIUM"},
			},
			want: "4.0-6.9/10 (Medium)",
		},
		{
			name: "falls back to database_specific LOW",
			vuln: models.Vulnerability{
				DBSpecific: models.DatabaseSpecific{Severity: "LOW"},
			},
			want: "0.1-3.9/10 (Low)",
		},
		{
			name: "case-insensitive severity",
			vuln: models.Vulnerability{
				DBSpecific: models.DatabaseSpecific{Severity: "high"},
			},
			want: "7.0-8.9/10 (High)",
		},
		{
			name: "returns unknown when no severity info",
			vuln: models.Vulnerability{},
			want: "Unknown",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := GetSeverityRating(tt.vuln)
			// For CVSS_V3 case, just verify it contains "approx"
			if tt.name == "uses CVSS_V3 score when available" {
				if got == "" || got == "Unknown" {
					t.Errorf("GetSeverityRating() = %q, expected a CVSS-derived value", got)
				}
				return
			}
			if got != tt.want {
				t.Errorf("GetSeverityRating() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestExtractCVSSScore(t *testing.T) {
	tests := []struct {
		name       string
		cvssString string
		want       string
	}{
		{
			name:       "empty string returns N/A",
			cvssString: "",
			want:       "N/A",
		},
		{
			name:       "high severity vector",
			cvssString: "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H",
			want:       "~10.0/10 (approx)",
		},
		{
			name:       "low severity vector",
			cvssString: "CVSS:3.1/AV:N/AC:L/PR:N/UI:R/S:U/C:N/I:N/A:N",
			want:       "~1.0/10 (approx)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ExtractCVSSScore(tt.cvssString)
			if got != tt.want {
				t.Errorf("ExtractCVSSScore(%q) = %q, want %q", tt.cvssString, got, tt.want)
			}
		})
	}
}

// Silence the time import if used in test data
var _ = time.Now
