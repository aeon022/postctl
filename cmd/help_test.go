package cmd

import (
	"bytes"
	"strings"
	"testing"
)

func TestHelpGroupsEveryCommand(t *testing.T) {
	applyHelp()
	defer func(old func() bool) { helpColor = old }(helpColor)
	helpColor = func() bool { return false }
	for _, c := range rootCmd.Commands() {
		if !c.Hidden && c.Name() != "help" && c.Name() != "completion" && c.GroupID == "" {
			t.Errorf("command %q has no help group (add it in help.go)", c.Name())
		}
	}
	var out bytes.Buffer
	rootCmd.SetOut(&out)
	defer rootCmd.SetOut(nil)
	if err := rootCmd.Help(); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"WRITE", "PUBLISH", "REVIEW", "SET UP", "EXAMPLES", "FLAGS"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("help lacks %q", want)
		}
	}
	if strings.Contains(out.String(), "\x1b[") {
		t.Error("help without a terminal must not contain color codes")
	}

	// cobra renders the usage part into a buffer first; color must survive that.
	helpColor = func() bool { return true }
	out.Reset()
	if err := rootCmd.Help(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "\x1b[1;36mWRITE") {
		t.Error("headings are not colored on a terminal")
	}
}
