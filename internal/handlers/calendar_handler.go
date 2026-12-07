package handlers

import (
	"bytes"
	"database/sql"
	"html/template"
	"log"
	"net/http"
	"strconv"

	"tasksmanagement/internal/repository"

	"github.com/go-chi/jwtauth/v5"
)

type CalendarHandler struct {
	repoTask     *repository.TaskRepository
	repoUnsorted *repository.UnsortedRepository
	repoHabit    *repository.HabitRepository
	templates    *template.Template
}

func NewCalendarHandler(db *sql.DB) *CalendarHandler {
	tmpl := template.New("")
	tmpl = template.Must(tmpl.ParseGlob("web/templates/calendar/*.html"))
	tmpl = template.Must(tmpl.ParseGlob("web/templates/components/*.html"))
	return &CalendarHandler{
		repoTask:     repository.NewTaskRepository(db),
		repoUnsorted: repository.NewUnsortedRepository(db),
		repoHabit:    repository.NewHabitRepository(db),
		templates:    tmpl,
	}
}

func (h *CalendarHandler) CalendarPage(w http.ResponseWriter, r *http.Request) {
	// Get user info from context
	_, claims, _ := jwtauth.FromContext(r.Context())
	userIDStr, ok := claims["user_id"].(string)
	userId, err := strconv.ParseInt(userIDStr, 10, 64)
	if !ok || err != nil || userId <= 0 {
		log.Println("Parse user_id error:", err)
		http.Error(w, "Invalid credentials", http.StatusUnauthorized)
		return
	}

	// Query the tasks that owned by the user
	tasksGroupByDueDate, err := h.repoTask.GetUserTasksWithDueDates(userId)
	if err != nil {
		log.Println("Query tasks error:", err)
		http.Error(w, "Failed to load your calendar tasks. Please try again.", http.StatusInternalServerError)
		return
	}
	// Query the unsorted tasks that owned by the user
	unsortedsGroupByDueDate, err := h.repoUnsorted.GetUserUnsortedsWithDueDates(userId)
	if err != nil {
		log.Println("Query unsorteds error:", err)
		http.Error(w, "Failed to load your calendar's unsorted tasks. Please try again.", http.StatusInternalServerError)
		return
	}
	// Query the habits that owned by the user
	habitsGroupByDueDate, err := h.repoHabit.GetUserHabitsByDoneDate(userId)
	if err != nil {
		log.Println("Query habits error:", err)
		http.Error(w, "Failed to load your calendar habits. Please try again.", http.StatusInternalServerError)
		return
	}

	// Pass data to template
	data := struct {
		IsDemo               bool
		DueDateTasksJSON     template.JS
		DueDateUnsortedsJSON template.JS
		DueDateHabitsJSON    template.JS
	}{
		IsDemo:               false,
		DueDateTasksJSON:     template.JS(toJSON(tasksGroupByDueDate)),
		DueDateUnsortedsJSON: template.JS(toJSON(unsortedsGroupByDueDate)),
		DueDateHabitsJSON:    template.JS(toJSON(habitsGroupByDueDate)),
	}

	var body bytes.Buffer
	err = h.templates.ExecuteTemplate(&body, "calendar", data)
	if err != nil {
		log.Println("Template error:", err)
		http.Error(w, "There's a problem in the server.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if _, err := body.WriteTo(w); err != nil {
		log.Println("Write calendar response:", err)
	}
}
