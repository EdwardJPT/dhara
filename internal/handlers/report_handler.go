package handlers

import (
	"bytes"
	"html/template"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"tasksmanagement/internal/service"

	"github.com/go-chi/jwtauth/v5"
)

type ReportHandler struct {
	projectService *service.ProjectService
	taskService    *service.TaskService
	habitService   *service.HabitService
	templates      *template.Template
}

func NewReportHandler(
	projectService *service.ProjectService,
	taskService *service.TaskService,
	habitService *service.HabitService,
) *ReportHandler {
	tmpl := template.New("")
	tmpl = template.Must(tmpl.ParseGlob("web/templates/reports/*.html"))
	tmpl = template.Must(tmpl.ParseGlob("web/templates/components/*.html"))
	return &ReportHandler{
		projectService: projectService,
		taskService:    taskService,
		habitService:   habitService,
		templates:      tmpl,
	}
}

var tzRegex = regexp.MustCompile(`^[+-]\d{2}:\d{2}$`)

func (h *ReportHandler) ReportPage(w http.ResponseWriter, r *http.Request) {
	// Get user info from context
	_, claims, _ := jwtauth.FromContext(r.Context())
	userIDStr, ok := claims["user_id"].(string)
	userId, err := strconv.ParseInt(userIDStr, 10, 64)
	if !ok || err != nil || userId <= 0 {
		log.Println("Parse user_id error:", err)
		http.Error(w, "Invalid credentials", http.StatusUnauthorized)
		return
	}
	username, _ := claims["username"].(string)

	// Read the cookie to get user's timezone
	userOffset := "+00:00" // Default to UTC
	cookie, err := r.Cookie("tz_offset")
	// Validate the cookie
	if err == nil && tzRegex.MatchString(cookie.Value) {
		userOffset = cookie.Value
	}
	// Calculate the inverse offset (Flip '+' to '-', and '-' to '+')
	var inverseOffset string
	if strings.HasPrefix(userOffset, "+") {
		inverseOffset = "-" + strings.TrimPrefix(userOffset, "+")
	} else {
		inverseOffset = "+" + strings.TrimPrefix(userOffset, "-")
	}

	// Projects & Tasks Report

	// Query the projects that owned by the user
	projects, err := h.projectService.GetUserProjects(userId)
	if err != nil {
		log.Println("Query projects error:", err)
		http.Error(w, "Failed to load projects for your report. Please try again.", http.StatusInternalServerError)
		return
	}
	visibleProjects := projects[:0]
	for _, project := range projects {
		if !project.Hide {
			visibleProjects = append(visibleProjects, project)
		}
	}
	projects = visibleProjects

	// Query the tasks that owned by the user
	tasks, err := h.taskService.GetUserTasks(userId)
	if err != nil {
		log.Println("Query tasks error:", err)
		http.Error(w, "Failed to load tasks for your report. Please try again.", http.StatusInternalServerError)
		return
	}

	// Query the the stats of task completion
	taskStats, err := h.taskService.GetUserTaskStats(userId, userOffset, inverseOffset)
	if err != nil {
		log.Println("Query task stats error:", err)
		http.Error(w, "Failed to load task statistics. Please try again.", http.StatusInternalServerError)
		return
	}

	// Habits Report

	// Query habits credited today, including each habit's historical best streak in days.
	habitsDoneToday, err := h.habitService.GetHabitsDoneToday(userId, userOffset)
	if err != nil {
		log.Println("Query habits done today error:", err)
		http.Error(w, "Failed to load today’s habits. Please try again.", http.StatusInternalServerError)
		return
	}

	// Rank best and worst by eligible-day percentage; All ranks raw credit totals.
	habitsBestWorstStats, err := h.habitService.GetBestAndWorstHabitsByPeriod(userId, userOffset)
	if err != nil {
		log.Println("Query best and worst habits error:", err)
		http.Error(w, "Failed to load habit rankings. Please try again.", http.StatusInternalServerError)
		return
	}

	// Query each group's unique eligible credited days by habit; All keeps raw totals.
	habitsGroupStats, err := h.habitService.GetGroupStatsWithHabitsByUserID(userId, userOffset)
	if err != nil {
		log.Println("Query habits group stats error:", err)
		http.Error(w, "Failed to load habit group statistics. Please try again.", http.StatusInternalServerError)
		return
	}

	// Calculate peak logging hours and weekdays, weighted by credited rows.
	habitsProductivityPeaks, err := h.habitService.CalculateAllProductivityPeaks(userId, userOffset, inverseOffset)
	if err != nil {
		log.Println("Query habits productivity peaks error:", err)
		http.Error(w, "Failed to load productivity statistics. Please try again.", http.StatusInternalServerError)
		return
	}

	// Query monthly habit consistency for the current month and previous five months.
	habitsMonthlyConsistency, err := h.habitService.GetMonthlyConsistency(userId, userOffset)
	if err != nil {
		log.Println("Query habits monthly consistency error:", err)
		http.Error(w, "Failed to load monthly consistency. Please try again.", http.StatusInternalServerError)
		return
	}

	// Calculate completion percentages for each weekday within every report period.
	habitsWeekdayConsistency, err := h.habitService.CalculateWeekdayConsistencyByPeriod(userId, userOffset)
	if err != nil {
		log.Println("Query habits weekly consistency error:", err)
		http.Error(w, "Failed to load weekly consistency. Please try again.", http.StatusInternalServerError)
		return
	}

	// Pass data to template
	data := struct {
		IsDemo                       bool
		Username                     string
		ProjectsJSON                 template.JS
		TasksJSON                    template.JS
		TaskStatsJSON                template.JS
		HabitsDoneTodayJSON          template.JS
		HabitsBestWorstStatsJSON     template.JS
		HabitsGroupStatsJSON         template.JS
		HabitsProductivityPeaksJSON  template.JS
		HabitsMonthlyConsistencyJSON template.JS
		HabitsWeeklyConsistencyJSON  template.JS
	}{
		IsDemo:                       false,
		Username:                     username,
		ProjectsJSON:                 template.JS(toJSON(projects)),
		TasksJSON:                    template.JS(toJSON(tasks)),
		TaskStatsJSON:                template.JS(toJSON(taskStats)),
		HabitsDoneTodayJSON:          template.JS(toJSON(habitsDoneToday)),
		HabitsBestWorstStatsJSON:     template.JS(toJSON(habitsBestWorstStats)),
		HabitsGroupStatsJSON:         template.JS(toJSON(habitsGroupStats)),
		HabitsProductivityPeaksJSON:  template.JS(toJSON(habitsProductivityPeaks)),
		HabitsMonthlyConsistencyJSON: template.JS(toJSON(habitsMonthlyConsistency)),
		HabitsWeeklyConsistencyJSON:  template.JS(toJSON(habitsWeekdayConsistency)),
	}

	var body bytes.Buffer
	if err := h.templates.ExecuteTemplate(&body, "reports", data); err != nil {
		log.Println("Template error:", err)
		http.Error(w, "There's a problem in the server.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if _, err := body.WriteTo(w); err != nil {
		log.Println("Write page response:", err)
	}
}
