package main

import (
	"os"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/jedib0t/go-pretty/v6/text"
	"golang.org/x/term"
)

func init() {
	// Box borders occupy one cell even when the locale treats ambiguous runes as wide.
	text.OverrideRuneWidthEastAsianWidth(false)
}

// Pipes retain the unbounded layout unless the caller supplies COLUMNS.
func terminalWidth() int {
	if width, _, err := term.GetSize(int(os.Stdout.Fd())); err == nil && width > 0 {
		return width
	}
	width, _ := strconv.Atoi(os.Getenv("COLUMNS"))
	return max(0, width)
}

func wrapDisplay(s string, width int) string {
	if width <= 0 {
		return s
	}
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		if ansi.StringWidth(line) > width {
			lines[i] = ansi.Hardwrap(ansi.Wrap(line, width, ""), width, true)
		}
	}
	return strings.Join(lines, "\n")
}

// Shrink long text columns first, preserving short numeric columns.
func fitWidths(widths []int, budget int) {
	total := 0
	for _, width := range widths {
		total += width
	}
	for total > budget {
		largest := 0
		for i, w := range widths {
			if w > widths[largest] {
				largest = i
			}
		}
		if widths[largest] <= 2 {
			break
		}
		widths[largest]--
		total--
	}
}

func fitRoundedTable(t table.Writer, width int, columns ...int) {
	t.SetColumnConfigs(roundedColumnConfigs(width, columns))
}

func roundedColumnConfigs(width int, columns []int) []table.ColumnConfig {
	// Two padding cells per column, one separator per column and a left border.
	if width > 0 {
		fitWidths(columns, width-3*len(columns)-1)
	}
	configs := make([]table.ColumnConfig, len(columns))
	for i, w := range columns {
		configs[i].Number = i + 1
		if width > 0 {
			configs[i].WidthMax = w
			configs[i].WidthMaxEnforcer = wrapDisplay
		}
	}
	return configs
}
