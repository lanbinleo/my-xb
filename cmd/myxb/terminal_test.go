package main

import (
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
	"myxb/internal/attendance"
	"myxb/internal/models"
	"myxb/internal/schedule"
	"myxb/pkg/gpa"
)

func TestReportsFitTerminal(t *testing.T) {
	name := strings.Repeat("中文课程测试", 6)
	start := time.Date(2026, 4, 6, 8, 0, 0, 0, mustTestLocation(t))
	week := schedule.WeekView{Begin: start, Profile: "highschool"}
	for i := 0; i < 7; i++ {
		day := start.AddDate(0, 0, i)
		item := schedule.Entry{ID: 1, Name: name, Order: 1, Start: day, End: day.Add(time.Hour), Location: "综合教学楼东区301", Teachers: []string{"测试教师"}, ScheduleType: 4}
		week.Days = append(week.Days, schedule.DayView{Date: day, Profile: week.Profile, Entries: []schedule.Entry{item}, IsToday: i == 0, Current: &item})
	}
	subject := gpa.Subject{ID: 1, Name: name, Score: 95, GPA: 4.3}
	tasks := []models.TaskItem{{ID: 1, Name: name}}
	report := semesterReport{Subjects: []gpa.Subject{subject}, TasksBySubject: map[uint64][]models.TaskItem{1: tasks}}
	for _, w := range []int{24, 32, 40, 60, 80, 100, 132, 180} {
		t.Run(strconv.Itoa(w), func(t *testing.T) {
			t.Setenv("COLUMNS", strconv.Itoa(w))
			weekText := renderScheduleWeek(week)
			for _, day := range week.Days {
				if w < 26 {
					if !strings.Contains(weekText, day.Date.Format(time.DateOnly)) {
						t.Fatalf("missing %s", day.Date)
					}
					continue
				}
				if !strings.Contains(weekText, shortWeekdayLabel(day.Date.Weekday())) {
					t.Fatalf("missing %s", day.Date)
				}
			}
			for _, format := range []outputFormat{formatTable, formatHuman} {
				s, _ := renderSemesterReports([]semesterReport{report}, gpaCommandOptions{ShowTasks: true, Format: format})
				assertLineWidth(t, s, w)
			}
			for _, s := range []string{weekText, renderScheduleDay(week.Days[0]), renderAttendanceView(&attendance.YearView{Subjects: []attendance.SubjectRow{{Name: name}}})} {
				assertLineWidth(t, s, w)
			}
		})
	}
}

func assertLineWidth(t *testing.T, s string, limit int) {
	t.Helper()
	if !utf8.ValidString(s) {
		t.Fatal("invalid UTF-8")
	}
	for _, line := range strings.Split(s, "\n") {
		if w := ansi.StringWidth(line); w > limit {
			t.Fatalf("width %d exceeds %d: %q", w, limit, line)
		}
	}
}
