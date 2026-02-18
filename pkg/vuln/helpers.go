package vuln

import (
	"fmt"
	"strings"

	"github.com/squarehole/package-scanner/pkg/models"
)

// FindFixVersion returns the fixed version for a given package name in a vulnerability.
func FindFixVersion(vuln models.Vulnerability, packageName string) string {
	for _, affected := range vuln.Affected {
		if affected.Package.Name == packageName {
			for _, r := range affected.Ranges {
				for _, event := range r.Events {
					if event.Fixed != "" {
						return event.Fixed
					}
				}
			}
		}
	}
	return "No fix version found"
}

// GetSeverityRating gets the severity rating as a string from the vulnerability.
func GetSeverityRating(vuln models.Vulnerability) string {
	// Try to get CVSS score first
	if len(vuln.Severity) > 0 {
		for _, sev := range vuln.Severity {
			if sev.Type == "CVSS_V3" {
				return ExtractCVSSScore(sev.Score)
			}
		}
	}

	// Fallback to database_specific severity
	if vuln.DBSpecific.Severity != "" {
		switch strings.ToUpper(vuln.DBSpecific.Severity) {
		case "CRITICAL":
			return "9.0+/10 (Critical)"
		case "HIGH":
			return "7.0-8.9/10 (High)"
		case "MEDIUM":
			return "4.0-6.9/10 (Medium)"
		case "LOW":
			return "0.1-3.9/10 (Low)"
		}
	}

	return "Unknown"
}

// ExtractCVSSScore extracts a display string from a CVSS vector string.
// Note: This provides an approximate score based on vector metrics.
// For precise scoring, consider using a dedicated CVSS library
// such as github.com/goark/go-cvss.
func ExtractCVSSScore(cvssString string) string {
	if len(cvssString) == 0 {
		return "N/A"
	}

	// Count severity indicators in the CVSS vector using stdlib
	highCount := strings.Count(cvssString, ":H")
	mediumCount := strings.Count(cvssString, ":M")
	lowCount := strings.Count(cvssString, ":L")

	// Simple heuristic to estimate score out of 10
	score := float64(highCount)*3.0 + float64(mediumCount)*2.0 + float64(lowCount)*1.0
	if score > 10.0 {
		score = 10.0
	}

	return fmt.Sprintf("~%.1f/10 (approx)", score)
}
