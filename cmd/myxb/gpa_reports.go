package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"myxb/internal/api"
	"myxb/internal/models"
	"myxb/pkg/gpa"
	"os"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

type semesterReport struct {
	Semester          models.Semester
	Subjects          []gpa.Subject
	TasksBySubject    map[uint64][]models.TaskItem
	Result            gpa.CalculatedGPA
	OfficialGPA       *float64
	OfficialGPAErr    error
	Warnings          []string
	EstimatedSubjects []string
	TaskCacheStats    taskDetailCacheStats
}

type jsonOutput struct {
	Version string               `json:"version"`
	Reports []jsonSemesterReport `json:"reports"`
}

type jsonSemesterReport struct {
	Semester jsonSemesterMeta    `json:"semester"`
	Summary  jsonSummary         `json:"summary"`
	Subjects []jsonSubjectReport `json:"subjects"`
}

type jsonSemesterMeta struct {
	ID       uint64 `json:"id"`
	Year     uint64 `json:"year"`
	YearEnd  uint64 `json:"year_end"`
	Semester uint64 `json:"semester"`
	IsNow    bool   `json:"is_now"`
	Label    string `json:"label"`
}

type jsonSummary struct {
	WeightedGPA       *float64 `json:"weighted_gpa"`
	MaxGPA            *float64 `json:"max_gpa"`
	UnweightedGPA     *float64 `json:"unweighted_gpa"`
	UnweightedMaxGPA  *float64 `json:"unweighted_max_gpa"`
	OfficialGPA       *float64 `json:"official_gpa,omitempty"`
	OfficialGPAError  string   `json:"official_gpa_error,omitempty"`
	OfficialDiff      *float64 `json:"official_diff,omitempty"`
	SubjectCount      int      `json:"subject_count"`
	EstimatedSubjects []string `json:"estimated_from_tasks,omitempty"`
	Warnings          []string `json:"warnings,omitempty"`
}

type jsonSubjectReport struct {
	ID                uint64                  `json:"id"`
	Name              string                  `json:"name"`
	ASCIIName         string                  `json:"ascii_name"`
	Score             *float64                `json:"score"`
	OfficialScore     *float64                `json:"official_score,omitempty"`
	ExtraCredit       float64                 `json:"extra_credit,omitempty"`
	GPA               *float64                `json:"gpa"`
	UnweightedGPA     *float64                `json:"unweighted_gpa"`
	MaxGPA            *float64                `json:"max_gpa"`
	UnweightedMaxGPA  *float64                `json:"unweighted_max_gpa"`
	Weight            float64                 `json:"weight"`
	IsWeighted        bool                    `json:"is_weighted"`
	IsElective        bool                    `json:"is_elective"`
	IsInGrade         bool                    `json:"is_in_grade"`
	Type              string                  `json:"type"`
	EvaluationDetails []jsonEvaluationProject `json:"evaluation_details"`
	Tasks             []models.TaskItem       `json:"tasks,omitempty"`
}

type jsonEvaluationProject struct {
	Name       string                  `json:"name"`
	ASCIIName  string                  `json:"ascii_name"`
	Proportion float64                 `json:"proportion"`
	Score      float64                 `json:"score"`
	ScoreLevel string                  `json:"score_level"`
	GPA        float64                 `json:"gpa"`
	Children   []jsonEvaluationProject `json:"children,omitempty"`
}

func calculateGPA(apiClient *api.API, opts gpaCommandOptions) error {
	reports, err := collectSemesterReports(apiClient, opts)
	if err != nil {
		return err
	}

	rendered, err := renderSemesterReports(reports, opts)
	if err != nil {
		return err
	}

	rendered = strings.TrimRight(rendered, "\n") + "\n"
	if err := maybeExportOutput(rendered, reports, opts); err != nil {
		return err
	}
	_, err = fmt.Print(rendered)
	return err
}

func collectSemesterReports(apiClient *api.API, opts gpaCommandOptions) ([]semesterReport, error) {
	logProgress(opts, "Fetching semesters...")
	semesters, err := apiClient.GetSemesters()
	if err != nil {
		return nil, fmt.Errorf("failed to get semesters: %w", err)
	}

	selectedSemesters, err := resolveSemesterSelection(semesters, opts)
	if err != nil {
		return nil, err
	}

	reports := make([]semesterReport, 0, len(selectedSemesters))
	for _, semester := range selectedSemesters {
		if !opts.suppressProgress() {
			fmt.Println()
			printSuccess("Calculating GPA for " + semesterLabel(semester))
			fmt.Println()
		}

		report, err := collectSingleSemesterReport(apiClient, semester, opts)
		if err != nil {
			return nil, err
		}
		reports = append(reports, report)
	}

	return reports, nil
}

func collectSingleSemesterReport(apiClient *api.API, semester models.Semester, opts gpaCommandOptions) (semesterReport, error) {
	logProgress(opts, "Fetching subjects...")
	subjects, err := apiClient.GetSubjectList(semester.ID)
	if err != nil {
		return semesterReport{}, fmt.Errorf("failed to get subjects: %w", err)
	}

	if !opts.suppressProgress() {
		printSuccess(fmt.Sprintf("Found %d subjects", len(subjects)))
		fmt.Println()
	}

	logProgress(opts, "Fetching semester-wide scores...")
	semesterScores, err := apiClient.GetSemesterDynamicScore(semester.ID)
	if err != nil {
		return semesterReport{}, fmt.Errorf("failed to get semester-wide scores for %s: %w", semesterLabel(semester), err)
	}

	semesterScoreMap := make(map[uint64]*models.SubjectDynamicScore)
	for idx := range semesterScores {
		semesterScoreMap[semesterScores[idx].SubjectID] = &semesterScores[idx]
	}

	calculatedSubjects := []gpa.Subject{}
	subjectTasksMap := make(map[uint64][]models.TaskItem)
	warnings := []string{}
	estimatedSubjects := []string{}
	taskCache, err := loadTaskDetailCache(opts.RefreshTaskCache)
	if err != nil {
		return semesterReport{}, fmt.Errorf("failed to load task detail cache: %w", err)
	}

	logProgress(opts, "Fetching scores for each subject...")
	if !opts.suppressProgress() {
		fmt.Println()
	}

	degradeSubject := func(subject models.SubjectSimple, detail *models.SubjectDetail, action string, err error) {
		calculated, warning := degradedSubjectReport(subject, detail, semesterScoreMap[subject.ID], fmt.Sprintf("%s: %v", action, err))
		calculatedSubjects = append(calculatedSubjects, calculated)
		warnings = append(warnings, warning)
	}

	for _, subject := range subjects {
		dynamicInfo := semesterScoreMap[subject.ID]

		tasks, err := apiClient.GetTaskList(semester.ID, subject.ID)
		if err != nil {
			degradeSubject(subject, nil, "failed to get tasks", err)
			continue
		}
		if len(tasks) == 0 {
			warnings = append(warnings, fmt.Sprintf("Skipped %s: no learning tasks returned", subject.Name))
			continue
		}

		taskDetails := make(map[uint64]*models.SubjectDetail)
		detail, _, err := taskCache.detailFor(apiClient, tasks[0])
		if err != nil {
			degradeSubject(subject, nil, fmt.Sprintf("failed to get task detail for task %d", tasks[0].ID), err)
			continue
		}
		taskDetails[tasks[0].ID] = detail

		dynamicScore, err := apiClient.GetDynamicScoreDetail(detail.ClassID, subject.ID, semester.ID)
		if err != nil {
			// The score-detail endpoint can reject courses whose aggregated
			// scores were never synced to the mobile API. Task-level scores
			// and category paths are still available, so rebuild the
			// evaluation tree from them instead of skipping the subject.
			fallback, fallbackErr := estimateDynamicScoreFromTasks(apiClient, taskCache, subject, tasks, taskDetails, &warnings)
			if fallbackErr != nil {
				degradeSubject(subject, detail, "failed to get score detail", err)
				continue
			}
			dynamicScore = fallback
			estimatedSubjects = append(estimatedSubjects, subject.Name)
		}

		isElective := strings.Contains(subject.Name, ElectiveCourseKeyword)
		calculatedSubject := gpa.ProcessSubject(detail, dynamicScore, dynamicInfo, isElective)
		calculatedSubjects = append(calculatedSubjects, calculatedSubject)

		if opts.ShowTasks {
			for _, task := range tasks[1:] {
				taskDetail, _, err := taskCache.detailFor(apiClient, task)
				if err != nil {
					warnings = append(warnings, fmt.Sprintf("Could not load all task details for %s: %v", subject.Name, err))
					break
				}
				taskDetails[task.ID] = taskDetail
			}
			tasks = attachTaskDetailMetadata(tasks, taskDetails, calculatedSubject.EvaluationDetails)
		}

		subjectTasksMap[subject.ID] = tasks
	}

	if err := taskCache.save(); err != nil {
		warnings = append(warnings, fmt.Sprintf("Could not save task detail cache: %v", err))
	}

	result := gpa.CalculateGPA(calculatedSubjects)
	officialGPA, officialGPAErr := apiClient.GetGPA(semester.ID)

	return semesterReport{
		Semester:          semester,
		Subjects:          calculatedSubjects,
		TasksBySubject:    subjectTasksMap,
		Result:            result,
		OfficialGPA:       officialGPA,
		OfficialGPAErr:    officialGPAErr,
		Warnings:          warnings,
		EstimatedSubjects: estimatedSubjects,
		TaskCacheStats:    taskCache.stats(),
	}, nil
}

// degradedSubjectReport builds an official-score-only fallback for a subject
// whose score details cannot be fetched (for example when a course's scores
// have not been synced to the mobile API). ProcessSubject prefers the official
// semester score over the evaluation-project breakdown, so an empty
// DynamicScoreData keeps the GPA contribution identical to a full fetch; the
// subject only loses its per-category details. Without an official score the
// returned subject keeps a NaN score and is excluded from GPA calculation.
func degradedSubjectReport(subject models.SubjectSimple, detail *models.SubjectDetail, dynamicInfo *models.SubjectDynamicScore, reason string) (gpa.Subject, string) {
	if detail == nil {
		var classID uint64
		if dynamicInfo != nil {
			classID = dynamicInfo.ClassID
		}
		detail = &models.SubjectDetail{
			SubjectID:   subject.ID,
			SubjectName: subject.Name,
			ClassID:     classID,
		}
	}

	isElective := strings.Contains(subject.Name, ElectiveCourseKeyword)
	calculated := gpa.ProcessSubject(detail, &models.DynamicScoreData{}, dynamicInfo, isElective)

	warning := fmt.Sprintf("Skipped %s: %s", subject.Name, reason)
	if dynamicInfo != nil && dynamicInfo.SubjectScore != nil && dynamicInfo.SubjectTotalScore > 0 {
		warning = fmt.Sprintf("Used official score only for %s: %s", subject.Name, reason)
	}
	return calculated, warning
}

// estimateDynamicScoreFromTasks rebuilds a subject's evaluation-project tree
// from task-level data when the score-detail API rejects the course (for
// example "该课程成绩未同步到移动端，无法查看成绩详情"). It loads the missing task
// details through the cache, aggregates synced task scores per category, and
// returns an error only when no scored task is left to build from.
func estimateDynamicScoreFromTasks(apiClient *api.API, taskCache *taskDetailCache, subject models.SubjectSimple, tasks []models.TaskItem, taskDetails map[uint64]*models.SubjectDetail, warnings *[]string) (*models.DynamicScoreData, error) {
	for _, task := range tasks {
		if _, ok := taskDetails[task.ID]; ok {
			continue
		}
		taskDetail, _, err := taskCache.detailFor(apiClient, task)
		if err != nil {
			*warnings = append(*warnings, fmt.Sprintf("Could not load all task details for %s: %v", subject.Name, err))
			continue
		}
		taskDetails[task.ID] = taskDetail
	}

	projects := gpa.BuildEvaluationFromTasks(tasks, taskDetails, gpa.IsWeightedSubject(subject.Name))
	if math.IsNaN(gpa.CalculateSubjectScore(projects)) {
		return nil, fmt.Errorf("no synced task scores available")
	}

	return &models.DynamicScoreData{EvaluationProjectList: projects}, nil
}

func resolveSemesterSelection(semesters []models.Semester, opts gpaCommandOptions) ([]models.Semester, error) {
	if len(semesters) == 0 {
		return nil, fmt.Errorf("no semesters found")
	}

	selector := strings.TrimSpace(opts.SemesterSelector)
	if selector == "" {
		if !opts.Clean {
			selected, err := promptForSemesterSelection(semesters)
			if err != nil {
				return nil, err
			}
			return []models.Semester{*selected}, nil
		}

		if current := currentSemester(semesters); current != nil {
			return []models.Semester{*current}, nil
		}

		return []models.Semester{semesters[len(semesters)-1]}, nil
	}

	selected := make([]models.Semester, 0)
	seen := make(map[uint64]bool)

	for _, token := range strings.Split(selector, ",") {
		token = strings.TrimSpace(token)
		if token == "" {
			continue
		}

		matches, err := matchSemesterSelector(semesters, token)
		if err != nil {
			return nil, err
		}

		for _, semester := range matches {
			if !seen[semester.ID] {
				selected = append(selected, semester)
				seen[semester.ID] = true
			}
		}
	}

	if len(selected) == 0 {
		return nil, fmt.Errorf("no semesters matched %q", selector)
	}

	return selected, nil
}

func promptForSemesterSelection(semesters []models.Semester) (*models.Semester, error) {
	fmt.Println()

	currentIdx := -1
	displayCount := len(semesters)
	if displayCount > MaxDisplaySemesters {
		displayCount = MaxDisplaySemesters
	}

	for idx := displayCount - 1; idx >= 0; idx-- {
		suffix := ""
		if semesters[idx].IsNow {
			suffix = cyan(" (current)")
			currentIdx = idx
		}
		fmt.Printf("%s %s%s\n", gray(fmt.Sprintf("[%d]", idx)), semesterLabel(semesters[idx]), suffix)
	}

	fmt.Println()

	if currentIdx >= 0 {
		fmt.Printf("Select a semester to calculate GPA for (default %s): ", gray(fmt.Sprintf("[%d]", currentIdx)))
	} else {
		fmt.Print("Select a semester to calculate GPA for: ")
	}

	reader := bufio.NewReader(os.Stdin)
	input, err := reader.ReadString('\n')
	if err != nil {
		return nil, fmt.Errorf("failed to read semester selection: %w", err)
	}
	input = strings.TrimSpace(input)

	if input == "" && currentIdx >= 0 {
		return &semesters[currentIdx], nil
	}

	selectedIndex, err := strconv.Atoi(input)
	if err != nil || selectedIndex < 0 || selectedIndex >= len(semesters) {
		return nil, fmt.Errorf("invalid semester selection")
	}

	return &semesters[selectedIndex], nil
}

func matchSemesterSelector(semesters []models.Semester, token string) ([]models.Semester, error) {
	lowerToken := strings.ToLower(strings.TrimSpace(token))

	switch lowerToken {
	case "current":
		current := currentSemester(semesters)
		if current == nil {
			return nil, fmt.Errorf("no current semester found")
		}
		return []models.Semester{*current}, nil
	case "all":
		return semesters, nil
	}

	if index, err := strconv.Atoi(token); err == nil {
		if index < 0 || index >= len(semesters) {
			return nil, fmt.Errorf("semester index %d out of range", index)
		}
		return []models.Semester{semesters[index]}, nil
	}

	parts := strings.Split(token, "-")
	switch len(parts) {
	case 2:
		first, errFirst := strconv.ParseUint(parts[0], 10, 64)
		second, errSecond := strconv.ParseUint(parts[1], 10, 64)
		if errFirst != nil || errSecond != nil {
			break
		}

		if second <= 3 {
			return filterSemesters(semesters, func(semester models.Semester) bool {
				return semester.Year == first && semester.Semester == second
			}, token)
		}

		if second == first+1 {
			return filterSemesters(semesters, func(semester models.Semester) bool {
				return semester.Year == first
			}, token)
		}
	case 3:
		first, errFirst := strconv.ParseUint(parts[0], 10, 64)
		second, errSecond := strconv.ParseUint(parts[1], 10, 64)
		third, errThird := strconv.ParseUint(parts[2], 10, 64)
		if errFirst == nil && errSecond == nil && errThird == nil && second == first+1 {
			return filterSemesters(semesters, func(semester models.Semester) bool {
				return semester.Year == first && semester.Semester == third
			}, token)
		}
	}

	return nil, fmt.Errorf("unsupported semester selector %q", token)
}

func filterSemesters(semesters []models.Semester, match func(models.Semester) bool, token string) ([]models.Semester, error) {
	filtered := make([]models.Semester, 0)
	for _, semester := range semesters {
		if match(semester) {
			filtered = append(filtered, semester)
		}
	}

	if len(filtered) == 0 {
		return nil, fmt.Errorf("no semesters matched %q", token)
	}

	return filtered, nil
}

func currentSemester(semesters []models.Semester) *models.Semester {
	for idx := range semesters {
		if semesters[idx].IsNow {
			return &semesters[idx]
		}
	}
	return nil
}

func renderSemesterReports(reports []semesterReport, opts gpaCommandOptions) (string, error) {
	switch opts.Format {
	case formatTable:
		return wrapDisplay(renderTableReports(reports, opts), terminalWidth()), nil
	case formatPlain:
		return renderPlainReports(reports, opts), nil
	case formatMarkdown:
		return renderMarkdownReports(reports, opts), nil
	case formatJSON:
		return renderJSONReports(reports, opts)
	default:
		return wrapDisplay(renderHumanReports(reports, opts), terminalWidth()), nil
	}
}

func renderHumanReports(reports []semesterReport, opts gpaCommandOptions) string {
	var out strings.Builder
	for idx, report := range reports {
		if len(reports) > 1 {
			out.WriteString(bold(semesterLabel(report.Semester)))
			out.WriteString("\n\n")
		}

		for _, subject := range report.Subjects {
			out.WriteString(renderSubjectTable(subject, opts.ShowTasks, report.TasksBySubject[subject.ID]))
			out.WriteString("\n\n")
		}

		out.WriteString(renderHumanSummary(report, opts))

		if idx < len(reports)-1 {
			out.WriteString("\n\n")
		}
	}
	return strings.TrimRight(out.String(), "\n")
}

func renderHumanSummary(report semesterReport, opts gpaCommandOptions) string {
	var out strings.Builder
	ruleWidth := 45
	if width := terminalWidth(); width > 0 {
		ruleWidth = min(ruleWidth, width)
	}
	rule := strings.Repeat("-", ruleWidth)
	if !opts.suppressProgress() {
		out.WriteString(blue("i"))
		out.WriteString(" Calculating final GPA...\n")
	}

	out.WriteString("\n")
	out.WriteString(rule)
	out.WriteString("\n")

	if math.IsNaN(report.Result.WeightedGPA) {
		out.WriteString(yellow("!"))
		out.WriteString(" Unable to calculate GPA - no valid subjects found")
		if warningText := renderWarnings(report.Warnings, true); warningText != "" {
			out.WriteString("\n\n")
			out.WriteString(warningText)
		}
		return out.String()
	}

	out.WriteString(fmt.Sprintf("%s %.2f / %.2f %s\n",
		bold("Weighted GPA:"),
		report.Result.WeightedGPA,
		report.Result.MaxGPA,
		gray(fmt.Sprintf("(%.1f%%)", report.Result.WeightedGPA/report.Result.MaxGPA*100))))

	out.WriteString(fmt.Sprintf("%s %.2f / %.2f %s\n",
		bold("Unweighted GPA:"),
		report.Result.UnweightedGPA,
		report.Result.UnweightedMaxGPA,
		gray(fmt.Sprintf("(%.1f%%)", report.Result.UnweightedGPA/report.Result.UnweightedMaxGPA*100))))

	if notice := renderEstimateNotice(report.EstimatedSubjects, true); notice != "" {
		out.WriteString("\n")
		out.WriteString(notice)
		out.WriteString("\n")
	}

	if warningText := renderWarnings(report.Warnings, true); warningText != "" {
		out.WriteString("\n")
		out.WriteString(warningText)
		out.WriteString("\n")
	}

	out.WriteString("\n")

	if report.OfficialGPA != nil {
		diff := report.Result.WeightedGPA - *report.OfficialGPA
		if math.Abs(diff) > 0.01 {
			sign := "+"
			color := red
			if diff < 0 {
				sign = ""
				color = green
			}
			diffStr := color(fmt.Sprintf("(%s%.2f)", sign, diff))
			out.WriteString(fmt.Sprintf("%s %.2f %s\n", bold("Official GPA:"), *report.OfficialGPA, diffStr))

			out.WriteString(rule)
			out.WriteString(fmt.Sprintf("\n\n%s%.2f%s\n%s\n%s\n%s\n",
				bold("Hi! We found a discrepancy of "),
				diff,
				bold(" points in the GPA calculation."),
				"This may be caused by special courses that are "+yellow("weighted differently or excluded")+" from official GPA calculation.",
				"Please report this to the developers so we can improve the accuracy.",
				"Thank you!"))
		} else {
			out.WriteString(fmt.Sprintf("%s %.2f\n", bold("Official GPA:"), *report.OfficialGPA))
			out.WriteString(rule)
		}
	} else if report.OfficialGPAErr != nil {
		out.WriteString(yellow("Official GPA unavailable: " + report.OfficialGPAErr.Error()))
		out.WriteString("\n")
		out.WriteString(rule)
	} else {
		out.WriteString(gray("Official GPA not yet published"))
		out.WriteString("\n")
		out.WriteString(rule)
	}

	out.WriteString("\n")
	if !opts.suppressProgress() {
		out.WriteString(green("✓"))
		out.WriteString(" ")
		out.WriteString(fmt.Sprintf("Calculated GPA from %d subjects", len(report.Result.Subjects)))
		if notice := renderTaskCacheNotice(report.TaskCacheStats, opts, true); notice != "" {
			out.WriteString("\n\n")
			out.WriteString(notice)
		}
	}
	return out.String()
}

func renderTableReports(reports []semesterReport, opts gpaCommandOptions) string {
	var out strings.Builder

	for reportIdx, report := range reports {
		if math.IsNaN(report.Result.WeightedGPA) {
			out.WriteString("Semester: " + semesterLabel(report.Semester) + "\nNo GPA data available.\n")
			if warningText := renderWarnings(report.Warnings, false); warningText != "" {
				out.WriteString(warningText)
			}
			continue
		}

		out.WriteString("Semester: " + semesterLabel(report.Semester) + "\n")
		out.WriteString(fmt.Sprintf(
			"GPA: weighted %.2f/%.2f | unweighted %.2f/%.2f",
			report.Result.WeightedGPA,
			report.Result.MaxGPA,
			report.Result.UnweightedGPA,
			report.Result.UnweightedMaxGPA,
		))
		if report.OfficialGPA != nil {
			out.WriteString(fmt.Sprintf(" | official %.2f", *report.OfficialGPA))
		} else if report.OfficialGPAErr != nil {
			out.WriteString(" | official unavailable")
		}
		out.WriteString("\n")
		if notice := renderEstimateNotice(report.EstimatedSubjects, false); notice != "" {
			out.WriteString(notice)
			out.WriteString("\n")
		}
		if warningText := renderWarnings(report.Warnings, false); warningText != "" {
			out.WriteString(warningText)
			out.WriteString("\n")
		}

		for subjectIdx, subject := range report.Subjects {
			if subjectIdx == 0 {
				out.WriteString("\n")
			}
			out.WriteString("Subject: " + asciiDisplayText(subject.Name) + "\n")
			out.WriteString(paddedColumns(
				[]int{7, 6, 5, 8},
				[]string{"Score", "Level", "GPA", "Type"},
			))
			out.WriteString("\n")
			out.WriteString(paddedColumns(
				[]int{7, 6, 5, 8},
				[]string{
					fmt.Sprintf("%.1f", subject.Score),
					getScoreLevel(subject),
					fmt.Sprintf("%.2f", subject.GPA),
					subjectTypeLabel(subject),
				},
			))
			out.WriteString("\n")

			if opts.ShowTasks {
				tasks := report.TasksBySubject[subject.ID]
				if len(tasks) > 0 {
					out.WriteString("\n")
					out.WriteString(paddedColumns(
						[]int{34, 8, 10, 6, 26, 8},
						[]string{"Task", "Status", "Score", "Pct", "Category", "Weight"},
					))
					out.WriteString("\n")
					for _, task := range tasks {
						out.WriteString(paddedColumns(
							[]int{34, 8, 10, 6, 26, 8},
							[]string{
								asciiDisplayText(task.Name),
								taskStatusCode(task),
								taskScoreDisplaySpaced(task),
								taskPctDisplayForTable(task),
								taskCategoryDisplay(task),
								taskWeightDisplay(task),
							},
						))
						out.WriteString("\n")
					}
				}
			}
		}

		if reportIdx < len(reports)-1 {
			out.WriteString("\n")
		}
	}
	return strings.TrimRight(out.String(), "\n")
}

func renderPlainReports(reports []semesterReport, opts gpaCommandOptions) string {
	var out strings.Builder
	for reportIdx, report := range reports {
		out.WriteString("Semester: " + semesterLabel(report.Semester) + "\n")
		if math.IsNaN(report.Result.WeightedGPA) {
			out.WriteString("No GPA data available.\n")
			if warningText := renderWarnings(report.Warnings, false); warningText != "" {
				out.WriteString(warningText)
			}
		} else {
			out.WriteString(fmt.Sprintf("Weighted GPA: %.2f / %.2f\n", report.Result.WeightedGPA, report.Result.MaxGPA))
			out.WriteString(fmt.Sprintf("Unweighted GPA: %.2f / %.2f\n", report.Result.UnweightedGPA, report.Result.UnweightedMaxGPA))
			if report.OfficialGPA != nil {
				out.WriteString(fmt.Sprintf("Official GPA: %.2f\n", *report.OfficialGPA))
			} else if report.OfficialGPAErr != nil {
				out.WriteString(fmt.Sprintf("Official GPA unavailable: %v\n", report.OfficialGPAErr))
			}
			out.WriteString(fmt.Sprintf("Subjects: %d\n", len(report.Result.Subjects)))
			if notice := renderEstimateNotice(report.EstimatedSubjects, false); notice != "" {
				out.WriteString(notice)
				out.WriteString("\n")
			}
			if warningText := renderWarnings(report.Warnings, false); warningText != "" {
				out.WriteString(warningText)
			}
		}
		for _, subject := range report.Subjects {
			if math.IsNaN(subject.Score) {
				fmt.Fprintf(&out, "\n%s has no published score.\n", subject.Name)
			} else {
				fmt.Fprintf(&out, "\n%s (%s) scored %.1f, grade %s, with a GPA of %.2f.\n", subject.Name, subjectTypeLabel(subject), subject.Score, getScoreLevel(subject), subject.GPA)
			}
			if opts.ShowTasks {
				for _, task := range report.TasksBySubject[subject.ID] {
					fmt.Fprintf(&out, "Task %s is %s", task.Name, taskStatusCode(task))
					if taskHasScore(task) {
						fmt.Fprintf(&out, " with a score of %s", taskScoreDisplaySpaced(task))
					}
					if pct := taskPctDisplay(task); pct != "-" {
						out.WriteString(" (" + pct + "%)")
					}
					if category := taskCategoryDisplay(task); category != "-" {
						out.WriteString(" in " + category)
					}
					if weight := taskWeightDisplay(task); weight != "-" {
						out.WriteString(", estimated weight " + weight)
					}
					out.WriteString(".\n")
				}
			}
		}
		if reportIdx < len(reports)-1 {
			out.WriteString("\n")
		}
	}
	return strings.TrimRight(out.String(), "\n")
}

func renderMarkdownReports(reports []semesterReport, opts gpaCommandOptions) string {
	var out strings.Builder
	for reportIdx, report := range reports {
		out.WriteString("## " + semesterLabel(report.Semester) + "\n\n")
		if math.IsNaN(report.Result.WeightedGPA) {
			out.WriteString("- No GPA data available\n")
			for _, warning := range report.Warnings {
				out.WriteString("- Warning: " + asciiDisplayText(warning) + "\n")
			}
		} else {
			out.WriteString(fmt.Sprintf("- Weighted GPA: %.2f / %.2f\n", report.Result.WeightedGPA, report.Result.MaxGPA))
			out.WriteString(fmt.Sprintf("- Unweighted GPA: %.2f / %.2f\n", report.Result.UnweightedGPA, report.Result.UnweightedMaxGPA))
			if report.OfficialGPA != nil {
				out.WriteString(fmt.Sprintf("- Official GPA: %.2f\n", *report.OfficialGPA))
			} else if report.OfficialGPAErr != nil {
				out.WriteString(fmt.Sprintf("- Official GPA unavailable: %v\n", report.OfficialGPAErr))
			}
			out.WriteString(fmt.Sprintf("- Subjects: %d\n", len(report.Result.Subjects)))
			if notice := renderEstimateNotice(report.EstimatedSubjects, false); notice != "" {
				out.WriteString("- " + strings.TrimPrefix(notice, "Note: ") + "\n")
			}
			for _, warning := range report.Warnings {
				out.WriteString("- Warning: " + asciiDisplayText(warning) + "\n")
			}
		}
		for _, subject := range report.Subjects {
			out.WriteString("\n### " + asciiDisplayText(subject.Name) + "\n")
			out.WriteString(fmt.Sprintf("- Score: %.1f\n", subject.Score))
			out.WriteString(fmt.Sprintf("- Level: %s\n", getScoreLevel(subject)))
			out.WriteString(fmt.Sprintf("- GPA: %.2f\n", subject.GPA))
			out.WriteString(fmt.Sprintf("- Type: %s\n", subjectTypeLabel(subject)))
			if opts.ShowTasks {
				out.WriteString("\nTasks:\n")
				for _, task := range report.TasksBySubject[subject.ID] {
					out.WriteString(fmt.Sprintf("- %s: %s, %s", asciiDisplayText(task.Name), taskStatusCode(task), taskScoreDisplaySpaced(task)))
					if pct := taskPctDisplay(task); pct != "-" {
						out.WriteString(", " + pct + "%")
					}
					if category := taskCategoryDisplay(task); category != "-" {
						out.WriteString(", " + category)
					}
					if weight := taskWeightDisplay(task); weight != "-" {
						out.WriteString(", est. weight " + weight)
					}
					out.WriteString("\n")
				}
			}
		}
		if reportIdx < len(reports)-1 {
			out.WriteString("\n")
		}
	}
	return strings.TrimRight(out.String(), "\n")
}

func renderJSONReports(reports []semesterReport, opts gpaCommandOptions) (string, error) {
	payload := jsonOutput{
		Version: version,
		Reports: make([]jsonSemesterReport, 0, len(reports)),
	}

	for _, report := range reports {
		summary := jsonSummary{
			WeightedGPA:       nullableJSONFloat(report.Result.WeightedGPA),
			MaxGPA:            nullableJSONFloat(report.Result.MaxGPA),
			UnweightedGPA:     nullableJSONFloat(report.Result.UnweightedGPA),
			UnweightedMaxGPA:  nullableJSONFloat(report.Result.UnweightedMaxGPA),
			OfficialGPA:       report.OfficialGPA,
			OfficialGPAError:  errorString(report.OfficialGPAErr),
			SubjectCount:      len(report.Result.Subjects),
			EstimatedSubjects: report.EstimatedSubjects,
			Warnings:          report.Warnings,
		}
		if report.OfficialGPA != nil && !math.IsNaN(report.Result.WeightedGPA) {
			diff := report.Result.WeightedGPA - *report.OfficialGPA
			summary.OfficialDiff = &diff
		}

		jsonSubjects := make([]jsonSubjectReport, 0, len(report.Subjects))
		for _, subject := range report.Subjects {
			jsonSubject := jsonSubjectReport{
				ID:                subject.ID,
				Name:              subject.Name,
				ASCIIName:         asciiDisplayText(subject.Name),
				Score:             nullableJSONFloat(subject.Score),
				OfficialScore:     subject.OfficialScore,
				ExtraCredit:       subject.ExtraCredit,
				GPA:               nullableJSONFloat(subject.GPA),
				UnweightedGPA:     nullableJSONFloat(subject.UnweightedGPA),
				MaxGPA:            nullableJSONFloat(subject.MaxGPA),
				UnweightedMaxGPA:  nullableJSONFloat(subject.UnweightedMaxGPA),
				Weight:            subject.Weight,
				IsWeighted:        subject.IsWeighted,
				IsElective:        subject.IsElective,
				IsInGrade:         subject.IsInGrade,
				Type:              subjectTypeCode(subject),
				EvaluationDetails: convertEvaluationProjects(subject.EvaluationDetails),
			}
			if opts.ShowTasks {
				jsonSubject.Tasks = report.TasksBySubject[subject.ID]
			}
			jsonSubjects = append(jsonSubjects, jsonSubject)
		}

		payload.Reports = append(payload.Reports, jsonSemesterReport{
			Semester: jsonSemesterMeta{
				ID:       report.Semester.ID,
				Year:     report.Semester.Year,
				YearEnd:  report.Semester.Year + 1,
				Semester: report.Semester.Semester,
				IsNow:    report.Semester.IsNow,
				Label:    semesterLabel(report.Semester),
			},
			Summary:  summary,
			Subjects: jsonSubjects,
		})
	}

	encoded, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return "", fmt.Errorf("failed to encode JSON output: %w", err)
	}

	return string(encoded), nil
}

func convertEvaluationProjects(projects []models.EvaluationProject) []jsonEvaluationProject {
	out := make([]jsonEvaluationProject, 0, len(projects))
	for _, project := range projects {
		if project.ScoreIsNull {
			continue
		}
		out = append(out, jsonEvaluationProject{
			Name:       project.EvaluationProjectEName,
			ASCIIName:  asciiDisplayText(project.EvaluationProjectEName),
			Proportion: project.Proportion,
			Score:      project.Score,
			ScoreLevel: project.ScoreLevel,
			GPA:        project.GPA,
			Children:   convertEvaluationProjects(project.EvaluationProjectList),
		})
	}
	return out
}

func semesterLabel(semester models.Semester) string {
	return fmt.Sprintf("%d-%d Semester %d", semester.Year, semester.Year+1, semester.Semester)
}

func subjectTypeCode(subject gpa.Subject) string {
	switch {
	case subject.IsWeighted && subject.IsElective:
		return "weighted_elective"
	case subject.IsWeighted:
		return "weighted"
	case subject.IsElective:
		return "elective"
	default:
		return "regular"
	}
}

func taskScoreDisplay(task models.TaskItem) string {
	if taskHasScore(task) {
		return fmt.Sprintf("%.0f/%.0f", *task.Score, task.TotalScore)
	}
	return fmt.Sprintf("-/%.0f", task.TotalScore)
}

func taskScoreDisplaySpaced(task models.TaskItem) string {
	if taskHasScore(task) {
		return fmt.Sprintf("%.0f / %.0f", *task.Score, task.TotalScore)
	}
	return fmt.Sprintf("- / %.0f", task.TotalScore)
}

func taskPctDisplay(task models.TaskItem) string {
	if taskHasScore(task) {
		return fmt.Sprintf("%.1f", *task.Score/task.TotalScore*100.0)
	}
	return "-"
}

func taskPctDisplayForTable(task models.TaskItem) string {
	if pct := taskPctDisplay(task); pct != "-" {
		return pct + "%"
	}
	return "-"
}

func taskStatusCode(task models.TaskItem) string {
	if taskHasScore(task) {
		return "graded"
	}
	return "pending"
}

func subjectTypeLabel(subject gpa.Subject) string {
	label := ""
	switch subjectTypeCode(subject) {
	case "weighted_elective":
		label = "Weighted Elective"
	case "weighted":
		label = "Weighted"
	case "elective":
		label = "Elective"
	default:
		label = "Regular"
	}

	if subject.Weight != 1.0 {
		return fmt.Sprintf("%s %.2fx", label, subject.Weight)
	}

	return label
}

func paddedColumns(widths []int, values []string) string {
	if w := terminalWidth(); w > 0 {
		fitWidths(widths, w-2*(len(widths)-1))
	}
	parts := make([]string, 0, len(values))
	for idx, value := range values {
		text := value
		if idx < len(widths) {
			text = ansi.Truncate(text, widths[idx], "")
			text += strings.Repeat(" ", widths[idx]-ansi.StringWidth(text))
		}
		parts = append(parts, text)
	}
	return strings.TrimRight(strings.Join(parts, "  "), " ")
}

func renderWarnings(warnings []string, colorized bool) string {
	if len(warnings) == 0 {
		return ""
	}

	var out strings.Builder
	for _, warning := range warnings {
		prefix := "Warning: "
		if colorized {
			prefix = yellow("Warning: ")
		}
		out.WriteString(prefix)
		out.WriteString(asciiDisplayText(warning))
		out.WriteString("\n")
	}
	return out.String()
}

// renderEstimateNotice summarizes subjects scored through the task-level
// fallback as a single calm info line. A successful estimate is not a warning:
// the subject still participates in GPA calculation, so the notice only
// explains why its category breakdown is a local reconstruction.
func renderEstimateNotice(subjects []string, colorized bool) string {
	if len(subjects) == 0 {
		return ""
	}

	names := make([]string, 0, len(subjects))
	for _, name := range subjects {
		names = append(names, asciiDisplayText(name))
	}

	var text string
	if len(names) == 1 {
		text = fmt.Sprintf("Estimated %s from task-level scores (course score details unavailable)", names[0])
	} else {
		text = fmt.Sprintf("Estimated %d subjects from task-level scores (course score details unavailable): %s",
			len(names), strings.Join(names, ", "))
	}

	if colorized {
		return blue("i") + " " + gray(text)
	}
	return "Note: " + text
}

func renderTaskCacheNotice(stats taskDetailCacheStats, opts gpaCommandOptions, colorized bool) string {
	if !opts.ShowTasks || opts.Clean || stats.FinalSize == 0 {
		return ""
	}

	text := ""
	if stats.Refresh {
		text = "Using rebuilt task cache for speed.\nIf scores look stale, run: myxb -t --refresh-cache"
	} else {
		text = "Using task cache for speed.\nIf scores look stale, run: myxb -t --refresh-cache"
	}

	if colorized {
		return blue("i") + " " + gray(strings.ReplaceAll(text, "\n", "\n  "))
	}
	return text
}

func logProgress(opts gpaCommandOptions, message string) {
	if !opts.suppressProgress() {
		printInfo(message)
	}
}

func nullableJSONFloat(value float64) *float64 {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return nil
	}
	return &value
}

func errorString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
