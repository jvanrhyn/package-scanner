package cmd

import (
	"log/slog"

	"github.com/spf13/cobra"
	"github.com/squarehole/package-scanner/pkg/cli"
	"github.com/squarehole/package-scanner/pkg/logging"
	"github.com/squarehole/package-scanner/pkg/scanner"
)

var scanCmd = &cobra.Command{
	Use:   "scan",
	Short: "Run a package or directory scan",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := cli.NewConfigFromCobra(cmd)
		if err != nil {
			return err
		}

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
		logger.Info("Starting scan via CLI")

		controller := scanner.NewController(cfg)
		defer controller.Close()
		controller.Run()
		return nil
	},
}

func init() {
	rootCmd.AddCommand(scanCmd)
}

// parseLogLevel converts a string log level to slog.Level
func parseLogLevel(level string) slog.Level {
	switch level {
	case "debug":
		return slog.LevelDebug
	case "info":
		return slog.LevelInfo
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
