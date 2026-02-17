package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/squarehole/package-scanner/pkg/cli"
	"github.com/squarehole/package-scanner/pkg/db"
	"github.com/squarehole/package-scanner/pkg/logging"
	"github.com/squarehole/package-scanner/pkg/reporting"
)

var reportCmd = &cobra.Command{
	Use:   "report",
	Short: "Generate and display a report based on saved scan results",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := cli.NewConfigFromCobra(cmd)
		if err != nil {
			return err
		}

		// Setup logger
		logConfig := logging.LogConfig{
			LogToFile:   cfg.Log.ToFile,
			LogFilePath: cfg.Log.FilePath,
			MaxSize:     cfg.Log.MaxSize,
			MaxBackups:  cfg.Log.MaxBackups,
			MaxAge:      cfg.Log.MaxAge,
			Compress:    cfg.Log.Compress,
			Level:       parseLogLevel(cfg.Log.Level),
			Format:      logging.ParseLogFormat(cfg.Log.Format),
		}
		logger, err := logging.SetupLogger(logConfig)
		if err != nil {
			return err
		}

		// Connect to DB
		dbCfg := db.Config{
			Host:     cfg.DB.Host,
			Port:     cfg.DB.Port,
			User:     cfg.DB.User,
			Password: cfg.DB.Password,
			DBName:   cfg.DB.Name,
			SSLMode:  cfg.DB.SSLMode,
		}
		pg, err := db.NewPostgresDB(dbCfg)
		if err != nil {
			logger.Error("Error connecting to database", "error", err)
			return err
		}
		defer pg.Close()

		// Get limit flag
		limit, _ := cmd.Flags().GetInt("limit")
		if limit <= 0 {
			limit = 10
		}

		recs, err := pg.GetLatestScans(limit)
		if err != nil {
			logger.Error("Error fetching latest scans", "error", err)
			return err
		}

		reporter := reporting.NewReporter(logger)
		for _, r := range recs {
			// Display each as a structured log
			reporter.DisplayInfo("%s@%s (%s) - %s - %s", r.PackageName, r.Version, r.Ecosystem, r.VulnID, r.Summary)
		}

		fmt.Printf("Displayed %d records\n", len(recs))
		return nil
	},
}

func init() {
	reportCmd.Flags().Int("limit", 10, "Number of recent scans to fetch")
	rootCmd.AddCommand(reportCmd)
}
