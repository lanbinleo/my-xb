package main

import (
	"fmt"
	"math"
	"myxb/internal/models"
	"myxb/pkg/gpa"

	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/jedib0t/go-pretty/v6/text"
)

const (
	// MaxDisplaySemesters is the maximum number of semesters to display in the list
	MaxDisplaySemesters = 10

	// ElectiveCourseKeyword is used to identify elective courses
	ElectiveCourseKeyword = "Ele"
)

// renderSubjectTable renders a detailed table for a subject.
func renderSubjectTable(subject gpa.Subject, showTasks bool, tasks []models.TaskItem) string {
	if math.IsNaN(subject.Score) {
		return ""
	}

	t := table.NewWriter()
	t.SetStyle(table.StyleRounded)
	t.Style().Format.Header = text.FormatDefault
	columns := []int{100, 20, 7, 7, 17}
	configs := roundedColumnConfigs(terminalWidth(), columns)
	for _, i := range []int{1, 3, 4} {
		configs[i].Align = text.AlignRight
		configs[i].AlignHeader = text.AlignRight
	}
	t.SetColumnConfigs(configs)

	// Subject summary goes in the title so every column keeps one meaning.
	scoreStr := fmt.Sprintf("%.1f", subject.Score)
	if subject.ExtraCredit > 0.0 {
		scoreStr += fmt.Sprintf(" (+%.2f extra)", subject.ExtraCredit)
	}

	typeStr := "Regular"
	if subject.IsWeighted {
		typeStr = "Weighted"
	}
	if subject.IsElective {
		typeStr += " Elective"
	}

	scoreLevel := getScoreLevel(subject)
	title := fmt.Sprintf("%s  %s  %s  %s  %s",
		bold(colorizeByScoreLevel(asciiDisplayText(subject.Name), scoreLevel)),
		bold(scoreStr),
		bold(colorizeByScoreLevel(scoreLevel, scoreLevel)),
		bold(fmt.Sprintf("%.2f", subject.GPA)),
		gray(typeStr),
	)
	t.AppendHeader(table.Row{"Item", "Score", "Level", "GPA", "Weight"})

	tasksByCategory := map[uint64][]models.TaskItem{}
	var uncategorized []models.TaskItem
	if showTasks {
		tasksByCategory = groupTasksByCategory(tasks)
		uncategorized = tasksWithoutKnownCategory(tasks, evaluationProjectIDs(subject.EvaluationDetails))
	}

	for _, evalProject := range subject.EvaluationDetails {
		if !evaluationProjectVisible(evalProject, tasksByCategory) {
			continue
		}
		addEvaluationProjectRows(t, &evalProject, "", "", subject.IsWeighted, tasksByCategory)
	}

	if len(uncategorized) > 0 {
		t.AppendRow(table.Row{gray("Uncategorized"), "", "", "", ""})
		addTaskRows(t, uncategorized, "", subject.IsWeighted)
	}

	if width := terminalWidth(); width > 0 {
		// A long subject name needs its own line budget above the detail table.
		return wrapDisplay(title, width) + "\n" + t.Render()
	}
	t.SetTitle("%s", title)
	return t.Render()
}

// treeBranch returns the connector for a child row and the prefix its own children inherit.
func treeBranch(prefix string, isLast bool) (string, string) {
	if isLast {
		return prefix + "└ ", prefix + "  "
	}
	return prefix + "├ ", prefix + "│ "
}

// addEvaluationProjectRows recursively adds an evaluation project, its nested projects and its tasks.
// linePrefix is drawn before this row's name; childPrefix is inherited by its children.
func addEvaluationProjectRows(t table.Writer, evalProject *models.EvaluationProject, linePrefix, childPrefix string, isWeighted bool, tasksByCategory map[uint64][]models.TaskItem) {
	name := asciiDisplayText(evalProject.EvaluationProjectEName)
	proportionStr := fmt.Sprintf("%.2f%%", evalProject.Proportion)
	if evalProject.ScoreIsNull {
		t.AppendRow(table.Row{
			linePrefix + gray(name),
			gray("--"),
			"",
			"",
			gray(proportionStr),
		})
	} else {
		t.AppendRow(table.Row{
			linePrefix + colorizeByScoreLevel(name, evalProject.ScoreLevel),
			emphasizeByScoreLevel(fmt.Sprintf("%.1f", evalProject.Score), evalProject.ScoreLevel, false),
			emphasizeByScoreLevel(evalProject.ScoreLevel, evalProject.ScoreLevel, false),
			emphasizeByScoreLevel(fmt.Sprintf("%.2f", evalProject.GPA), evalProject.ScoreLevel, false),
			proportionStr,
		})
	}

	var children []models.EvaluationProject
	for _, nestedProject := range evalProject.EvaluationProjectList {
		if evaluationProjectVisible(nestedProject, tasksByCategory) {
			children = append(children, nestedProject)
		}
	}
	tasks := tasksByCategory[evalProject.EvaluationProjectID]

	for i := range children {
		isLast := i == len(children)-1 && len(tasks) == 0
		line, next := treeBranch(childPrefix, isLast)
		addEvaluationProjectRows(t, &children[i], line, next, isWeighted, tasksByCategory)
	}
	addTaskRows(t, tasks, childPrefix, isWeighted)
}

func evaluationProjectVisible(project models.EvaluationProject, tasksByCategory map[uint64][]models.TaskItem) bool {
	if !project.ScoreIsNull || len(tasksByCategory[project.EvaluationProjectID]) > 0 {
		return true
	}
	for _, child := range project.EvaluationProjectList {
		if evaluationProjectVisible(child, tasksByCategory) {
			return true
		}
	}
	return false
}

func addTaskRows(t table.Writer, tasks []models.TaskItem, prefix string, isWeighted bool) {
	for i, task := range tasks {
		line, _ := treeBranch(prefix, i == len(tasks)-1)
		name := asciiDisplayText(task.Name)
		weight, grayWeight := "", ""
		if task.EstimatedSubjectWeight != nil {
			weight = fmt.Sprintf("%.2f%%", *task.EstimatedSubjectWeight)
			grayWeight = gray(weight)
		}

		if task.TotalScore <= 0 {
			// Tasks with no total score are assigned but never graded.
			t.AppendRow(table.Row{line + gray(name), gray("不计分"), "", "", grayWeight})
			continue
		}

		if !taskHasScore(task) {
			t.AppendRow(table.Row{
				line + gray(name),
				gray(fmt.Sprintf("未出分 /%s", formatTaskScore(task.TotalScore))),
				"",
				"",
				grayWeight,
			})
			continue
		}

		pct := *task.Score / task.TotalScore * 100.0
		scoreLevel := gpa.GetScoreLevelFromScore(pct, isWeighted)
		t.AppendRow(table.Row{
			line + colorizeByScoreLevel(name, scoreLevel),
			emphasizeByScoreLevel(fmt.Sprintf("%s/%s", formatTaskScore(*task.Score), formatTaskScore(task.TotalScore)), scoreLevel, false),
			emphasizeByScoreLevel(scoreLevel, scoreLevel, false),
			"",
			weight,
		})
	}
}

// formatTaskScore drops the decimal for whole numbers and keeps one place otherwise.
func formatTaskScore(value float64) string {
	if value == math.Trunc(value) {
		return fmt.Sprintf("%.0f", value)
	}
	return fmt.Sprintf("%.1f", value)
}

// getScoreLevel gets the score level from a subject's evaluation projects
func getScoreLevel(subject gpa.Subject) string {
	// Use the subject's score and weighted status to get the accurate level
	return gpa.GetScoreLevelFromScore(subject.Score, subject.IsWeighted)
}

func emphasizeByScoreLevel(text, scoreLevel string, alwaysBold bool) string {
	if alwaysBold || scoreLevel == "A+" {
		return bold(text)
	}
	return text
}

func groupTasksByCategory(tasks []models.TaskItem) map[uint64][]models.TaskItem {
	grouped := make(map[uint64][]models.TaskItem)
	for _, task := range tasks {
		if task.CategoryID == 0 {
			continue
		}
		grouped[task.CategoryID] = append(grouped[task.CategoryID], task)
	}
	return grouped
}

func evaluationProjectIDs(projects []models.EvaluationProject) map[uint64]bool {
	ids := make(map[uint64]bool)
	var walk func([]models.EvaluationProject)
	walk = func(items []models.EvaluationProject) {
		for _, project := range items {
			if project.EvaluationProjectID != 0 {
				ids[project.EvaluationProjectID] = true
			}
			walk(project.EvaluationProjectList)
		}
	}
	walk(projects)
	return ids
}

func tasksWithoutKnownCategory(tasks []models.TaskItem, knownCategoryIDs map[uint64]bool) []models.TaskItem {
	ungrouped := make([]models.TaskItem, 0)
	for _, task := range tasks {
		if task.CategoryID == 0 || !knownCategoryIDs[task.CategoryID] {
			ungrouped = append(ungrouped, task)
		}
	}
	return ungrouped
}
