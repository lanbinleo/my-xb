package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/urfave/cli/v3"
)

type outputFormat string

const (
	formatHuman    outputFormat = "human"
	formatTable    outputFormat = "table"
	formatPlain    outputFormat = "plain"
	formatMarkdown outputFormat = "markdown"
	formatJSON     outputFormat = "json"
)

type gpaCommandOptions struct {
	ShowTasks        bool
	Clean            bool
	Format           outputFormat
	SemesterSelector string
	ExportTarget     string
	ExportEnabled    bool
	RefreshTaskCache bool
}

func normalizeCLIArgs(args []string) []string {
	if len(args) == 0 {
		return args
	}

	normalized := []string{args[0]}
	for idx := 1; idx < len(args); idx++ {
		arg := args[idx]

		switch arg {
		case "-f", "--formatted":
			normalized = append(normalized, arg)
			if idx+1 >= len(args) || strings.HasPrefix(args[idx+1], "-") {
				normalized = append(normalized, string(formatTable))
			} else {
				normalized = append(normalized, args[idx+1])
				idx++
			}
		case "-e", "--export":
			normalized = append(normalized, arg)
			if idx+1 >= len(args) || strings.HasPrefix(args[idx+1], "-") {
				normalized = append(normalized, "__desktop__")
			} else {
				normalized = append(normalized, args[idx+1])
				idx++
			}
		default:
			normalized = append(normalized, arg)
		}
	}

	return normalized
}

func parseGPACommandOptions(c *cli.Command) (gpaCommandOptions, error) {
	opts := gpaCommandOptions{
		ShowTasks:        c.Bool("tasks"),
		Clean:            c.Bool("clean"),
		Format:           formatHuman,
		SemesterSelector: strings.TrimSpace(c.String("semester")),
		ExportTarget:     exportTarget(c),
		RefreshTaskCache: c.Bool("refresh-cache"),
	}

	format, err := selectedFormat(c)
	if err != nil {
		return gpaCommandOptions{}, err
	}
	opts.Format = format
	opts.Clean = opts.Clean || format.machine()
	if opts.ExportTarget != "" {
		opts.ExportEnabled = true
	}

	return opts, nil
}

func (f outputFormat) machine() bool { return f == formatJSON || f == formatPlain }

func reportFlags(hidden bool) []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{Name: "formatted", Aliases: []string{"f", "format"}, Usage: "Report format: json, plain or table (GPA also supports markdown)", Local: true, Hidden: hidden},
		&cli.BoolFlag{Name: "json", Usage: "Output one JSON document for automation", Local: true, Hidden: hidden},
		&cli.BoolFlag{Name: "plain", Usage: "Output unformatted text for automation", Local: true, Hidden: hidden},
		&cli.StringFlag{Name: "export", Aliases: []string{"e", "o", "output"}, Usage: "Also write the report to a file or directory (bare -e uses Desktop)", Local: true, Hidden: hidden},
	}
}

func selectedFormat(c *cli.Command) (outputFormat, error) {
	selected := ""
	for _, cmd := range c.Lineage() {
		for _, name := range []string{"formatted", "json", "plain"} {
			if !cmd.IsSet(name) {
				continue
			}
			value := name
			if name == "formatted" {
				value = strings.ToLower(strings.TrimSpace(cmd.String(name)))
			} else if !cmd.Bool(name) {
				continue
			}
			if selected != "" && selected != value {
				return "", fmt.Errorf("conflicting report formats %q and %q", selected, value)
			}
			selected = value
		}
	}
	if selected == "" {
		selected = strings.ToLower(strings.TrimSpace(os.Getenv("MYXB_FORMAT")))
	}
	return parseOutputFormat(selected)
}

func exportTarget(c *cli.Command) string {
	for _, cmd := range c.Lineage() {
		if cmd.IsSet("export") {
			return strings.TrimSpace(cmd.String("export"))
		}
	}
	return ""
}

func queryFormat(c *cli.Command) (outputFormat, error) {
	format, err := selectedFormat(c)
	if err != nil {
		return "", err
	}
	if format == formatMarkdown {
		return "", fmt.Errorf("this command supports table, plain or json")
	}
	if format == formatHuman && exportTarget(c) != "" {
		format = formatJSON
	}
	if format.machine() {
		skipUpdateCheck = true
	}
	return format, nil
}

func parseOutputFormat(value string) (outputFormat, error) {
	switch value {
	case "":
		return formatHuman, nil
	case string(formatTable):
		return formatTable, nil
	case string(formatPlain):
		return formatPlain, nil
	case "md", string(formatMarkdown):
		return formatMarkdown, nil
	case string(formatJSON):
		return formatJSON, nil
	default:
		return "", fmt.Errorf("invalid format %q: use table, plain, markdown, or json", value)
	}
}

func (o gpaCommandOptions) showHumanChrome() bool {
	return !o.Clean
}

func (o gpaCommandOptions) suppressProgress() bool {
	return o.Clean
}
