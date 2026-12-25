package cmd

import (
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"

	"Road-To-Destination-BE/cmd/cli/seed"
	migraterun "Road-To-Destination-BE/cmd/migrate/run"
	serverrun "Road-To-Destination-BE/cmd/server/run"
	workerrun "Road-To-Destination-BE/cmd/worker/run"
	"Road-To-Destination-BE/internal/seed/location"
	"Road-To-Destination-BE/module/share"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:           "r2d",
	Short:         "Road2D backend CLI",
	Long:          "server runs the API, worker handles tracking jobs, cli seeds data, migrate applies the schema.",
	SilenceUsage:  true,
	SilenceErrors: true,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		if err := share.LoadDotEnv(".env"); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	},
}

func setPublicURL(value string) error {
	value = strings.TrimSpace(value)
	if value == "0" || value == "" {
		value = "http://localhost:8080"
	}
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return fmt.Errorf("public URL must be an absolute http or https URL without credentials, query, or fragment")
	}
	return os.Setenv("APP_PUBLIC_URL", strings.TrimRight(value, "/"))
}

func init() {
	serverCmd := &cobra.Command{
		Use: "server", Short: "Start the HTTP API",
		RunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("public-url") {
				value, err := cmd.Flags().GetString("public-url")
				if err != nil {
					return err
				}
				if err := setPublicURL(value); err != nil {
					return err
				}
			}
			return serverrun.Run()
		},
	}
	serverCmd.Flags().String("public-url", "", "Public API base URL; use 0 for http://localhost:8080")
	//Register subcommand to root
	rootCmd.AddCommand(
		serverCmd,
		seed.NewSeederCommand(),
		&cobra.Command{
			Use:   "worker",
			Short: "Run Redis tracking redirect jobs",
			RunE: func(cmd *cobra.Command, args []string) error {
				return workerrun.Run()
			},
		},
		&cobra.Command{
			Use:   "migrate",
			Short: "Apply database schema changes",
			RunE: func(cmd *cobra.Command, args []string) error {
				return migraterun.Run()
			},
		},
	)
}

func Execute() {
	if len(os.Args) > 1 {
		os.Args = append([]string{os.Args[0]}, location.RepairArgs(os.Args[1:])...)
	}
	if err := rootCmd.Execute(); err != nil {
		log.Fatal(err)
	}
}
