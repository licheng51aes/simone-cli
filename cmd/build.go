package cmd

import (
	"fmt"
	"strings"

	"simone-cli/cmd/algorithm"
	"simone-cli/cmd/apicommands"
	"simone-cli/cmd/auth"
	casecmd "simone-cli/cmd/case"
	"simone-cli/cmd/config"
	"simone-cli/cmd/sceneassetlib"
	"simone-cli/cmd/schema"
	"simone-cli/cmd/taskmanage"
	"simone-cli/cmd/testplanmanage"
	"simone-cli/cmd/vehicleassetlib"
	"simone-cli/cmd/vehiclemanage"
	"simone-cli/internal/api"

	"github.com/spf13/cobra"
)

func buildCommands(npmPackageJSON []byte) error {
	catalog, err := api.LoadCatalog()
	if err != nil {
		return err
	}
	rootCmd.AddCommand(
		initCmd,
		auth.NewCommand(catalog),
		config.NewCommand(catalog),
		schema.NewCommand(catalog),
		newSkillsCommand(),
		newVersionCommand(npmPackageJSON),
	)
	return registerAPICommands(rootCmd, catalog)
}

func registerAPICommands(root *cobra.Command, catalog *api.Catalog) error {
	caseCommands, err := casecmd.NewCommand(catalog)
	if err != nil {
		return err
	}
	vehicleEditor, err := vehiclemanage.NewEditorCommand(catalog)
	if err != nil {
		return err
	}
	replacements := make(map[string]*cobra.Command)
	for _, spec := range []struct {
		name string
		new  func(*api.Catalog) (*cobra.Command, error)
	}{
		{"algorithm.list", algorithm.NewListCommand},
		{"asset.vehicle.list", vehiclemanage.NewListCommand},
		{"asset.static-scene.list", sceneassetlib.NewStaticSceneListCommand},
		{"asset.map.search", sceneassetlib.NewMapSearchCommand},
		{"asset.model.list", sceneassetlib.NewModelListCommand},
		{"asset.replay.list", sceneassetlib.NewReplayListCommand},
		{"asset.vehicle-model.list", vehicleassetlib.NewModelListCommand},
		{"asset.sensor.list", vehicleassetlib.NewSensorListCommand},
		{"asset.dynamics.list", vehicleassetlib.NewDynamicsListCommand},
		{"test.task.list", taskmanage.NewListCommand},
		{"test.plan.list", testplanmanage.NewListCommand},
	} {
		command, err := spec.new(catalog)
		if err != nil {
			return err
		}
		replacements[spec.name] = command
	}
	root.AddCommand(caseCommands)
	if err := apicommands.RegisterSkipping(root, catalog, replacements, "case.person-list", "case.team-list"); err != nil {
		return err
	}
	return addAPIChild(root, vehicleEditor, "ui")
}

func addAPIChild(root, command *cobra.Command, parentPath ...string) error {
	path := strings.Join(parentPath, " ")
	parent, remaining, err := root.Find(parentPath)
	if err != nil {
		return fmt.Errorf("find parent command %q: %w", path, err)
	}
	if len(remaining) != 0 {
		return fmt.Errorf("parent command %q is missing", path)
	}
	for _, existing := range parent.Commands() {
		if existing.Name() == command.Name() || existing.HasAlias(command.Name()) {
			return fmt.Errorf("command %q already exists under %q", command.Name(), path)
		}
	}
	parent.AddCommand(command)
	return nil
}
