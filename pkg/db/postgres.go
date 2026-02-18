package db

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net/url"
	"time"

	_ "github.com/lib/pq"
	"github.com/squarehole/package-scanner/pkg/models"
	"github.com/squarehole/package-scanner/pkg/vuln"
)

// Config holds database connection configuration
type Config struct {
	Host     string
	Port     int
	User     string
	Password string
	DBName   string
	SSLMode  string
}

// VulnerabilityRecord represents a database record for vulnerability data
type VulnerabilityRecord struct {
	ID             int64
	PackageName    string
	Ecosystem      string
	Version        string
	VulnID         string
	Summary        string
	Published      time.Time
	SeverityRating string
	FixVersion     string
	RawResponse    []byte // JSON data (populated via scan_runs join)
	CreatedAt      time.Time
}

// PostgresDB wraps a connection to PostgreSQL
type PostgresDB struct {
	db *sql.DB
}

// NewPostgresDB creates a new PostgreSQL database connection with pooling
func NewPostgresDB(config Config) (*PostgresDB, error) {
	// Build connection string safely using net/url to avoid injection
	u := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(config.User, config.Password),
		Host:   fmt.Sprintf("%s:%d", config.Host, config.Port),
		Path:   config.DBName,
	}
	q := u.Query()
	q.Set("sslmode", config.SSLMode)
	u.RawQuery = q.Encode()

	// Open a connection
	db, err := sql.Open("postgres", u.String())
	if err != nil {
		return nil, fmt.Errorf("could not connect to PostgreSQL: %w", err)
	}

	// Configure connection pool
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	// Check the connection
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("could not ping PostgreSQL: %w", err)
	}

	return &PostgresDB{db: db}, nil
}

// Close closes the database connection
func (p *PostgresDB) Close() error {
	return p.db.Close()
}

// InitializeSchema ensures the necessary tables exist.
// The scan_runs table stores raw API responses once per scan,
// avoiding duplication across individual vulnerability rows.
func (p *PostgresDB) InitializeSchema() error {
	schema := `
	CREATE TABLE IF NOT EXISTS scan_runs (
		id SERIAL PRIMARY KEY,
		package_name VARCHAR(255) NOT NULL,
		ecosystem VARCHAR(100) NOT NULL,
		version VARCHAR(100) NOT NULL,
		raw_response JSONB,
		created_at TIMESTAMP DEFAULT NOW()
	);

	CREATE TABLE IF NOT EXISTS vulnerability_scans (
		id SERIAL PRIMARY KEY,
		scan_run_id INTEGER REFERENCES scan_runs(id) ON DELETE CASCADE,
		package_name VARCHAR(255) NOT NULL,
		ecosystem VARCHAR(100) NOT NULL,
		version VARCHAR(100) NOT NULL,
		vuln_id VARCHAR(100) NOT NULL,
		summary TEXT,
		published TIMESTAMP,
		severity_rating VARCHAR(50),
		fix_version VARCHAR(100),
		created_at TIMESTAMP DEFAULT NOW()
	);

	CREATE INDEX IF NOT EXISTS idx_vuln_scans_package ON vulnerability_scans(package_name, ecosystem, version);
	CREATE INDEX IF NOT EXISTS idx_scan_runs_package ON scan_runs(package_name, ecosystem, version);
	`

	_, err := p.db.Exec(schema)
	return err
}

// SaveVulnerabilityResults saves vulnerability scan results to the database.
// The raw API response is stored once in scan_runs rather than per vulnerability.
func (p *PostgresDB) SaveVulnerabilityResults(ctx context.Context, packageName string, ecosystem string, version string,
	vulnerabilities []models.Vulnerability, rawResponse []byte) error {

	// If no vulnerabilities were found, skip writing to the database
	if len(vulnerabilities) == 0 {
		slog.Info("No vulnerabilities found - skipping database write",
			"package", packageName,
			"ecosystem", ecosystem,
			"version", version)
		return nil
	}

	slog.Info("Writing vulnerability results to database",
		"package", packageName,
		"ecosystem", ecosystem,
		"version", version,
		"vulnCount", len(vulnerabilities))

	// Begin a transaction
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		slog.Error("Failed to begin database transaction",
			"error", err,
			"package", packageName,
			"ecosystem", ecosystem,
			"version", version)
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		if err != nil {
			tx.Rollback()
		}
	}()

	// Insert the scan run with the raw response (stored once)
	var scanRunID int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO scan_runs (package_name, ecosystem, version, raw_response)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, packageName, ecosystem, version, rawResponse).Scan(&scanRunID)
	if err != nil {
		slog.Error("Failed to insert scan run",
			"error", err,
			"package", packageName)
		return fmt.Errorf("insert scan run: %w", err)
	}

	// Prepare the statement for inserting vulnerability records
	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO vulnerability_scans (
			scan_run_id, package_name, ecosystem, version, vuln_id, summary,
			published, severity_rating, fix_version
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`)
	if err != nil {
		slog.Error("Failed to prepare SQL statement",
			"error", err,
			"package", packageName)
		return fmt.Errorf("prepare statement: %w", err)
	}
	defer stmt.Close()

	// For each vulnerability, create a record
	for _, v := range vulnerabilities {
		fixVersion := vuln.FindFixVersion(v, packageName)
		severityRating := vuln.GetSeverityRating(v)

		_, err = stmt.ExecContext(ctx,
			scanRunID,
			packageName,
			ecosystem,
			version,
			v.ID,
			v.Summary,
			v.Published,
			severityRating,
			fixVersion,
		)
		if err != nil {
			slog.Error("Failed to insert vulnerability record",
				"error", err,
				"package", packageName,
				"vulnID", v.ID)
			return fmt.Errorf("insert vulnerability %s: %w", v.ID, err)
		}
	}

	// Commit the transaction
	err = tx.Commit()
	if err != nil {
		slog.Error("Failed to commit transaction",
			"error", err,
			"package", packageName)
		return fmt.Errorf("commit transaction: %w", err)
	}

	slog.Info("Successfully wrote vulnerability results to database",
		"package", packageName,
		"ecosystem", ecosystem,
		"version", version,
		"vulnCount", len(vulnerabilities))

	return nil
}

// GetLatestScans gets the most recent vulnerability scans with raw response from scan_runs
func (p *PostgresDB) GetLatestScans(ctx context.Context, limit int) ([]VulnerabilityRecord, error) {
	rows, err := p.db.QueryContext(ctx, `
		SELECT vs.id, vs.package_name, vs.ecosystem, vs.version, vs.vuln_id, vs.summary,
		       vs.published, vs.severity_rating, vs.fix_version,
		       COALESCE(sr.raw_response, '{}'::jsonb) as raw_response, vs.created_at
		FROM vulnerability_scans vs
		LEFT JOIN scan_runs sr ON vs.scan_run_id = sr.id
		ORDER BY vs.created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("query latest scans: %w", err)
	}
	defer rows.Close()

	records := []VulnerabilityRecord{}
	for rows.Next() {
		var record VulnerabilityRecord
		err := rows.Scan(
			&record.ID,
			&record.PackageName,
			&record.Ecosystem,
			&record.Version,
			&record.VulnID,
			&record.Summary,
			&record.Published,
			&record.SeverityRating,
			&record.FixVersion,
			&record.RawResponse,
			&record.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("scan row: %w", err)
		}
		records = append(records, record)
	}

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("rows iteration: %w", err)
	}

	return records, nil
}
