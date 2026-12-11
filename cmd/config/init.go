package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"

	"simone-cli/internal/api"
	"simone-cli/internal/auth"
	"simone-cli/internal/utils"

	"charm.land/huh/v2"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"
)

const (
	localEnv  = "a"
	cloudEnv  = "b"
	customEnv = "c"
	envPrompt = "请选择 SimOne 运行环境"
)

func newInitCommand(catalog *api.Catalog) *cobra.Command {
	return &cobra.Command{
		Use:   "init",
		Short: "Choose a SimOne environment, save configuration, and log in",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			config, err := utils.GetInitConfig()
			if err != nil {
				return err
			}
			address, err := selectServer(cmd, config)
			if errors.Is(err, huh.ErrUserAborted) {
				return nil
			}
			if err != nil {
				return err
			}
			if err := cmd.Context().Err(); err != nil {
				return err
			}
			saved, err := utils.SetServerURL(address)
			if err != nil {
				return err
			}
			path, err := utils.ConfigPath()
			if err != nil {
				return err
			}
			log := utils.NewLogger("config", cmd.OutOrStdout(), cmd.ErrOrStderr())
			if err := log.Successf("Saved configuration: %s", path); err != nil {
				return err
			}
			service, err := auth.NewService(saved, catalog, cmd.OutOrStdout(), cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			if err := service.Login(cmd.Context()); err != nil {
				return fmt.Errorf("configuration saved, login failed (retry with auth login): %w", err)
			}
			return nil
		},
	}
}

func selectServer(cmd *cobra.Command, config *utils.RootConfig) (string, error) {
	localLabel := fmt.Sprintf("本地 (%s)", config.ServerLocal)
	cloudLabel := fmt.Sprintf("云端 (%s)", config.ServerCloud)
	validateAddress := func(address string) error {
		_, err := utils.ParseServerURL(strings.TrimSpace(address))
		return err
	}
	addressFor := func(choice string) string {
		if choice == localEnv {
			return config.ServerLocal
		}
		return config.ServerCloud
	}
	in, out := cmd.InOrStdin(), cmd.OutOrStdout()
	inFile, inOK := in.(*os.File)
	outFile, outOK := out.(*os.File)
	var choice, custom string
	if inOK && outOK && term.IsTerminal(inFile.Fd()) && term.IsTerminal(outFile.Fd()) {
		form := huh.NewForm(
			huh.NewGroup(huh.NewSelect[string]().
				Title(envPrompt).
				Options(huh.NewOption(localLabel, localEnv), huh.NewOption(cloudLabel, cloudEnv), huh.NewOption("自定义地址", customEnv)).
				Value(&choice).
				Validate(func(choice string) error {
					if choice == customEnv {
						return nil
					}
					return validateAddress(addressFor(choice))
				})),
			huh.NewGroup(huh.NewInput().Title("请输入 SimOne 地址").Value(&custom).Validate(validateAddress)).
				WithHideFunc(func() bool { return choice != customEnv }),
		).WithInput(in).WithOutput(out)
		if err := form.RunWithContext(cmd.Context()); err != nil {
			return "", err
		}
	} else {
		if _, err := fmt.Fprintf(out, "%s\n  a. %s\n  b. %s\n  c. 自定义地址\n输入 a、b、c（q 取消）：", envPrompt, localLabel, cloudLabel); err != nil {
			return "", err
		}
		scanner := bufio.NewScanner(in)
		if !scanner.Scan() {
			if err := scanner.Err(); err != nil {
				return "", fmt.Errorf("read environment choice: %w", err)
			}
			return "", huh.ErrUserAborted
		}
		choice = strings.ToLower(strings.TrimSpace(scanner.Text()))
		switch choice {
		case localEnv, cloudEnv:
		case customEnv:
			if _, err := fmt.Fprint(out, "请输入 SimOne 地址："); err != nil {
				return "", err
			}
			if !scanner.Scan() {
				if err := scanner.Err(); err != nil {
					return "", fmt.Errorf("read custom server URL: %w", err)
				}
				return "", huh.ErrUserAborted
			}
			custom = scanner.Text()
		case "q":
			return "", huh.ErrUserAborted
		default:
			return "", fmt.Errorf("choose a, b, or c")
		}
	}
	address := custom
	if choice != customEnv {
		address = addressFor(choice)
	}
	address = strings.TrimSpace(address)
	if err := validateAddress(address); err != nil {
		return "", err
	}
	return address, nil
}
