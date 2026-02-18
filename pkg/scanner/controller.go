package scanner

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"sync/atomic"

	"github.com/squarehole/package-scanner/pkg/cli"
	"github.com/squarehole/package-scanner/pkg/db"
	"github.com/squarehole/package-scanner/pkg/osv"
	"github.com/squarehole/package-scanner/pkg/reporting"
)

// Controller handles the package scanning operations
type Controller struct {
	config     *cli.Config
	osvClient  *osv.Client
	reporter   *reporting.Reporter
	dbInstance *db.PostgresDB
	logger     *slog.Logger
}

// NewController creates a new scanner controller.
// Returns an error instead of calling os.Exit so callers can handle failures.
func NewController(config *cli.Config) (*Controller, error) {
	logger := slog.Default()

	controller := &Controller{
		config:    config,
		osvClient: osv.NewClient(config.API.OSVAPI),
		reporter:  reporting.NewReporter(logger),
		logger:    logger,
	}

	// Initialize database if needed
	if config.DB.Use {
		dbConfig := db.Config{
			Host:     config.DB.Host,
			Port:     config.DB.Port,
			User:     config.DB.User,
			Password: config.DB.Password,
			DBName:   config.DB.Name,
			SSLMode:  config.DB.SSLMode,
		}

		var err error
		controller.dbInstance, err = db.NewPostgresDB(dbConfig)
		if err != nil {
			return nil, fmt.Errorf("error connecting to PostgreSQL: %w", err)
		}

		// Initialize the database schema
		if err := controller.dbInstance.InitializeSchema(); err != nil {
			controller.dbInstance.Close()
			return nil, fmt.Errorf("error initializing database schema: %w", err)
		}
	}

	return controller, nil
}

// Close cleans up resources
func (c *Controller) Close() {
	if c.dbInstance != nil {
		c.dbInstance.Close()
	}
}

// Run executes the scanning operation based on the current configuration.
// It accepts a context for cancellation support.
func (c *Controller) Run(ctx context.Context) error {
	if c.config.Scan.DirectoryPath != "" && c.config.Scan.FileExtension != "" {
		return c.runDirectoryScan(ctx)
	}
	return c.runSinglePackageScan(ctx)
}

// runSinglePackageScan performs a vulnerability check on a single package
func (c *Controller) runSinglePackageScan(ctx context.Context) error {
	c.logger.Info("Querying OSV API for package",
		"name", c.config.Scan.PackageName,
		"version", c.config.Scan.PackageVersion,
		"ecosystem", c.config.Scan.PackageEcosystem)

	results, body, err := c.osvClient.QueryPackage(ctx,
		c.config.Scan.PackageName,
		c.config.Scan.PackageVersion,
		c.config.Scan.PackageEcosystem,
	)
	if err != nil {
		return fmt.Errorf("error checking package vulnerabilities: %w", err)
	}

	// Display structured log results
	c.reporter.DisplayResults(results, c.config.Scan.PackageName)

	// Display human-readable table to stderr
	c.reporter.PrintVulnerabilityTable(results, c.config.Scan.PackageName)

	// Save to database if requested AND vulnerabilities were found
	if c.config.DB.Use && c.dbInstance != nil && len(results.Vulnerabilities) > 0 {
		err = c.dbInstance.SaveVulnerabilityResults(ctx,
			c.config.Scan.PackageName,
			c.config.Scan.PackageEcosystem,
			c.config.Scan.PackageVersion,
			results.Vulnerabilities,
			body,
		)
		if err != nil {
			return fmt.Errorf("error saving results to database: %w", err)
		}

		c.logger.Info("Results saved to database",
			"packageName", c.config.Scan.PackageName,
			"vulnerabilitiesCount", len(results.Vulnerabilities))
	} else if c.config.DB.Use && len(results.Vulnerabilities) == 0 {
		c.logger.Info("No vulnerabilities found. Nothing saved to database.")
	}

	// Write raw response to file with restricted permissions (owner read/write only)
	err = os.WriteFile("api_response.json", body, 0600)
	if err != nil {
		c.logger.Warn("Could not write API response to file", "error", err)
	} else {
		c.logger.Info("Raw API response written to api_response.json")
	}

	return nil
}

// runDirectoryScan scans a directory for packages and checks their vulnerabilities
func (c *Controller) runDirectoryScan(ctx context.Context) error {
	c.reporter.DisplayDirectoryScanStart(c.config.Scan.DirectoryPath, c.config.Scan.FileExtension)

	packageScanner := NewPackageScanner(c.config.Scan.FileExtension, c.config.Scan.PackageEcosystem, c.logger)

	packages, err := packageScanner.ScanDirectory(c.config.Scan.DirectoryPath)
	if err != nil {
		return fmt.Errorf("error scanning directory: %w", err)
	}

	c.reporter.DisplayPackagesFound(len(packages))

	// Progress counter
	var completed atomic.Int64
	totalPackages := len(packages)

	// Track total vulnerabilities for summary
	var totalVulns atomic.Int64

	// Create a semaphore to limit concurrency
	sem := make(chan bool, c.config.Scan.Concurrency)
	var wg sync.WaitGroup
	var scanErr error
	var errMu sync.Mutex

	// Process each package file
	for _, pkg := range packages {
		// Check for context cancellation before launching goroutine
		select {
		case <-ctx.Done():
			c.logger.Warn("Scan cancelled", "reason", ctx.Err())
			wg.Wait()
			return ctx.Err()
		default:
		}

		wg.Add(1)
		sem <- true // Acquire semaphore

		go func(pkg PackageInfo) {
			defer wg.Done()
			defer func() { <-sem }() // Release semaphore

			c.reporter.DisplayPackageScanStart(pkg.Name, pkg.Version, pkg.Ecosystem)

			results, body, err := c.osvClient.QueryPackage(ctx, pkg.Name, pkg.Version, pkg.Ecosystem)
			if err != nil {
				c.reporter.DisplayError("Error checking %s@%s: %v", pkg.Name, pkg.Version, err)
				errMu.Lock()
				scanErr = err
				errMu.Unlock()
				return
			}

			// Display results
			c.reporter.DisplayResults(results, pkg.Name)
			totalVulns.Add(int64(len(results.Vulnerabilities)))

			// Save to database if requested AND vulnerabilities were found
			if c.config.DB.Use && c.dbInstance != nil && len(results.Vulnerabilities) > 0 {
				err = c.dbInstance.SaveVulnerabilityResults(ctx,
					pkg.Name,
					pkg.Ecosystem,
					pkg.Version,
					results.Vulnerabilities,
					body,
				)
				if err != nil {
					c.reporter.DisplayError("Error saving results to database for %s: %v", pkg.Name, err)
				} else {
					c.reporter.DisplayInfo("Results for %s@%s saved to database.", pkg.Name, pkg.Version)
				}
			} else if c.config.DB.Use && len(results.Vulnerabilities) == 0 {
				c.reporter.DisplayInfo("No vulnerabilities found for %s@%s. Nothing saved to database.", pkg.Name, pkg.Version)
			}

			// Progress indicator
			done := completed.Add(1)
			c.logger.Info("Progress", "completed", done, "total", totalPackages)
		}(pkg)
	}

	wg.Wait()

	// Display human-readable summary to stderr
	c.reporter.PrintScanSummary(totalPackages, int(totalVulns.Load()))

	if scanErr != nil {
		return fmt.Errorf("one or more packages had scan errors (last: %w)", scanErr)
	}

	return nil
}
