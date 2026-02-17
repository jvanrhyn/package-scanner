package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/squarehole/package-scanner/pkg/tui"
	yaml "gopkg.in/yaml.v3"
)

// Config represents the application configuration
type DBConfig struct {
	Host         string `yaml:"host" json:"host"`
	Port         int    `yaml:"port" json:"port"`
	User         string `yaml:"user" json:"user"`
	Password     string `yaml:"password" json:"password"`
	PasswordFile string `yaml:"password_file" json:"password_file"`
	Name         string `yaml:"name" json:"name"`
	SSLMode      string `yaml:"sslmode" json:"sslmode"`
	Use          bool   `yaml:"use" json:"use"`
}

type LogConfig struct {
	ToFile     bool   `yaml:"to_file" json:"to_file"`
	FilePath   string `yaml:"file_path" json:"file_path"`
	MaxSize    int    `yaml:"max_size" json:"max_size"`
	MaxBackups int    `yaml:"max_backups" json:"max_backups"`
	MaxAge     int    `yaml:"max_age" json:"max_age"`
	Compress   bool   `yaml:"compress" json:"compress"`
	Level      string `yaml:"level" json:"level"`
	Format     string `yaml:"format" json:"format"`
}

type ScanConfig struct {
	PackageName      string `yaml:"package_name" json:"package_name"`
	PackageVersion   string `yaml:"package_version" json:"package_version"`
	PackageEcosystem string `yaml:"package_ecosystem" json:"package_ecosystem"`
	DirectoryPath    string `yaml:"directory_path" json:"directory_path"`
	FileExtension    string `yaml:"file_extension" json:"file_extension"`
	Concurrency      int    `yaml:"concurrency" json:"concurrency"`
}

type APIConfig struct {
	OSVAPI string `yaml:"osv_api" json:"osv_api"`
}

// Config represents the application configuration
type Config struct {
	Scan ScanConfig `yaml:"scan" json:"scan"`
	DB   DBConfig   `yaml:"db" json:"db"`
	Log  LogConfig  `yaml:"log" json:"log"`
	API  APIConfig  `yaml:"api" json:"api"`
}

// Default values
const (
	DefaultPackageName    = "Microsoft.AspNetCore.Identity"
	DefaultPackageVersion = "2.3.0"
	DefaultEcosystem      = "NuGet"
	DefaultConcurrency    = 5
	DefaultDBHost         = "localhost"
	DefaultDBPort         = 5432
	DefaultDBUser         = "postgres"
	DefaultDBName         = "package_scanner"
	DefaultDBSSLMode      = "disable"
	DefaultOSVAPI         = "https://api.osv.dev/v1/query"
	DefaultLogToFile      = true
	DefaultLogFilePath    = "logs/package-scanner.log"
	DefaultLogMaxSize     = 10
	DefaultLogMaxBackups  = 5
	DefaultLogMaxAge      = 30
	DefaultLogCompress    = true
	DefaultLogLevel       = "info"
	DefaultLogFormat      = "json"
)

// NewConfig creates a new configuration by parsing command-line flags
// and environment variables. It accepts an args array so it can be
// parsed and tested without relying on package-global flags.
func NewConfig(args []string) (*Config, error) {
	config := &Config{}

	// Use a FlagSet to avoid side effects in tests
	cmd := &cobra.Command{
		Use:   "package-scanner",
		Short: "Package Scanner",
		RunE: func(cmd *cobra.Command, args []string) error {
			return nil
		},
	}
	flags := cmd.Flags()
	// Define command line flags for OSV query
	packageVersion := flags.String("version", DefaultPackageVersion, "The package version to query")
	packageName := flags.String("package", DefaultPackageName, "The package name to query")
	packageEcosystem := flags.String("ecosystem", DefaultEcosystem, "The package ecosystem (npm, NuGet, PyPI, etc.)")

	// Define flags for directory scanning mode
	dirPath := flags.String("dir", "", "Directory path to scan for package files")
	fileExt := flags.String("ext", "", "File extension to scan for (e.g., nupkg, tgz)")
	concurrency := flags.Int("concurrency", DefaultConcurrency, "Number of concurrent API requests when scanning a directory")

	// Define database connection flags - use environment variables as defaults
	dbHost := flags.String("db-host", getEnvWithDefault("DB_HOST", DefaultDBHost), "PostgreSQL database host")
	dbPort := flags.Int("db-port", getEnvIntWithDefault("DB_PORT", DefaultDBPort), "PostgreSQL database port")
	dbUser := flags.String("db-user", getEnvWithDefault("DB_USER", DefaultDBUser), "PostgreSQL database user")
	dbPassword := flags.String("db-password", getEnvWithDefault("DB_PASSWORD", ""), "PostgreSQL database password")
	dbPasswordFile := flags.String("db-password-file", getEnvWithDefault("DB_PASSWORD_FILE", ""), "Path to a file containing the DB password, if preferred to env")
	dbName := flags.String("db-name", getEnvWithDefault("DB_NAME", DefaultDBName), "PostgreSQL database name")
	dbSSLMode := flags.String("db-sslmode", getEnvWithDefault("DB_SSL_MODE", DefaultDBSSLMode), "PostgreSQL SSL mode (disable, require, verify-ca, verify-full)")

	useDb := flags.Bool("save-db", getEnvBoolWithDefault("USE_DB", false), "Save results to PostgreSQL database")

	// API options
	osvAPI := flags.String("osv-api", getEnvWithDefault("OSV_API_URL", DefaultOSVAPI), "OSV API URL")

	// Config file
	configFilePath := flags.String("config-file", getEnvWithDefault("CONFIG_FILE", ""), "Path to YAML/JSON configuration file")

	// Logging options
	logToFile := flags.Bool("log-to-file", getEnvBoolWithDefault("LOG_TO_FILE", DefaultLogToFile), "Whether to log to file (in addition to stdout)")
	logFilePath := flags.String("log-file", getEnvWithDefault("LOG_FILE_PATH", DefaultLogFilePath), "Log file path")
	logMaxSize := flags.Int("log-max-size", getEnvIntWithDefault("LOG_MAX_SIZE", DefaultLogMaxSize), "Maximum size of log file in MB before rotation")
	logMaxBackups := flags.Int("log-max-backups", getEnvIntWithDefault("LOG_MAX_BACKUPS", DefaultLogMaxBackups), "Maximum number of log files to keep")
	logMaxAge := flags.Int("log-max-age", getEnvIntWithDefault("LOG_MAX_AGE", DefaultLogMaxAge), "Maximum age of log files in days")
	logCompress := flags.Bool("log-compress", getEnvBoolWithDefault("LOG_COMPRESS", DefaultLogCompress), "Whether to compress rotated logs")
	logLevel := flags.String("log-level", getEnvWithDefault("LOG_LEVEL", DefaultLogLevel), "Log level (debug, info, warn, error)")
	logFormat := flags.String("log-format", getEnvWithDefault("LOG_FORMAT", DefaultLogFormat), "Log format (json, text)")

	// Parse command line flags from provided args
	cmd.SetArgs(args)
	if err := cmd.Execute(); err != nil {
		return nil, err
	}

	// Track flags via cobra's flags API

	// Optional config file: If provided, merge it, but respecting which flags were changed
	var fileCfg Config
	if configFilePath != nil && *configFilePath != "" {
		// Read the file and unmarshal YAML
		path := *configFilePath
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("error reading config file %s: %w", path, err)
		}
		if err := yaml.Unmarshal(data, &fileCfg); err != nil {
			return nil, fmt.Errorf("error parsing config file %s: %w", path, err)
		}
	}

	// Set config from parsed flags
	// Scan settings - flag overrides file, else file overrides env/default
	if flags.Changed("package") {
		config.Scan.PackageName = strings.TrimSpace(*packageName)
	} else if fileCfg.Scan.PackageName != "" {
		config.Scan.PackageName = fileCfg.Scan.PackageName
	} else {
		config.Scan.PackageName = strings.TrimSpace(*packageName)
	}
	if flags.Changed("version") {
		config.Scan.PackageVersion = *packageVersion
	} else if fileCfg.Scan.PackageVersion != "" {
		config.Scan.PackageVersion = fileCfg.Scan.PackageVersion
	} else {
		config.Scan.PackageVersion = *packageVersion
	}
	if flags.Changed("ecosystem") {
		config.Scan.PackageEcosystem = *packageEcosystem
	} else if fileCfg.Scan.PackageEcosystem != "" {
		config.Scan.PackageEcosystem = fileCfg.Scan.PackageEcosystem
	} else {
		config.Scan.PackageEcosystem = *packageEcosystem
	}
	if flags.Changed("dir") {
		config.Scan.DirectoryPath = *dirPath
	} else if fileCfg.Scan.DirectoryPath != "" {
		config.Scan.DirectoryPath = fileCfg.Scan.DirectoryPath
	} else {
		config.Scan.DirectoryPath = *dirPath
	}
	if flags.Changed("ext") {
		config.Scan.FileExtension = *fileExt
	} else if fileCfg.Scan.FileExtension != "" {
		config.Scan.FileExtension = fileCfg.Scan.FileExtension
	} else {
		config.Scan.FileExtension = *fileExt
	}
	if flags.Changed("concurrency") {
		config.Scan.Concurrency = *concurrency
	} else if fileCfg.Scan.Concurrency != 0 {
		config.Scan.Concurrency = fileCfg.Scan.Concurrency
	} else {
		config.Scan.Concurrency = *concurrency
	}
	if flags.Changed("db-host") {
		config.DB.Host = *dbHost
	} else if fileCfg.DB.Host != "" {
		config.DB.Host = fileCfg.DB.Host
	} else {
		config.DB.Host = *dbHost
	}
	if flags.Changed("db-port") {
		config.DB.Port = *dbPort
	} else if fileCfg.DB.Port != 0 {
		config.DB.Port = fileCfg.DB.Port
	} else {
		config.DB.Port = *dbPort
	}
	if flags.Changed("db-user") {
		config.DB.User = *dbUser
	} else if fileCfg.DB.User != "" {
		config.DB.User = fileCfg.DB.User
	} else {
		config.DB.User = *dbUser
	}
	// DB password handling: CLI > file content > env/default
	if flags.Changed("db-password") {
		config.DB.Password = *dbPassword
	} else if flags.Changed("db-password-file") {
		content, err := os.ReadFile(*dbPasswordFile)
		if err != nil {
			return nil, fmt.Errorf("error reading db-password-file: %w", err)
		}
		config.DB.Password = strings.TrimSpace(string(content))
	} else if fileCfg.DB.Password != "" {
		config.DB.Password = fileCfg.DB.Password
	} else if fileCfg.DB.PasswordFile != "" {
		content, err := os.ReadFile(fileCfg.DB.PasswordFile)
		if err != nil {
			return nil, fmt.Errorf("error reading db-password-file from config file: %w", err)
		}
		config.DB.Password = strings.TrimSpace(string(content))
	} else {
		config.DB.Password = *dbPassword
	}
	if flags.Changed("db-name") {
		config.DB.Name = *dbName
	} else if fileCfg.DB.Name != "" {
		config.DB.Name = fileCfg.DB.Name
	} else {
		config.DB.Name = *dbName
	}
	if flags.Changed("db-sslmode") {
		config.DB.SSLMode = *dbSSLMode
	} else if fileCfg.DB.SSLMode != "" {
		config.DB.SSLMode = fileCfg.DB.SSLMode
	} else {
		config.DB.SSLMode = *dbSSLMode
	}
	// DB use flag
	if flags.Changed("save-db") {
		config.DB.Use = *useDb
	} else {
		if fileCfg.DB.Use {
			config.DB.Use = fileCfg.DB.Use
		} else {
			config.DB.Use = *useDb
		}
	}
	if flags.Changed("osv-api") {
		config.API.OSVAPI = *osvAPI
	} else if fileCfg.API.OSVAPI != "" {
		config.API.OSVAPI = fileCfg.API.OSVAPI
	} else {
		config.API.OSVAPI = *osvAPI
	}
	// Logging
	if flags.Changed("log-to-file") {
		config.Log.ToFile = *logToFile
	} else if fileCfg.Log.ToFile {
		config.Log.ToFile = fileCfg.Log.ToFile
	} else {
		config.Log.ToFile = *logToFile
	}
	if flags.Changed("log-file") {
		config.Log.FilePath = *logFilePath
	} else if fileCfg.Log.FilePath != "" {
		config.Log.FilePath = fileCfg.Log.FilePath
	} else if *logFilePath == DefaultLogFilePath {
		config.Log.FilePath = filepath.Clean(DefaultLogFilePath)
	} else {
		config.Log.FilePath = *logFilePath
	}
	if flags.Changed("log-max-size") {
		config.Log.MaxSize = *logMaxSize
	} else if fileCfg.Log.MaxSize != 0 {
		config.Log.MaxSize = fileCfg.Log.MaxSize
	} else {
		config.Log.MaxSize = *logMaxSize
	}
	if flags.Changed("log-max-backups") {
		config.Log.MaxBackups = *logMaxBackups
	} else if fileCfg.Log.MaxBackups != 0 {
		config.Log.MaxBackups = fileCfg.Log.MaxBackups
	} else {
		config.Log.MaxBackups = *logMaxBackups
	}
	if flags.Changed("log-max-age") {
		config.Log.MaxAge = *logMaxAge
	} else if fileCfg.Log.MaxAge != 0 {
		config.Log.MaxAge = fileCfg.Log.MaxAge
	} else {
		config.Log.MaxAge = *logMaxAge
	}
	if flags.Changed("log-compress") {
		config.Log.Compress = *logCompress
	} else if fileCfg.Log.Compress {
		config.Log.Compress = fileCfg.Log.Compress
	} else {
		config.Log.Compress = *logCompress
	}
	if flags.Changed("log-level") {
		config.Log.Level = *logLevel
	} else if fileCfg.Log.Level != "" {
		config.Log.Level = fileCfg.Log.Level
	} else {
		config.Log.Level = *logLevel
	}
	if flags.Changed("log-format") {
		config.Log.Format = *logFormat
	} else if fileCfg.Log.Format != "" {
		config.Log.Format = fileCfg.Log.Format
	} else {
		config.Log.Format = *logFormat
	}

	// Run validations
	if err := config.Validate(); err != nil {
		return nil, err
	}

	return config, nil
}

// NewConfigFromCobra builds a Config from an existing cobra.Command (flags)
func NewConfigFromCobra(cmd *cobra.Command) (*Config, error) {
	flags := cmd.Flags()
	config := &Config{}

	// Build a minimal fileCfg from provided --config-file
	configFilePath, _ := flags.GetString("config-file")
	var fileCfg Config
	if configFilePath != "" {
		data, err := os.ReadFile(configFilePath)
		if err != nil {
			return nil, fmt.Errorf("error reading config file %s: %w", configFilePath, err)
		}
		if err := yaml.Unmarshal(data, &fileCfg); err != nil {
			return nil, fmt.Errorf("error parsing config file %s: %w", configFilePath, err)
		}
	}

	// Read CLI flags (get values); precedence flags > config file > env/default
	_package, _ := flags.GetString("package")
	if flags.Changed("package") {
		config.Scan.PackageName = strings.TrimSpace(_package)
	} else if fileCfg.Scan.PackageName != "" {
		config.Scan.PackageName = fileCfg.Scan.PackageName
	} else {
		config.Scan.PackageName = _package
	}
	_version, _ := flags.GetString("version")
	if flags.Changed("version") {
		config.Scan.PackageVersion = _version
	} else if fileCfg.Scan.PackageVersion != "" {
		config.Scan.PackageVersion = fileCfg.Scan.PackageVersion
	} else {
		config.Scan.PackageVersion = _version
	}
	_ecosystem, _ := flags.GetString("ecosystem")
	if flags.Changed("ecosystem") {
		config.Scan.PackageEcosystem = _ecosystem
	} else if fileCfg.Scan.PackageEcosystem != "" {
		config.Scan.PackageEcosystem = fileCfg.Scan.PackageEcosystem
	} else {
		config.Scan.PackageEcosystem = _ecosystem
	}
	_dir, _ := flags.GetString("dir")
	if flags.Changed("dir") {
		config.Scan.DirectoryPath = _dir
	} else if fileCfg.Scan.DirectoryPath != "" {
		config.Scan.DirectoryPath = fileCfg.Scan.DirectoryPath
	} else {
		config.Scan.DirectoryPath = _dir
	}
	_ext, _ := flags.GetString("ext")
	if flags.Changed("ext") {
		config.Scan.FileExtension = _ext
	} else if fileCfg.Scan.FileExtension != "" {
		config.Scan.FileExtension = fileCfg.Scan.FileExtension
	} else {
		config.Scan.FileExtension = _ext
	}
	_concurrency, _ := flags.GetInt("concurrency")
	if flags.Changed("concurrency") {
		config.Scan.Concurrency = _concurrency
	} else if fileCfg.Scan.Concurrency != 0 {
		config.Scan.Concurrency = fileCfg.Scan.Concurrency
	} else {
		config.Scan.Concurrency = _concurrency
	}

	// DB
	_dbHost, _ := flags.GetString("db-host")
	if flags.Changed("db-host") {
		config.DB.Host = _dbHost
	} else if fileCfg.DB.Host != "" {
		config.DB.Host = fileCfg.DB.Host
	} else {
		config.DB.Host = _dbHost
	}
	_dbPort, _ := flags.GetInt("db-port")
	if flags.Changed("db-port") {
		config.DB.Port = _dbPort
	} else if fileCfg.DB.Port != 0 {
		config.DB.Port = fileCfg.DB.Port
	} else {
		config.DB.Port = _dbPort
	}
	_dbUser, _ := flags.GetString("db-user")
	if flags.Changed("db-user") {
		config.DB.User = _dbUser
	} else if fileCfg.DB.User != "" {
		config.DB.User = fileCfg.DB.User
	} else {
		config.DB.User = _dbUser
	}
	_dbPassword, _ := flags.GetString("db-password")
	_dbPasswordFile, _ := flags.GetString("db-password-file")
	switch {
	case flags.Changed("db-password"):
		config.DB.Password = _dbPassword
	case flags.Changed("db-password-file"):
		content, err := os.ReadFile(_dbPasswordFile)
		if err != nil {
			return nil, fmt.Errorf("error reading db-password-file: %w", err)
		}
		config.DB.Password = strings.TrimSpace(string(content))
	case fileCfg.DB.Password != "":
		config.DB.Password = fileCfg.DB.Password
	case fileCfg.DB.PasswordFile != "":
		content, err := os.ReadFile(fileCfg.DB.PasswordFile)
		if err != nil {
			return nil, fmt.Errorf("error reading db-password-file from config file: %w", err)
		}
		config.DB.Password = strings.TrimSpace(string(content))
	default:
		config.DB.Password = _dbPassword
	}
	_dbName, _ := flags.GetString("db-name")
	if flags.Changed("db-name") {
		config.DB.Name = _dbName
	} else if fileCfg.DB.Name != "" {
		config.DB.Name = fileCfg.DB.Name
	} else {
		config.DB.Name = _dbName
	}
	_dbSSL, _ := flags.GetString("db-sslmode")
	if flags.Changed("db-sslmode") {
		config.DB.SSLMode = _dbSSL
	} else if fileCfg.DB.SSLMode != "" {
		config.DB.SSLMode = fileCfg.DB.SSLMode
	} else {
		config.DB.SSLMode = _dbSSL
	}
	if flags.Changed("save-db") {
		_use, _ := flags.GetBool("save-db")
		config.DB.Use = _use
	} else if fileCfg.DB.Use {
		config.DB.Use = fileCfg.DB.Use
	} else {
		_use, _ := flags.GetBool("save-db")
		config.DB.Use = _use
	}

	// API
	_osvAPI, _ := flags.GetString("osv-api")
	if flags.Changed("osv-api") {
		config.API.OSVAPI = _osvAPI
	} else if fileCfg.API.OSVAPI != "" {
		config.API.OSVAPI = fileCfg.API.OSVAPI
	} else {
		config.API.OSVAPI = _osvAPI
	}

	// Logging
	_logToFile, _ := flags.GetBool("log-to-file")
	if flags.Changed("log-to-file") {
		config.Log.ToFile = _logToFile
	} else if fileCfg.Log.ToFile {
		config.Log.ToFile = fileCfg.Log.ToFile
	} else {
		config.Log.ToFile = _logToFile
	}
	_logFilePath, _ := flags.GetString("log-file")
	if flags.Changed("log-file") {
		config.Log.FilePath = _logFilePath
	} else if fileCfg.Log.FilePath != "" {
		config.Log.FilePath = fileCfg.Log.FilePath
	} else if _logFilePath == DefaultLogFilePath {
		config.Log.FilePath = filepath.Clean(DefaultLogFilePath)
	} else {
		config.Log.FilePath = _logFilePath
	}
	_logMaxSize, _ := flags.GetInt("log-max-size")
	if flags.Changed("log-max-size") {
		config.Log.MaxSize = _logMaxSize
	} else if fileCfg.Log.MaxSize != 0 {
		config.Log.MaxSize = fileCfg.Log.MaxSize
	} else {
		config.Log.MaxSize = _logMaxSize
	}
	_logMaxBackups, _ := flags.GetInt("log-max-backups")
	if flags.Changed("log-max-backups") {
		config.Log.MaxBackups = _logMaxBackups
	} else if fileCfg.Log.MaxBackups != 0 {
		config.Log.MaxBackups = fileCfg.Log.MaxBackups
	} else {
		config.Log.MaxBackups = _logMaxBackups
	}
	_logMaxAge, _ := flags.GetInt("log-max-age")
	if flags.Changed("log-max-age") {
		config.Log.MaxAge = _logMaxAge
	} else if fileCfg.Log.MaxAge != 0 {
		config.Log.MaxAge = fileCfg.Log.MaxAge
	} else {
		config.Log.MaxAge = _logMaxAge
	}
	_logCompress, _ := flags.GetBool("log-compress")
	if flags.Changed("log-compress") {
		config.Log.Compress = _logCompress
	} else if fileCfg.Log.Compress {
		config.Log.Compress = fileCfg.Log.Compress
	} else {
		config.Log.Compress = _logCompress
	}
	_logLevel, _ := flags.GetString("log-level")
	if flags.Changed("log-level") {
		config.Log.Level = _logLevel
	} else if fileCfg.Log.Level != "" {
		config.Log.Level = fileCfg.Log.Level
	} else {
		config.Log.Level = _logLevel
	}
	_logFormat, _ := flags.GetString("log-format")
	if flags.Changed("log-format") {
		config.Log.Format = _logFormat
	} else if fileCfg.Log.Format != "" {
		config.Log.Format = fileCfg.Log.Format
	} else {
		config.Log.Format = _logFormat
	}

	if err := config.Validate(); err != nil {
		return nil, err
	}
	return config, nil
}

// getEnvWithDefault gets an environment variable or returns a default value if not set
func getEnvWithDefault(key, defaultValue string) string {
	if val, ok := os.LookupEnv(key); ok {
		return strings.TrimSpace(val)
	}
	return defaultValue
}

// getEnvIntWithDefault gets an environment variable as an int or returns a default value if not set
func getEnvIntWithDefault(key string, defaultValue int) int {
	if valStr, ok := os.LookupEnv(key); ok {
		valStr = strings.TrimSpace(valStr)
		value, err := strconv.Atoi(valStr)
		if err == nil {
			return value
		}
		// ignore parse error and fallthrough to default
	}
	return defaultValue
}

// getEnvBoolWithDefault gets an environment variable as a bool or returns a default value if not set
func getEnvBoolWithDefault(key string, defaultValue bool) bool {
	if valStr, ok := os.LookupEnv(key); ok {
		valStr = strings.TrimSpace(valStr)
		value, err := strconv.ParseBool(valStr)
		if err == nil {
			return value
		}
		// ignore parse error and fallthrough to default
	}
	return defaultValue
}

// Validate validates the config and returns an error when invalid
func (c *Config) Validate() error {
	var errs []error
	if err := c.Scan.Validate(); err != nil {
		errs = append(errs, err)
	}
	if err := c.DB.Validate(); err != nil {
		errs = append(errs, err)
	}
	if err := c.Log.Validate(); err != nil {
		errs = append(errs, err)
	}
	if err := c.API.Validate(); err != nil {
		errs = append(errs, err)
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	return nil
}

// Validate validates the scan options
func (s *ScanConfig) Validate() error {
	if s.DirectoryPath == "" && s.PackageName == "" {
		return errors.New("either --dir or --package must be set")
	}
	if s.DirectoryPath != "" && s.FileExtension == "" {
		return errors.New("file extension must be set when scanning a directory")
	}
	if s.Concurrency <= 0 {
		return errors.New("concurrency must be > 0")
	}
	return nil
}

// Validate validates the database options
func (d *DBConfig) Validate() error {
	if !d.Use {
		return nil
	}
	if d.Port <= 0 || d.Port > 65535 {
		return fmt.Errorf("invalid db-port: %d", d.Port)
	}
	if d.Host == "" {
		return errors.New("db host is required when db.use is true")
	}
	if d.User == "" {
		return errors.New("db user is required when db.use is true")
	}
	if d.Name == "" {
		return errors.New("db name is required when db.use is true")
	}
	return nil
}

// Validate validates log config
func (l *LogConfig) Validate() error {
	lf := strings.ToLower(l.Format)
	if lf != "json" && lf != "text" {
		return fmt.Errorf("invalid log-format: %s", l.Format)
	}
	ll := strings.ToLower(l.Level)
	switch ll {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("invalid log-level: %s", l.Level)
	}
	if l.ToFile && l.FilePath == "" {
		return errors.New("log file path is required when log-to-file is true")
	}
	return nil
}

// Validate validates API config
func (a *APIConfig) Validate() error {
	if a.OSVAPI == "" {
		return errors.New("osv api url must be provided")
	}
	return nil
}

// ConvertTUIConfigToCLIConfig converts a TUI AppConfig to a CLI Config
func ConvertTUIConfigToCLIConfig(tuiConfig *tui.AppConfig) *Config {
	config := &Config{
		Log: LogConfig{
			ToFile:     tuiConfig.LogToFile,
			FilePath:   tuiConfig.LogFilePath,
			MaxSize:    tuiConfig.LogMaxSize,
			MaxBackups: tuiConfig.LogMaxBackups,
			MaxAge:     tuiConfig.LogMaxAge,
			Compress:   tuiConfig.LogCompress,
			Level:      tuiConfig.LogLevel,
			Format:     tuiConfig.LogFormat,
		},
		DB: DBConfig{
			Host:     tuiConfig.DBHost,
			Port:     tuiConfig.DBPort,
			User:     tuiConfig.DBUser,
			Password: tuiConfig.DBPassword,
			Name:     tuiConfig.DBName,
			SSLMode:  tuiConfig.DBSSLMode,
			Use:      tuiConfig.UseDB,
		},
	}

	if tuiConfig.Mode == tui.SinglePackageMode {
		config.Scan.PackageName = tuiConfig.PackageName
		config.Scan.PackageVersion = tuiConfig.PackageVersion
		config.Scan.PackageEcosystem = tuiConfig.PackageEcosystem
		config.Scan.DirectoryPath = ""
		config.Scan.FileExtension = ""
	} else {
		config.Scan.DirectoryPath = tuiConfig.DirectoryPath
		config.Scan.FileExtension = tuiConfig.FileExtension
		config.Scan.Concurrency = tuiConfig.Concurrency
	}

	return config
}
