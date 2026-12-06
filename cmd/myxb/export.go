package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/urfave/cli/v3"
)

func maybeExportOutput(content string, reports []semesterReport, opts gpaCommandOptions) error {
	if !opts.ExportEnabled {
		return nil
	}

	exportPath, err := resolveExportPath(reports, opts)
	if err != nil {
		return err
	}

	if err := writeExportFile(exportPath, content); err != nil {
		return err
	}

	if opts.showHumanChrome() {
		fmt.Println()
		printSuccess("Exported output to: " + exportPath)
	}

	return nil
}

func resolveExportPath(reports []semesterReport, opts gpaCommandOptions) (string, error) {
	return namedExportPath(opts.ExportTarget, defaultExportFilename(reports, opts))
}

func writeExportFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0600)
}

func namedExportPath(target, filename string) (string, error) {
	defaultDesktopTarget := target == "" || target == "__desktop__"
	if defaultDesktopTarget {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("failed to determine home directory: %w", err)
		}
		target = filepath.Join(home, "Desktop")
	}

	info, err := os.Stat(target)
	switch {
	case err == nil && info.IsDir():
		return filepath.Join(target, filename), nil
	case err == nil && !info.IsDir():
		return target, nil
	case os.IsNotExist(err):
		if defaultDesktopTarget || isExplicitDirectoryPath(target) {
			return filepath.Join(target, filename), nil
		}
		return target, nil
	default:
		return "", err
	}
}

func defaultExportFilename(reports []semesterReport, opts gpaCommandOptions) string {
	stamp := time.Now().Format("20060102_150405")
	scope := "report"
	if len(reports) == 1 {
		scope = fmt.Sprintf("%d-%d_s%d", reports[0].Semester.Year, reports[0].Semester.Year+1, reports[0].Semester.Semester)
	} else if len(reports) > 1 {
		scope = fmt.Sprintf("%d_semesters", len(reports))
	}

	formatName := "human"
	if opts.Format != "" && opts.Format != formatHuman {
		formatName = string(opts.Format)
	}

	ext := "txt"
	if opts.Format == formatJSON {
		ext = "json"
	}
	return fmt.Sprintf("myxb_%s_%s_%s.%s", scope, formatName, stamp, ext)
}

func emitQuery(c *cli.Command, format outputFormat, filename, content string) error {
	content = strings.TrimRight(content, "\n") + "\n"
	if target := exportTarget(c); target != "" {
		ext := ".txt"
		if format == formatJSON {
			ext = ".json"
		}
		path, err := namedExportPath(target, filename+ext)
		if err != nil {
			return err
		}
		if err := writeExportFile(path, content); err != nil {
			return err
		}
	}
	_, err := fmt.Print(content)
	return err
}

func isExplicitDirectoryPath(path string) bool {
	return strings.HasSuffix(path, string(filepath.Separator)) || strings.HasSuffix(path, "/") || strings.HasSuffix(path, "\\")
}
