package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"myxb/internal/schedule"
)

type scheduleItem struct {
	ID          uint64    `json:"id"`
	Name        string    `json:"name"`
	EnglishName string    `json:"english_name,omitempty"`
	Start       time.Time `json:"start"`
	End         time.Time `json:"end"`
	Order       int       `json:"order"`
	Block       string    `json:"block"`
	Type        string    `json:"type"`
	Free        bool      `json:"is_free_block"`
	Location    string    `json:"location"`
	Teachers    []string  `json:"teachers"`
	Remark      string    `json:"remark,omitempty"`
}

func reportItem(entry *schedule.Entry, profile string) *scheduleItem {
	if entry == nil {
		return nil
	}
	return &scheduleItem{
		ID: entry.ID, Name: entry.CourseName(), EnglishName: entry.EnglishName,
		Start: entry.Start, End: entry.End, Order: entry.Order, Block: entry.BlockLabel(profile),
		Type: entry.TypeLabel(), Free: entry.IsFreeBlock, Location: entry.Location,
		Teachers: append([]string{}, entry.Teachers...), Remark: entry.Remark,
	}
}

type scheduleDayReport struct {
	Date    string         `json:"date"`
	Profile string         `json:"profile"`
	Entries []scheduleItem `json:"entries"`
	Current *scheduleItem  `json:"current"`
	Next    *scheduleItem  `json:"next"`
}

func reportDay(day schedule.DayView) scheduleDayReport {
	report := scheduleDayReport{Date: day.Date.Format(time.DateOnly), Profile: day.Profile,
		Entries: make([]scheduleItem, 0, len(day.Entries)), Current: reportItem(day.Current, day.Profile), Next: reportItem(day.Next, day.Profile)}
	for i := range day.Entries {
		report.Entries = append(report.Entries, *reportItem(&day.Entries[i], day.Profile))
	}
	return report
}

func jsonReport(report any) (string, error) {
	data, err := json.MarshalIndent(report, "", "  ")
	return string(data), err
}

func entrySentence(entry schedule.Entry, profile string) string {
	s := fmt.Sprintf("%s runs from %s to %s", entry.CourseName(), entry.Start.Format("15:04"), entry.End.Format("15:04"))
	if entry.Order > 0 {
		s += " (block " + entry.BlockLabel(profile) + ")"
	}
	if entry.Location != "" {
		s += " in " + entry.Location
	}
	if teachers := entry.TeacherSummary(); teachers != "" {
		s += " with " + teachers
	}
	if entry.Remark != "" {
		s += ". " + entry.Remark
	}
	return s + "."
}

func plainDay(day schedule.DayView) string {
	var out strings.Builder
	fmt.Fprintf(&out, "Timetable for %s (%s, %s profile).\n", day.Date.Format(time.DateOnly), day.Date.Weekday(), day.Profile)
	if len(day.Entries) == 0 {
		out.WriteString("There are no scheduled items.\n")
	}
	for _, entry := range day.Entries {
		out.WriteString(entrySentence(entry, day.Profile) + "\n")
	}
	return out.String()
}

func dayOutput(format outputFormat, day schedule.DayView) (string, error) {
	switch format {
	case formatJSON:
		return jsonReport(reportDay(day))
	case formatPlain:
		return plainDay(day), nil
	default:
		return renderScheduleDay(day), nil
	}
}

func weekOutput(format outputFormat, week schedule.WeekView) (string, error) {
	switch format {
	case formatJSON:
		days := make([]scheduleDayReport, 0, len(week.Days))
		for _, day := range week.Days {
			days = append(days, reportDay(day))
		}
		return jsonReport(struct {
			Begin   string              `json:"begin"`
			End     string              `json:"end"`
			Profile string              `json:"profile"`
			Days    []scheduleDayReport `json:"days"`
		}{week.Begin.Format(time.DateOnly), week.Begin.AddDate(0, 0, 6).Format(time.DateOnly), week.Profile, days})
	case formatPlain:
		var out strings.Builder
		for _, day := range week.Days {
			out.WriteString(plainDay(day))
		}
		return out.String(), nil
	default:
		return renderScheduleWeek(week), nil
	}
}

func focusOutput(format outputFormat, day schedule.DayView, mode focusMode, next *schedule.Entry, now time.Time) (string, error) {
	switch format {
	case formatJSON:
		return jsonReport(struct {
			AsOf    time.Time     `json:"as_of"`
			Profile string        `json:"profile"`
			Current *scheduleItem `json:"current"`
			Next    *scheduleItem `json:"next"`
		}{now, day.Profile, reportItem(day.Current, day.Profile), reportItem(next, day.Profile)})
	case formatPlain:
		var out strings.Builder
		fmt.Fprintf(&out, "As of %s (%s profile).\n", now.Format(time.RFC3339), day.Profile)
		if day.Current == nil {
			out.WriteString("No class is in session.\n")
		} else {
			out.WriteString("Current class: " + entrySentence(*day.Current, day.Profile) + "\n")
		}
		if next == nil {
			out.WriteString("No upcoming class in the next two weeks.\n")
		} else {
			out.WriteString("Next on " + next.Start.Format(time.DateOnly) + ": " + entrySentence(*next, day.Profile) + "\n")
		}
		return out.String(), nil
	default:
		return renderScheduleFocus(day, mode, next, now), nil
	}
}
