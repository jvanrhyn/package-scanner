package cli

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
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
	DefaultPackageName    = "" // No default — user must provide a package or directory
	DefaultPackageVersion = ""
	DefaultEcosystem      = "NuGet"
	DefaultConcurrency    = 5
	DefaultDBHost         = "localhost"
	DefaultDBPort         = 5432
	DefaultDBUser         = "postgres"
	DefaultDBName         = "package_scanner"
	DefaultDBSSLMode      = "require" // Secure by default; use "disable" only explicitly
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

// resolveString returns the appropriate string value based on precedence:
// CLI flag (if changed) > config file > default (from flag)
func resolveString(flags *pflag.FlagSet, flagName string, fileVal string) string {
	flagVal, _ := flags.GetString(flagName)
	if flags.Changed(flagName) {
		return strings.TrimSpace(flagVal)
	}
	if fileVal != "" {
		return fileVal
	}
	return flagVal
}

// resolveInt returns the appropriate int value based on precedence
func resolveInt(flags *pflag.FlagSet, flagName string, fileVal int) int {
	flagVal, _ := flags.GetInt(flagName)
	if flags.Changed(flagName) {
		return flagVal
	}
	if fileVal != 0 {
		return fileVal
	}
	return flagVal
}

// resolveBool returns the appropriate bool value based on precedence
func resolveBool(flags *pflag.FlagSet, flagName string, fileVal bool) bool {
	flagVal, _ := flags.GetBool(flagName)
	if flags.Changed(flagName) {
		return flagVal
	}
	if fileVal {
		return fileVal
	}
	return flagVal
}

// resolveDBPassword resolves the database password using the precedence:
// --db-password flag > --db-password-file flag > config file password > config file password_file > env default
func resolveDBPassword(flags *pflag.FlagSet, fileCfg DBConfig) (string, error) {
	if flags.Changed("db-password") {
		pw, _ := flags.GetString("db-password")
		return pw, nil
	}

	if flags.Changed("db-password-file") {
		path, _ := flags.GetString("db-password-file")
		content, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("error reading db-password-file: %w", err)
		}
		return strings.TrimSpace(string(content)), nil
	}

	if fileCfg.Password != "" {
		return fileCfg.Password, nil
	}

	if fileCfg.PasswordFile != "" {
		content, err := os.ReadFile(fileCfg.PasswordFile)
		if err != nil {
			return "", fmt.Errorf("error reading db-password-file from config file: %w", err)
		}
		return strings.TrimSpace(string(content)), nil
	}

	pw, _ := flags.GetString("db-password")
	return pw, nil
}

// loadConfigFile reads and parses a YAML config file if the path is non-empty
func loadConfigFile(path string) (Config, error) {
	var cfg Config
	if path == "" {
		return cfg, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, fmt.Errorf("error reading config file %s: %w", path, err)
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("error parsing config file %s: %w", path, err)
	}
	return cfg, nil
}

// mergeFlags populates a Config from flags and a file-based Config using precedence rules
func mergeFlags(flags *pflag.FlagSet, fileCfg Config) (*Config, error) {
	config := &Config{}

	// Scan
	config.Scan.PackageName = resolveString(flags, "package", fileCfg.Scan.PackageName)
	config.Scan.PackageVersion = resolveString(flags, "version", fileCfg.Scan.PackageVersion)
	config.Scan.PackageEcosystem = resolveString(flags, "ecosystem", fileCfg.Scan.PackageEcosystem)
	config.Scan.DirectoryPath = resolveString(flags, "dir", fileCfg.Scan.DirectoryPath)
	config.Scan.FileExtension = resolveString(flags, "ext", fileCfg.Scan.FileExtension)
	config.Scan.Concurrency = resolveInt(flags, "concurrency", fileCfg.Scan.Concurrency)

	// DB
	config.DB.Host = resolveString(flags, "db-host", fileCfg.DB.Host)
	config.DB.Port = resolveInt(flags, "db-port", fileCfg.DB.Port)
	config.DB.User = resolveString(flags, "db-user", fileCfg.DB.User)
	config.DB.Name = resolveString(flags, "db-name", fileCfg.DB.Name)
	config.DB.SSLMode = resolveString(flags, "db-sslmode", fileCfg.DB.SSLMode)
	config.DB.Use = resolveBool(flags, "save-db", fileCfg.DB.Use)

	pw, err := resolveDBPassword(flags, fileCfg.DB)
	if err != nil {
		return nil, err
	}
	config.DB.Password = pw

	// API
	config.API.OSVAPI = resolveString(flags, "osv-api", fileCfg.API.OSVAPI)

	// Logging
	config.Log.ToFile = resolveBool(flags, "log-to-file", fileCfg.Log.ToFile)
	config.Log.FilePath = resolveString(flags, "log-file", fileCfg.Log.FilePath)
	config.Log.MaxSize = resolveInt(flags, "log-max-size", fileCfg.Log.MaxSize)
	config.Log.MaxBackups = resolveInt(flags, "log-max-backups", fileCfg.Log.MaxBackups)
	config.Log.MaxAge = resolveInt(flags, "log-max-age", fileCfg.Log.MaxAge)
	config.Log.Compress = resolveBool(flags, "log-compress", fileCfg.Log.Compress)
	config.Log.Level = resolveString(flags, "log-level", fileCfg.Log.Level)
	config.Log.Format = resolveString(flags, "log-format", fileCfg.Log.Format)

	// Normalize log file path
	if config.Log.FilePath != "" {
		config.Log.FilePath = filepath.Clean(config.Log.FilePath)
	}

	if err := config.Validate(); err != nil {
		return nil, err
	}

	return config, nil
}

// NewConfig creates a new configuration by parsing command-line flags
// and environment variables. It accepts an args array so it can be
// parsed and tested without relying on package-global flags.
func NewConfig(args []string) (*Config, error) {
	// Use a FlagSet to avoid side effects in tests
	cmd := &cobra.Command{
		Use:   "package-scanner",
		Short: "Package Scanner",
		RunE: func(cmd *cobra.Command, args []string) error {
			return nil
		},
	}
	flags := cmd.Flags()

	// Scan / package selection
	flags.String("package", DefaultPackageName, "The package name to query")
	flags.String("version", DefaultPackageVersion, "The package version to query")
	flags.String("ecosystem", DefaultEcosystem, "The package ecosystem (npm, NuGet, PyPI, etc.)")
	flags.String("dir", "", "Directory path to scan for package files")
	flags.String("ext", "", "File extension to scan for (e.g., nupkg, tgz)")
	flags.Int("concurrency", DefaultConcurrency, "Number of concurrent API requests when scanning a directory")

	// Database
	flags.String("db-host", getEnvWithDefault("DB_HOST", DefaultDBHost), "PostgreSQL database host")
	flags.Int("db-port", getEnvIntWithDefault("DB_PORT", DefaultDBPort), "PostgreSQL database port")
	flags.String("db-user", getEnvWithDefault("DB_USER", DefaultDBUser), "PostgreSQL database user")
	flags.String("db-password", getEnvWithDefault("DB_PASSWORD", ""), "PostgreSQL database password")
	flags.String("db-password-file", getEnvWithDefault("DB_PASSWORD_FILE", ""), "Path to a file containing the DB password")
	flags.String("db-name", getEnvWithDefault("DB_NAME", DefaultDBName), "PostgreSQL database name")
	flags.String("db-sslmode", getEnvWithDefault("DB_SSL_MODE", DefaultDBSSLMode), "PostgreSQL SSL mode (disable, require, verify-ca, verify-full)")
	flags.Bool("save-db", getEnvBoolWithDefault("USE_DB", false), "Save results to PostgreSQL database")

	// API
	flags.String("osv-api", getEnvWithDefault("OSV_API_URL", DefaultOSVAPI), "OSV API URL")

	// Config file
	flags.String("config-file", getEnvWithDefault("CONFIG_FILE", ""), "Path to YAML/JSON configuration file")

	// Logging
	flags.Bool("log-to-file", getEnvBoolWithDefault("LOG_TO_FILE", DefaultLogToFile), "Whether to log to file")
	flags.String("log-file", getEnvWithDefault("LOG_FILE_PATH", DefaultLogFilePath), "Log file path")
	flags.Int("log-max-size", getEnvIntWithDefault("LOG_MAX_SIZE", DefaultLogMaxSize), "Maximum log size in MB")
	flags.Int("log-max-backups", getEnvIntWithDefault("LOG_MAX_BACKUPS", DefaultLogMaxBackups), "Maximum log backups")
	flags.Int("log-max-age", getEnvIntWithDefault("LOG_MAX_AGE", DefaultLogMaxAge), "Maximum log age in days")
	flags.Bool("log-compress", getEnvBoolWithDefault("LOG_COMPRESS", DefaultLogCompress), "Compress rotated logs")
	flags.String("log-level", getEnvWithDefault("LOG_LEVEL", DefaultLogLevel), "Log level (debug, info, warn, error)")
	flags.String("log-format", getEnvWithDefault("LOG_FORMAT", DefaultLogFormat), "Log format (json, text)")

	// Parse command line flags from provided args
	cmd.SetArgs(args)
	if err := cmd.Execute(); err != nil {
		return nil, err
	}

	// Load optional config file
	cfgPath, _ := flags.GetString("config-file")
	fileCfg, err := loadConfigFile(cfgPath)
	if err != nil {
		return nil, err
	}

	return mergeFlags(flags, fileCfg)
}

// NewConfigFromCobra builds a Config from an existing cobra.Command (flags)
func NewConfigFromCobra(cmd *cobra.Command) (*Config, error) {
	flags := cmd.Flags()

	// Load optional config file
	cfgPath, _ := flags.GetString("config-file")
	fileCfg, err := loadConfigFile(cfgPath)
	if err != nil {
		return nil, err
	}

	return mergeFlags(flags, fileCfg)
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
	// Validate URL scheme to prevent sending data to unintended endpoints
	u, err := url.Parse(a.OSVAPI)
	if err != nil {
		return fmt.Errorf("invalid osv api url: %w", err)
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return fmt.Errorf("osv api url must use http or https scheme, got %q", u.Scheme)
	}
	if u.Scheme == "http" && u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" && u.Hostname() != "::1" {
		return fmt.Errorf("osv api url uses insecure http for non-localhost host %q; use https instead", u.Hostname())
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
