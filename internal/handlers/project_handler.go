package handlers

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"html/template"
	"log"
	"net/http"
	"strconv"

	"tasksmanagement/internal/models"
	"tasksmanagement/internal/service"
	"tasksmanagement/internal/utils"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/jwtauth/v5"
)

type ProjectHandler struct {
	projectService *service.ProjectService
	taskService    *service.TaskService
	templates      *template.Template
}

func NewProjectHandler(projectService *service.ProjectService, taskService *service.TaskService) *ProjectHandler {
	tmpl := template.New("")
	tmpl = template.Must(tmpl.ParseGlob("web/templates/project/*.html"))
	tmpl = template.Must(tmpl.ParseGlob("web/templates/components/*.html"))
	return &ProjectHandler{
		projectService: projectService,
		taskService:    taskService,
		templates:      tmpl,
	}
}

func (h *ProjectHandler) render(w http.ResponseWriter, name string, data any) {
	var body bytes.Buffer
	if err := h.templates.ExecuteTemplate(&body, name, data); err != nil {
		log.Println("Template execute error:", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if _, err := body.WriteTo(w); err != nil {
		log.Println("Write project response:", err)
	}
}

func (h *ProjectHandler) ProjectPage(w http.ResponseWriter, r *http.Request) {
	// Get user info from context
	_, claims, _ := jwtauth.FromContext(r.Context())
	userIDStr, ok := claims["user_id"].(string)
	userId, err := strconv.ParseInt(userIDStr, 10, 64)
	if !ok || err != nil || userId <= 0 {
		log.Println("Parse user_id error:", err)
		http.Error(w, "Invalid credentials", http.StatusUnauthorized)
		return
	}
	// Get project info from url
	projectNanoID := chi.URLParam(r, "projectNanoID")
	// Query the project
	project, err := h.projectService.GetProjectByNanoID(userId, projectNanoID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			renderNotFound(w, "We couldn’t find this project. It may have been deleted, or you may not have access to it.")
			return
		}
		log.Println("Query project error:", err)
		http.Error(w, "There's a problem in the server.", http.StatusInternalServerError)
		return
	}
	// Query the tasks
	tasks, err := h.taskService.GetProjectTasks(userId, project.ID)
	if err != nil {
		log.Println("Query project task error:", err)
		http.Error(w, "Failed to load this project's tasks. Please try again.", http.StatusInternalServerError)
		return
	}

	countPriorityProjects := h.projectService.GetUnfinishedPriorityCount(userId)

	// Pass data to template
	data := struct {
		IsDemo            bool
		ProjectTitle      string
		ProjectJSON       template.JS
		TasksJSON         template.JS
		CountPriorityJSON template.JS
	}{
		IsDemo:            false,
		ProjectTitle:      project.Title,
		ProjectJSON:       template.JS(toJSON(project)),
		TasksJSON:         template.JS(toJSON(tasks)),
		CountPriorityJSON: template.JS(toJSON(countPriorityProjects)),
	}

	h.render(w, "project", data)
}

func (h *ProjectHandler) AddTasks(w http.ResponseWriter, r *http.Request) {
	// Construct the input for database
	_, claims, _ := jwtauth.FromContext(r.Context())
	userIDStr, ok := claims["user_id"].(string)
	userId, err := strconv.ParseInt(userIDStr, 10, 64)
	if !ok || err != nil || userId <= 0 {
		utils.ErrorResponse(w, http.StatusUnauthorized, err, "Unauthorized user")
		return
	}

	req := models.AddTaskRequest{}
	// Decode the JSON request body into the slice
	err = json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		utils.ErrorResponse(w, http.StatusBadRequest, err, "Bad request")
		return
	}

	project, err := h.projectService.GetProjectByNanoID(userId, chi.URLParam(r, "projectNanoID"))
	if err != nil {
		projectActionErrorResponse(w, err, "Failed to load the project. Please try again.")
		return
	}
	if req.ProjectId != 0 && req.ProjectId != project.ID {
		utils.ErrorResponse(w, http.StatusBadRequest, nil, "Project ID does not match the requested project")
		return
	}
	if len(req.TaskData) == 0 {
		utils.ErrorResponse(w, http.StatusBadRequest, nil, "Please add at least one task")
		return
	}

	err = h.taskService.CreateTasks(req.TaskData, project.ID, userId)
	if err != nil {
		projectActionErrorResponse(w, err, "Failed to add tasks. Please try again.")
		return
	}

	utils.SuccessResponse(w, http.StatusOK, nil, "")
}

func (h *ProjectHandler) EditProject(w http.ResponseWriter, r *http.Request) {
	// Get user info from context
	_, claims, _ := jwtauth.FromContext(r.Context())
	userIDStr, ok := claims["user_id"].(string)
	userId, err := strconv.ParseInt(userIDStr, 10, 64)
	if !ok || err != nil || userId <= 0 {
		utils.ErrorResponse(w, http.StatusUnauthorized, err, "Unauthorized user")
		return
	}

	req := models.EditProjectRequest{}
	// Get project info from url
	err = json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		utils.ErrorResponse(w, http.StatusBadRequest, err, "Bad request")
		return
	}

	project, err := h.projectService.GetProjectByNanoID(userId, chi.URLParam(r, "projectNanoID"))
	if err != nil {
		projectActionErrorResponse(w, err, "Failed to load the project. Please try again.")
		return
	}
	if req.ID != 0 && req.ID != project.ID {
		utils.ErrorResponse(w, http.StatusBadRequest, nil, "Project ID does not match the requested project")
		return
	}

	err = h.projectService.UpdateProject(userId, project.ID, req)
	if err != nil {
		projectActionErrorResponse(w, err, "Failed to update the project. Please try again.")
		return
	}

	utils.SuccessResponse(w, http.StatusOK, nil, "")
}

func (h *ProjectHandler) DeleteProject(w http.ResponseWriter, r *http.Request) {
	_, claims, _ := jwtauth.FromContext(r.Context())
	userIDStr, ok := claims["user_id"].(string)
	userId, err := strconv.ParseInt(userIDStr, 10, 64)
	if !ok || err != nil || userId <= 0 {
		utils.ErrorResponse(w, http.StatusUnauthorized, err, "Invalid credentials")
		return
	}

	if err := h.projectService.DeleteProject(userId, chi.URLParam(r, "projectNanoID")); err != nil {
		projectActionErrorResponse(w, err, "Failed to delete the project. Please try again.")
		return
	}

	utils.SuccessResponse(w, http.StatusOK, nil, "")
}

func projectActionErrorResponse(w http.ResponseWriter, err error, message string) {
	if errors.Is(err, sql.ErrNoRows) {
		utils.ErrorResponse(w, http.StatusNotFound, err, "Project is not found")
		return
	}
	utils.ErrorResponse(w, http.StatusInternalServerError, err, message)
}
