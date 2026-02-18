package cmd

import (
	"os"

	"github.com/spf13/cobra"
	"github.com/squarehole/package-scanner/pkg/cli"
)

var rootCmd = &cobra.Command{
	Use:   "package-scanner",
	Short: "Package Scanner CLI",
	Long: `Package Scanner scans packages and directories for known vulnerabilities
using the OSV (Open Source Vulnerabilities) database.

Use a subcommand to get started:
  package-scanner scan   - Run a vulnerability scan
  package-scanner tui    - Start the interactive TUI
  package-scanner report - View saved scan results
  package-scanner version - Show version information`,
}

// Execute runs the root command
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func init() {
	flags := rootCmd.PersistentFlags()

	// Scan / package selection
	flags.StringP("package", "p", cli.DefaultPackageName, "The package name to query")
	flags.StringP("version", "v", cli.DefaultPackageVersion, "The package version to query")
	flags.String("ecosystem", cli.DefaultEcosystem, "The package ecosystem")
	flags.String("dir", "", "Directory path to scan for package files")
	flags.String("ext", "", "File extension to scan for (e.g., nupkg, tgz)")
	flags.Int("concurrency", cli.DefaultConcurrency, "Number of concurrent API requests when scanning a directory")

	// Database
	flags.String("db-host", cli.DefaultDBHost, "PostgreSQL host")
	flags.Int("db-port", cli.DefaultDBPort, "PostgreSQL port")
	flags.String("db-user", cli.DefaultDBUser, "PostgreSQL user")
	flags.String("db-password", "", "PostgreSQL password")
	flags.String("db-password-file", "", "Path to a file containing the DB password")
	flags.String("db-name", cli.DefaultDBName, "PostgreSQL database name")
	flags.String("db-sslmode", cli.DefaultDBSSLMode, "PostgreSQL SSL mode")
	flags.Bool("save-db", false, "Save results to PostgreSQL database")

	// Logging
	flags.Bool("log-to-file", cli.DefaultLogToFile, "Log to a file (in addition to stdout)")
	flags.String("log-file", cli.DefaultLogFilePath, "Log file path")
	flags.Int("log-max-size", cli.DefaultLogMaxSize, "Maximum log size in MB")
	flags.Int("log-max-backups", cli.DefaultLogMaxBackups, "Maximum number of log backups")
	flags.Int("log-max-age", cli.DefaultLogMaxAge, "Maximum log file age in days")
	flags.Bool("log-compress", cli.DefaultLogCompress, "Whether to compress rotated logs")
	flags.String("log-level", cli.DefaultLogLevel, "Log level (debug, info, warn, error)")
	flags.String("log-format", cli.DefaultLogFormat, "Log format (json, text)")

	// API
	flags.String("osv-api", cli.DefaultOSVAPI, "OSV API URL")

	// Config file
	flags.String("config-file", "", "Path to config YAML file")
}
