package cmd

import (
	"bytes"
	"io"
	"testing"
)

func TestVersionPrintsNPMPackageVersion(t *testing.T) {
	command := newVersionCommand([]byte(`{"name":"simone-cli","version":"1.2.3-beta.1"}`))
	var out bytes.Buffer
	command.SetOut(&out)
	command.SetArgs([]string{})

	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), "1.2.3-beta.1\n"; got != want {
		t.Errorf("version output = %q; want %q", got, want)
	}
}

func TestVersionRejectsManifestWithoutVersion(t *testing.T) {
	command := newVersionCommand([]byte(`{"name":"simone-cli"}`))
	command.SetOut(io.Discard)
	command.SetErr(io.Discard)
	command.SetArgs([]string{})

	if err := command.Execute(); err == nil {
		t.Fatal("expected an error for a manifest without a version")
	}
}
