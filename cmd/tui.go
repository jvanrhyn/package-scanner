package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/squarehole/package-scanner/pkg/cli"
	"github.com/squarehole/package-scanner/pkg/logging"
	"github.com/squarehole/package-scanner/pkg/scanner"
	"github.com/squarehole/package-scanner/pkg/tui"
)

var tuiCmd = &cobra.Command{
	Use:   "tui",
	Short: "Start the interactive TUI",
	RunE: func(cmd *cobra.Command, args []string) error {
		_ = tui.RunBanner()
		appCfg, err := tui.RunTUI()
		if err != nil {
			return err
		}
		if appCfg == nil {
			fmt.Println("TUI closed without submitting.")
			return nil
		}

		cfg := cli.ConvertTUIConfigToCLIConfig(appCfg)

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
		logger.Info("Starting scan via TUI")

		controller := scanner.NewController(cfg)
		defer controller.Close()
		controller.Run()
		return nil
	},
}

func init() {
	rootCmd.AddCommand(tuiCmd)
}
