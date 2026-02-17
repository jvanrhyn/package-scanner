package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEnvHelpers(t *testing.T) {
	// getEnvWithDefault
	os.Unsetenv("TEST_ENV_FOO")
	if v := getEnvWithDefault("TEST_ENV_FOO", "bar"); v != "bar" {
		t.Fatalf("expected default 'bar', got %q", v)
	}
	os.Setenv("TEST_ENV_FOO", " baz ")
	if v := getEnvWithDefault("TEST_ENV_FOO", "bar"); v != "baz" {
		t.Fatalf("expected trimmed 'baz', got %q", v)
	}
	os.Unsetenv("TEST_ENV_FOO")

	// getEnvIntWithDefault
	os.Unsetenv("TEST_ENV_INT")
	if v := getEnvIntWithDefault("TEST_ENV_INT", 7); v != 7 {
		t.Fatalf("expected default 7, got %d", v)
	}
	os.Setenv("TEST_ENV_INT", " 42 ")
	if v := getEnvIntWithDefault("TEST_ENV_INT", 7); v != 42 {
		t.Fatalf("expected 42, got %d", v)
	}
	os.Setenv("TEST_ENV_INT", "notint")
	if v := getEnvIntWithDefault("TEST_ENV_INT", 7); v != 7 {
		t.Fatalf("expected fallback 7 on parse error, got %d", v)
	}
	os.Unsetenv("TEST_ENV_INT")

	// getEnvBoolWithDefault
	os.Unsetenv("TEST_ENV_BOOL")
	if v := getEnvBoolWithDefault("TEST_ENV_BOOL", true); v != true {
		t.Fatalf("expected default true, got %v", v)
	}
	os.Setenv("TEST_ENV_BOOL", " false ")
	if v := getEnvBoolWithDefault("TEST_ENV_BOOL", true); v != false {
		t.Fatalf("expected false, got %v", v)
	}
	os.Setenv("TEST_ENV_BOOL", "notbool")
	if v := getEnvBoolWithDefault("TEST_ENV_BOOL", true); v != true {
		t.Fatalf("expected fallback true on parse error, got %v", v)
	}
	os.Unsetenv("TEST_ENV_BOOL")
}

func TestNewConfigParsingAndValidate(t *testing.T) {
	args := []string{"--package", "my.pkg", "--version", "1.0.0", "--save-db", "--db-port", "1234", "--log-format", "text"}
	cfg, err := NewConfig(args)
	if err != nil {
		t.Fatalf("NewConfig failed: %v", err)
	}
	if cfg.Scan.PackageName != "my.pkg" {
		t.Fatalf("expected package 'my.pkg', got %q", cfg.Scan.PackageName)
	}
	if cfg.Scan.PackageVersion != "1.0.0" {
		t.Fatalf("expected version '1.0.0', got %q", cfg.Scan.PackageVersion)
	}
	if !cfg.DB.Use {
		t.Fatalf("expected UseDB true, got false")
	}
	if cfg.DB.Port != 1234 {
		t.Fatalf("expected DBPort 1234, got %d", cfg.DB.Port)
	}
	if cfg.Log.Format != "text" {
		t.Fatalf("expected LogFormat text, got %q", cfg.Log.Format)
	}

	// Validate should pass for this config
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate failed: %v", err)
	}

	// Negative test: should fail when both package and directory are empty
	nxArgs := []string{"--package", ""}
	_, err = NewConfig(nxArgs)
	if err == nil {
		t.Fatalf("expected error for missing package and dir, got none")
	}

	// Ensure default file path is cleaned
	os.Setenv("LOG_FILE_PATH", "logs/package-scanner.log")
	dargs := []string{"--package", "foo"}
	cfg2, err := NewConfig(dargs)
	if err != nil {
		t.Fatalf("NewConfig err: %v", err)
	}
	if filepath.Clean(cfg2.Log.FilePath) != filepath.Clean(DefaultLogFilePath) {
		t.Fatalf("expected default log path %q, got %q", DefaultLogFilePath, cfg2.Log.FilePath)
	}
}

func TestConfigFileLoading(t *testing.T) {
	// Create a temporary yaml config file
	content := `scan:
  package_name: file.pkg
  package_version: 9.9.9
  package_ecosystem: PyPI
db:
  host: filehost
  port: 9999
  user: fileuser
  name: filedb
  password: filepass
  use: true
log:
  to_file: false
  file_path: file.log
  format: text
  level: debug
`
	tmpfile := t.TempDir() + "/cfg.yaml"
	if err := os.WriteFile(tmpfile, []byte(content), 0644); err != nil {
		t.Fatalf("could not write tmp config: %v", err)
	}

	args := []string{"--config-file", tmpfile}
	cfg, err := NewConfig(args)
	if err != nil {
		t.Fatalf("NewConfig failed: %v", err)
	}
	if cfg.Scan.PackageName != "file.pkg" {
		t.Fatalf("expected file.pkg from config file, got %q", cfg.Scan.PackageName)
	}
	if cfg.DB.Host != "filehost" {
		t.Fatalf("expected DB host 'filehost', got %q", cfg.DB.Host)
	}
	if cfg.Log.Format != "text" {
		t.Fatalf("expected log format 'text', got %q", cfg.Log.Format)
	}
}

func TestDBPasswordFilePreference(t *testing.T) {
	dir := t.TempDir()
	passFile := filepath.Join(dir, "dbpass.txt")
	if err := os.WriteFile(passFile, []byte("supersecret"), 0600); err != nil {
		t.Fatalf("could not write password file: %v", err)
	}

	args := []string{"--db-password-file", passFile, "--package", "foo"}
	cfg, err := NewConfig(args)
	if err != nil {
		t.Fatalf("NewConfig failed: %v", err)
	}
	if cfg.DB.Password != "supersecret" {
		t.Fatalf("expected DB password to be read from file, got %q", cfg.DB.Password)
	}
}

func TestFlagOverridesConfigFile(t *testing.T) {
	// create a file with a package value
	tmpdir := t.TempDir()
	cfgFile := filepath.Join(tmpdir, "cfg.yaml")
	content := `scan:
  package_name: file.pkg
  package_version: 1.0.0
log:
  format: json
`
	if err := os.WriteFile(cfgFile, []byte(content), 0644); err != nil {
		t.Fatalf("could not write cfg file: %v", err)
	}

	args := []string{"--config-file", cfgFile, "--package", "cli.pkg", "--log-format", "text"}
	cfg, err := NewConfig(args)
	if err != nil {
		t.Fatalf("NewConfig failed: %v", err)
	}
	if cfg.Scan.PackageName != "cli.pkg" {
		t.Fatalf("expected package from CLI flag overriding file, got %q", cfg.Scan.PackageName)
	}
	if cfg.Log.Format != "text" {
		t.Fatalf("expected log format from CLI flag overriding file, got %q", cfg.Log.Format)
	}
}
