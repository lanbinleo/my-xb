package main

import (
	"context"
	"fmt"
	"myxb/internal/attendance"
	"myxb/internal/models"
	"sort"
	"strings"
	"time"

	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/urfave/cli/v3"
)

func newAttendanceCommand() *cli.Command {
	return &cli.Command{
		Name:    "attendance",
		Aliases: []string{"att"},
		Usage:   "Show your attendance rate for the current school year",
		Flags:   reportFlags(false),
		Action: func(ctx context.Context, c *cli.Command) error {
			return runAttendanceCommand(c)
		},
	}
}

func runAttendanceCommand(c *cli.Command) error {
	format, err := queryFormat(c)
	if err != nil {
		return err
	}
	apiClient, err := ensureLogin(false)
	if err != nil {
		return fmt.Errorf("not logged in: run 'myxb login' first")
	}

	view, err := attendance.NewService(apiClient).GetYearView()
	if err != nil {
		return err
	}

	content, err := attendanceOutput(format, view)
	if err != nil {
		return err
	}
	return emitQuery(c, format, fmt.Sprintf("myxb_attendance_%d", view.Year), content)
}

func attendanceOutput(format outputFormat, view *attendance.YearView) (string, error) {
	switch format {
	case formatJSON:
		return jsonReport(struct {
			Begin    string                        `json:"begin"`
			End      string                        `json:"end"`
			Total    int                           `json:"total"`
			Rate     float64                       `json:"rate_percent"`
			States   []models.AttendanceStateCount `json:"states"`
			Subjects []attendance.SubjectRow       `json:"subjects"`
		}{view.Begin.Format(time.DateOnly), view.End.Format(time.DateOnly), view.Overall.TotalCount, view.Overall.AttendanceRate, view.Overall.StateCountList, view.Subjects})
	case formatPlain:
		var out strings.Builder
		fmt.Fprintf(&out, "Attendance from %s to %s was %.2f%% across %d sessions.\n", view.Begin.Format(time.DateOnly), view.End.Format(time.DateOnly), view.Overall.AttendanceRate, view.Overall.TotalCount)
		for _, state := range view.Overall.StateCountList {
			fmt.Fprintf(&out, "%s: %d sessions.\n", attendanceStateLabel(state.AttendanceState), state.Count)
		}
		for _, s := range view.Subjects {
			fmt.Fprintf(&out, "%s had %.2f%% attendance across %d sessions (%d normal, %d late, %d early departures, %d absent).\n", s.Name, s.RatePercent, s.Total, s.Normal, s.Late, s.EarlyLeave, s.Absent)
		}
		return out.String(), nil
	default:
		return renderAttendanceView(view), nil
	}
}

func renderAttendanceView(view *attendance.YearView) string {
	var builder strings.Builder

	builder.WriteString(bold(cyan(fmt.Sprintf("%s ~ %s",
		view.Begin.Format("2006-01-02"),
		view.End.Format("2006-01-02"),
	))))
	builder.WriteString(" ")
	builder.WriteString(gray(fmt.Sprintf("School Year %d-%d", view.Year, view.Year+1)))
	builder.WriteString("\n\n")

	rate := view.Overall.AttendanceRate
	builder.WriteString(bold("Attendance Rate: "))
	builder.WriteString(bold(colorizeAttendanceRate(rate, fmt.Sprintf("%.2f%%", rate))))
	builder.WriteString("\n")
	builder.WriteString(renderAttendanceStateCounts(&view.Overall))

	if len(view.Subjects) == 0 {
		builder.WriteString("\n")
		builder.WriteString(yellow("No subject attendance records found for this school year."))
		builder.WriteString("\n")
		return wrapDisplay(builder.String(), terminalWidth())
	}

	if width := terminalWidth(); width > 0 && width < 58 {
		for _, row := range view.Subjects {
			fmt.Fprintf(&builder, "\n%s  %.2f%%\n%d total, %d normal, %d late, %d early, %d absent\n", bold(row.Name), row.RatePercent, row.Total, row.Normal, row.Late, row.EarlyLeave, row.Absent)
		}
		return wrapDisplay(builder.String(), width)
	}
	t := table.NewWriter()
	t.SetStyle(table.StyleRounded)
	fitRoundedTable(t, terminalWidth(), 80, 5, 6, 4, 5, 6, 7)
	t.AppendHeader(table.Row{"Subject", "Total", "Normal", "Late", "Early", "Absent", "Rate"})

	for _, row := range view.Subjects {
		absent := fmt.Sprintf("%d", row.Absent)
		if row.Absent > 0 {
			absent = red(absent)
		}

		t.AppendRow(table.Row{
			asciiDisplayText(row.Name),
			row.Total,
			row.Normal,
			row.Late,
			row.EarlyLeave,
			absent,
			colorizeAttendanceRate(row.RatePercent, fmt.Sprintf("%.2f%%", row.RatePercent)),
		})
	}

	builder.WriteString("\n")
	builder.WriteString(t.Render())
	builder.WriteString("\n")
	return wrapDisplay(builder.String(), terminalWidth())
}

func renderAttendanceStateCounts(overall *models.AttendanceStatisticData) string {
	counts := make([]models.AttendanceStateCount, len(overall.StateCountList))
	copy(counts, overall.StateCountList)
	sort.Slice(counts, func(i, j int) bool {
		return counts[i].AttendanceState < counts[j].AttendanceState
	})

	parts := make([]string, 0, len(counts)+1)
	parts = append(parts, fmt.Sprintf("%s%d", gray("Total: "), overall.TotalCount))
	for _, stateCount := range counts {
		label := attendanceStateLabel(stateCount.AttendanceState)
		parts = append(parts, fmt.Sprintf("%s%d", gray(label+": "), stateCount.Count))
	}

	return strings.Join(parts, "   ") + "\n"
}

// attendanceStateLabel names the known attendance states; unknown ones stay
// conservative instead of guessing.
func attendanceStateLabel(state int) string {
	switch state {
	case 0:
		return "Normal"
	case 3:
		return "Absent"
	default:
		return fmt.Sprintf("State %d", state)
	}
}

func colorizeAttendanceRate(rate float64, text string) string {
	switch {
	case rate >= 95:
		return green(text)
	case rate >= 90:
		return cyan(text)
	case rate >= 80:
		return yellow(text)
	default:
		return red(text)
	}
}
