package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"myxb/internal/models"
)

// Exercise the real argument parser, config/cache lookup, stdout and exit code.
func TestAgentCLI(t *testing.T) {
	if os.Getenv("MYXB_TEST_CHILD") == "1" {
		os.Args = append([]string{"myxb"}, os.Args[3:]...)
		main()
		os.Exit(0)
	}
	home := t.TempDir()
	dir := filepath.Join(home, ".myxb")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"username":"fixture","password_hash":"fixture"}`), 0600); err != nil {
		t.Fatal(err)
	}
	now := time.Now().In(mustTestLocation(t))
	monday := now.AddDate(0, 0, -(int(now.Weekday())+6)%7)
	weeks := map[string]any{}
	name := "高等数学与线性代数 / Études"
	for i := 0; i < 3; i++ {
		start := monday.AddDate(0, 0, 7*i)
		items := []models.ScheduleItem{}
		for j := 0; j < 7; j++ {
			date := start.AddDate(0, 0, j).Format(time.DateOnly)
			items = append(items, models.ScheduleItem{ID: uint64(j + 1), Name: name, ScheduleType: 4, FormalCourseOrder: 1, BeginTime: date + "T08:00:00", EndTime: date + "T08:40:00", PlaygroundName: "A101", TeacherList: []models.ScheduleTeacher{{Name: "张老师"}}})
		}
		key := "fixture|" + start.Format(time.DateOnly) + "_" + start.AddDate(0, 0, 6).Format(time.DateOnly)
		weeks[key] = map[string]any{"items": items, "fetched_at": now.Format(time.RFC3339)}
	}
	data, err := json.Marshal(map[string]any{"weeks": weeks})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "schedule_cache.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	run := func(format string, args ...string) (string, string, error) {
		t.Helper()
		cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestAgentCLI$", "--"}, args...)...)
		cmd.Env = append(os.Environ(), "MYXB_TEST_CHILD=1", "HOME="+home, "USERPROFILE="+home, "MYXB_FORMAT="+format, "COLUMNS=40")
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		return stdout.String(), stderr.String(), err
	}
	path := filepath.Join(home, "exports", "today.json")
	stdout, stderr, err := run("plain", "day", "today", "--json", "-o", path)
	if err != nil || stderr != "" {
		t.Fatalf("day: %v, stderr %s", err, stderr)
	}
	var day scheduleDayReport
	if err := json.Unmarshal([]byte(stdout), &day); err != nil {
		t.Fatalf("day stdout: %v: %s", err, stdout)
	}
	if day.Date != now.Format(time.DateOnly) || len(day.Entries) == 0 || day.Entries[0].Name != name || day.Entries[0].Location != "A101" || day.Entries[0].Teachers[0] != "张老师" {
		t.Fatalf("day: %+v", day)
	}
	saved, err := os.ReadFile(path)
	if err != nil || string(saved) != stdout {
		t.Fatalf("export differs from stdout: %v", err)
	}
	for _, args := range [][]string{{"--json", "schedule", "day", "today"}, {"schedule", "week", "this", "-f", "json"}, {"now", "--json"}, {"next", "--format=json"}} {
		stdout, stderr, err := run("", args...)
		if err != nil || stderr != "" || !json.Valid([]byte(stdout)) {
			t.Fatalf("%v: %v / %s / %s", args, err, stderr, stdout)
		}
	}
	stdout, stderr, err = run("plain", "schedule", "day", "today")
	if err != nil || stderr != "" || !strings.Contains(stdout, name) || strings.ContainsAny(stdout, "\x1b│") {
		t.Fatalf("plain: %v / %s / %s", err, stderr, stdout)
	}
	stdout, stderr, err = run("", "day", "--json", "--plain")
	if err == nil || stdout != "" || !strings.Contains(stderr, "conflicting") {
		t.Fatalf("format conflict: %v / %s / %s", err, stderr, stdout)
	}
	stdout, stderr, err = run("", "day", "--json", "--bogus")
	if err == nil || stdout != "" || stderr == "" {
		t.Fatalf("usage error: %v / %s / %s", err, stderr, stdout)
	}
	stdout, stderr, err = run("", "day", "--json", "--output", path+"/child")
	if err == nil || stdout != "" || stderr == "" {
		t.Fatalf("bad export: %v / %s / %s", err, stderr, stdout)
	}
}
