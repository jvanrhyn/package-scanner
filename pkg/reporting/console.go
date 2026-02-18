package reporting

import (
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/squarehole/package-scanner/pkg/models"
	"github.com/squarehole/package-scanner/pkg/vuln"
)

// Reporter handles reporting vulnerability scan results
type Reporter struct {
	logger *slog.Logger
}

// NewReporter creates a new reporter with structured logging
func NewReporter(logger *slog.Logger) *Reporter {
	if logger == nil {
		logger = slog.Default()
	}
	return &Reporter{
		logger: logger,
	}
}

// DisplayResults logs the vulnerability results as structured data
func (r *Reporter) DisplayResults(results models.ScanResults, packageName string) {
	if len(results.Vulnerabilities) == 0 {
		r.logger.Info("No vulnerabilities found for the specified package and version.")
	} else {
		r.logger.Info("Vulnerabilities found", "count", len(results.Vulnerabilities))

		for i, v := range results.Vulnerabilities {
			severityRating := vuln.GetSeverityRating(v)
			fixVersion := vuln.FindFixVersion(v, packageName)

			r.logger.Info("Vulnerability details",
				"index", i+1,
				"id", v.ID,
				"summary", v.Summary,
				"published", v.Published,
				"severity", severityRating,
				"fixVersion", fixVersion,
			)
		}
	}
}

// PrintVulnerabilityTable displays a human-readable table of vulnerabilities to stderr
func (r *Reporter) PrintVulnerabilityTable(results models.ScanResults, packageName string) {
	if len(results.Vulnerabilities) == 0 {
		fmt.Fprintf(os.Stderr, "\n  No vulnerabilities found for %s.\n\n", packageName)
		return
	}

	fmt.Fprintf(os.Stderr, "\n  Found %d vulnerabilities for %s:\n\n", len(results.Vulnerabilities), packageName)
	fmt.Fprintf(os.Stderr, "  %-16s %-50s %-22s %s\n", "ID", "SUMMARY", "SEVERITY", "FIX VERSION")
	fmt.Fprintf(os.Stderr, "  %s\n", strings.Repeat("-", 105))

	for _, v := range results.Vulnerabilities {
		severity := vuln.GetSeverityRating(v)
		fix := vuln.FindFixVersion(v, packageName)
		summary := v.Summary
		if len(summary) > 47 {
			summary = summary[:47] + "..."
		}
		fmt.Fprintf(os.Stderr, "  %-16s %-50s %-22s %s\n", v.ID, summary, severity, fix)
	}
	fmt.Fprintln(os.Stderr)
}

// PrintScanSummary displays a human-readable scan summary to stderr
func (r *Reporter) PrintScanSummary(totalPackages int, totalVulns int) {
	fmt.Fprintf(os.Stderr, "\n  === Scan Summary ===\n")
	fmt.Fprintf(os.Stderr, "  Packages scanned:      %d\n", totalPackages)
	fmt.Fprintf(os.Stderr, "  Vulnerabilities found: %d\n", totalVulns)
	fmt.Fprintf(os.Stderr, "  =====================\n\n")
}

// DisplayScanSummary logs a summary of the scan operation
func (r *Reporter) DisplayScanSummary(packageCount int) {
	r.logger.Info("Scan completed", "packagesProcessed", packageCount)
}

// DisplayPackageScanStart logs information about scanning a package
func (r *Reporter) DisplayPackageScanStart(name, version, ecosystem string) {
	r.logger.Info("Scanning package",
		"name", name,
		"version", version,
		"ecosystem", ecosystem,
	)
}

// DisplayDirectoryScanStart logs information about starting a directory scan
func (r *Reporter) DisplayDirectoryScanStart(dirPath, fileExt string) {
	r.logger.Info("Scanning directory",
		"path", dirPath,
		"fileExtension", fileExt,
	)
}

// DisplayPackagesFound logs information about found packages
func (r *Reporter) DisplayPackagesFound(count int) {
	r.logger.Info("Package files found", "count", count)
}

// DisplayError logs an error message
func (r *Reporter) DisplayError(format string, args ...interface{}) {
	if len(args) > 0 && (strings.Contains(format, "%s") ||
		strings.Contains(format, "%d") ||
		strings.Contains(format, "%v")) {
		formattedMsg := fmt.Sprintf(format, args...)
		r.logger.Error(formattedMsg)
	} else if len(args) > 0 {
		keyVals := make([]any, 0, len(args)*2)
		for i := 0; i < len(args); i++ {
			key := fmt.Sprintf("param%d", i)
			keyVals = append(keyVals, key, args[i])
		}
		r.logger.Error(format, keyVals...)
	} else {
		r.logger.Error(format)
	}
}

// DisplayWarning logs a warning message
func (r *Reporter) DisplayWarning(format string, args ...interface{}) {
	if len(args) > 0 && (strings.Contains(format, "%s") ||
		strings.Contains(format, "%d") ||
		strings.Contains(format, "%v")) {
		formattedMsg := fmt.Sprintf(format, args...)
		r.logger.Warn(formattedMsg)
	} else if len(args) > 0 {
		keyVals := make([]any, 0, len(args)*2)
		for i := 0; i < len(args); i++ {
			key := fmt.Sprintf("param%d", i)
			keyVals = append(keyVals, key, args[i])
		}
		r.logger.Warn(format, keyVals...)
	} else {
		r.logger.Warn(format)
	}
}

// DisplayInfo logs an information message
func (r *Reporter) DisplayInfo(format string, args ...interface{}) {
	if len(args) > 0 && (strings.Contains(format, "%s") ||
		strings.Contains(format, "%d") ||
		strings.Contains(format, "%v")) {
		formattedMsg := fmt.Sprintf(format, args...)
		r.logger.Info(formattedMsg)
	} else if len(args) > 0 {
		keyVals := make([]any, 0, len(args)*2)
		for i := 0; i < len(args); i++ {
			key := fmt.Sprintf("param%d", i)
			keyVals = append(keyVals, key, args[i])
		}
		r.logger.Info(format, keyVals...)
	} else {
		r.logger.Info(format)
	}
}
