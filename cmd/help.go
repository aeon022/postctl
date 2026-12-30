package cmd

import (
	"os"

	"github.com/spf13/cobra"
	"golang.org/x/term"
)

var helpGroups = []struct {
	title string
	names []string
}{
	{"WRITE", []string{"import", "generate", "repurpose", "template", "rss", "git-hook"}},
	{"PUBLISH", []string{"post", "schedule", "cancel", "campaign", "mark-posted", "delete"}},
	{"REVIEW", []string{"tui", "list", "analytics"}},
	{"SET UP", []string{"auth", "config", "profile", "daemon", "doctor", "mcp", "security", "license", "version"}},
}

const helpExamples = `  postctl                                    open the terminal UI
  postctl import posts/                      Markdown files become drafts
  postctl schedule <id> "2027-01-05 14:00"   publish later (needs the daemon)
  postctl daemon install                     run the scheduler at login`

// helpColor: only for a terminal that wants it. It looks at stdout itself, because cobra renders the
// usage part into a buffer before printing it.
var helpColor = func() bool {
	return os.Getenv("NO_COLOR") == "" && term.IsTerminal(int(os.Stdout.Fd()))
}

func paint(code, s string) string {
	if !helpColor() {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

const usageTemplate = `{{head "USAGE"}}{{if .Runnable}}
  {{.UseLine}}{{end}}{{if .HasAvailableSubCommands}}
  {{.CommandPath}} <command>{{end}}{{if .HasExample}}

{{head "EXAMPLES"}}
{{.Example}}{{end}}{{if .HasAvailableSubCommands}}{{$root := .}}{{range $g := .Groups}}

{{head $g.Title}}{{range $root.Commands}}{{if and (eq .GroupID $g.ID) .IsAvailableCommand}}
  {{name (rpad .Name .NamePadding)}} {{.Short}}{{end}}{{end}}{{end}}{{if not .AllChildCommandsHaveGroup}}

{{head (or (and .Groups "MORE") "COMMANDS")}}{{range .Commands}}{{if and (eq .GroupID "") (or .IsAvailableCommand (eq .Name "help"))}}
  {{name (rpad .Name .NamePadding)}} {{.Short}}{{end}}{{end}}{{end}}{{end}}{{if .HasAvailableLocalFlags}}

{{head "FLAGS"}}
{{.LocalFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}{{if .HasAvailableInheritedFlags}}

{{head "GLOBAL FLAGS"}}
{{.InheritedFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}{{if .HasAvailableSubCommands}}

"{{.CommandPath}} <command> --help" tells you more about a command.{{end}}
`

// applyHelp groups the root commands and installs the styled help for all commands. It runs from
// Execute, after every init has registered its command.
func applyHelp() {
	cobra.AddTemplateFunc("head", func(s string) string { return paint("1;36", s) })
	cobra.AddTemplateFunc("name", func(s string) string { return paint("1", s) })
	rootCmd.SetUsageTemplate(usageTemplate)
	rootCmd.Example = helpExamples
	if len(rootCmd.Groups()) > 0 {
		return
	}
	for _, g := range helpGroups {
		rootCmd.AddGroup(&cobra.Group{ID: g.title, Title: g.title})
		for _, c := range rootCmd.Commands() {
			for _, n := range g.names {
				if c.Name() == n {
					c.GroupID = g.title
				}
			}
		}
	}
}
