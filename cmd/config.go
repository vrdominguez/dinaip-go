package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"

	log "github.com/sirupsen/logrus"

	"github.com/spf13/cobra"
	"github.com/vrdominguez/dinaip-go/config"
	"go.yaml.in/yaml/v3"
	"golang.org/x/term"
)

func runConfig(configPath string, in io.Reader, readPassword func() ([]byte, error)) error {
	_, err := os.Stat(configPath)

	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			log.Warnf("Log file (%s) does not exists", configPath)
		} else {
			log.Errorf("Cannot determine if config file (%s) already exists: %s", configPath, err)
		}
	} else {
		if err := initializeLogger(configPath); err != nil {
			log.Errorf("An invalid file already exists at %s, it will be overwritten.", configPath)
		}
	}

	fmt.Println("Enter data for the config file:")

	var cfg config.Config

	fmt.Print("Enter username: ")
	if _, err := fmt.Fscan(in, &cfg.Username); err != nil {
		return fmt.Errorf("cannot read username: %s", err)
	}

	fmt.Print("Enter password: ")
	password, err := readPassword()
	if err != nil {
		return fmt.Errorf("cannot read password: %s", err)
	}
	cfg.Password = string(password)

	fmt.Print("\nEnter log level: ")
	if _, err := fmt.Fscan(in, &cfg.Logs.Level); err != nil {
		return fmt.Errorf("cannot read log level: %s", err)
	}

	fmt.Print("Enter log path: ")
	if _, err := fmt.Fscan(in, &cfg.Logs.Path); err != nil {
		return fmt.Errorf("cannot tead log path: %s", err)
	}

	cfg.Zones = make(map[string][]string)

	for {
		var domain string
		var subdomains []string

		fmt.Print("Enter domain (or 'done' to finish): ")
		if _, err := fmt.Fscan(in, &domain); err != nil {
			return fmt.Errorf("cannot read domain: %e", err)
		}

		if domain == "done" {
			break
		}

		for {
			var subdomain string

			fmt.Print("Enter subdomain (or 'done' to finish): ")
			if _, err := fmt.Fscan(in, &subdomain); err != nil {
				return fmt.Errorf("cannot read subdomain: %e", err)
			}

			if subdomain == "done" {
				break
			}

			subdomains = append(subdomains, subdomain)
		}

		cfg.Zones[domain] = subdomains
	}

	// #nosec G117 -- Configuration file needs the password entry
	data, err := yaml.Marshal(&cfg)
	if err != nil {
		return fmt.Errorf("cannot generate yaml for config: %s", err)
	}

	err = os.WriteFile(configPath, data, 0600)
	if err != nil {
		return fmt.Errorf("cannot write config file at %s: %s", configPath, err)
	}

	fmt.Printf("Config file written at %s\n", configPath)

	// Reload log config to write the log of config creation according to the new config
	if err := initializeLogger(configPath); err != nil {
		return err
	}

	log.Infof("Generated new configuration file at %s", configPath)
	return nil
}

// configCmd represents the config command
var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Generate configuration for dinaip-go",
	Long: `Generate configuration for dinaip-go

It will ask for all the necesary data and generate (or overwrite) the indicated
configuration file.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runConfig(configFile, os.Stdin, func() ([]byte, error) {
			return term.ReadPassword(int(os.Stdin.Fd()))
		})
	},
}

func init() {
	rootCmd.AddCommand(configCmd)
}
