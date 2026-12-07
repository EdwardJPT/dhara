package handlers

import (
	"bytes"
	"html/template"
	"log"
	"net/http"
	"strconv"

	"tasksmanagement/internal/service"

	"github.com/go-chi/jwtauth/v5"
)

type ProjectsHandler struct {
	projectService *service.ProjectService
	goalService    *service.GoalService
	templates      *template.Template
}

func NewProjectsHandler(projectService *service.ProjectService, goalService *service.GoalService) *ProjectsHandler {
	tmpl := template.New("")
	tmpl = template.Must(tmpl.ParseGlob("web/templates/projects/*.html"))
	tmpl = template.Must(tmpl.ParseGlob("web/templates/components/*.html"))
	return &ProjectsHandler{
		projectService: projectService,
		goalService:    goalService,
		templates:      tmpl,
	}
}

func (h *ProjectsHandler) ProjectsPage(w http.ResponseWriter, r *http.Request) {
	// Get user info from context
	_, claims, _ := jwtauth.FromContext(r.Context())
	userIDStr, ok := claims["user_id"].(string)
	userId, err := strconv.ParseInt(userIDStr, 10, 64)
	if !ok || err != nil || userId <= 0 {
		log.Println("Parse user_id error:", err)
		http.Error(w, "Invalid credentials", http.StatusUnauthorized)
		return
	}

	// Query the projects that owned by the user
	projects, err := h.projectService.GetUserProjects(userId)
	if err != nil {
		log.Println("Query projects error:", err)
		http.Error(w, "Failed to load your projects. Please try again.", http.StatusInternalServerError)
		return
	}

	goals, err := h.goalService.GetUserGoals(userId)
	if err != nil {
		log.Println("Query goals error:", err)
		http.Error(w, "Failed to load your goals. Please try again.", http.StatusInternalServerError)
		return
	}

	// Pass data to template
	data := struct {
		IsDemo       bool
		ProjectsJSON template.JS
		GoalsJSON    template.JS
	}{
		IsDemo:       false,
		ProjectsJSON: template.JS(toJSON(projects)),
		GoalsJSON:    template.JS(toJSON(goals)),
	}

	var body bytes.Buffer
	if err := h.templates.ExecuteTemplate(&body, "projects", data); err != nil {
		log.Println("Template execute error:", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if _, err := body.WriteTo(w); err != nil {
		log.Println("Write page response:", err)
	}
}
