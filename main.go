/*
Copyright © 2026 NAME HERE <EMAIL ADDRESS>
*/
package main

import (
	_ "embed"

	"simone-cli/cmd"
)

//go:embed package.json
var npmPackageJSON []byte

func main() {
	cmd.Execute(npmPackageJSON)
}
