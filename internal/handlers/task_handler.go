package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	errs "tasksmanagement/internal/errors"
	"tasksmanagement/internal/models"
	"tasksmanagement/internal/service"
	"tasksmanagement/internal/utils"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/jwtauth/v5"
)

type TaskHandler struct {
	service *service.TaskService
}

func NewTaskHandler(service *service.TaskService) *TaskHandler {
	return &TaskHandler{service: service}
}

// --- Task Handlers ---

func (h *TaskHandler) PatchTaskStatus(w http.ResponseWriter, r *http.Request) {
	taskIDStr := chi.URLParam(r, "id")
	taskId, err := strconv.ParseInt(taskIDStr, 10, 64)
	if err != nil || taskId <= 0 {
		utils.ErrorResponse(w, http.StatusBadRequest, err, "Invalid task ID")
		return
	}

	_, claims, _ := jwtauth.FromContext(r.Context())
	userIDStr, ok := claims["user_id"].(string)
	userId, err := strconv.ParseInt(userIDStr, 10, 64)
	if !ok || err != nil || userId <= 0 {
		utils.ErrorResponse(w, http.StatusUnauthorized, err, "Invalid credentials")
		return
	}

	var req models.UpdateTaskStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.ErrorResponse(w, http.StatusBadRequest, err, "Invalid request body")
		return
	}
	req.TaskId = taskId

	if err := h.service.UpdateTaskStatus(req, userId); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			utils.ErrorResponse(w, http.StatusNotFound, err, "Task is not found")
			return
		}
		utils.ErrorResponse(w, http.StatusInternalServerError, err, "Failed to update task status. Please try again.")
		return
	}

	utils.SuccessResponse(w, http.StatusOK, nil, "completed")
}

func (h *TaskHandler) PatchTaskDueDate(w http.ResponseWriter, r *http.Request) {
	taskIDStr := chi.URLParam(r, "id")
	taskId, err := strconv.ParseInt(taskIDStr, 10, 64)
	if err != nil || taskId <= 0 {
		utils.ErrorResponse(w, http.StatusBadRequest, err, "Invalid task ID")
		return
	}

	_, claims, _ := jwtauth.FromContext(r.Context())
	userIDStr, ok := claims["user_id"].(string)
	userId, err := strconv.ParseInt(userIDStr, 10, 64)
	if !ok || err != nil || userId <= 0 {
		utils.ErrorResponse(w, http.StatusUnauthorized, err, "Invalid credentials")
		return
	}

	var req models.UpdateTaskDueRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.ErrorResponse(w, http.StatusBadRequest, err, "Invalid request body")
		return
	}
	req.TaskId = taskId
	if req.TaskDueDate != "" {
		if _, err := time.Parse("2006-01-02", req.TaskDueDate); err != nil {
			utils.ErrorResponse(w, http.StatusBadRequest, err, "Invalid due date. Use YYYY-MM-DD.")
			return
		}
	}

	if err := h.service.UpdateTaskDueDate(req, userId); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			utils.ErrorResponse(w, http.StatusNotFound, err, "Task is not found")
			return
		}
		utils.ErrorResponse(w, http.StatusInternalServerError, err, "Failed to update the due date. Please try again.")
		return
	}

	utils.SuccessResponse(w, http.StatusOK, nil, "completed")
}

func (h *TaskHandler) EditTask(w http.ResponseWriter, r *http.Request) {
	taskIDStr := chi.URLParam(r, "id")
	taskId, err := strconv.ParseInt(taskIDStr, 10, 64)
	if err != nil || taskId <= 0 {
		utils.ErrorResponse(w, http.StatusBadRequest, err, "Invalid task ID")
		return
	}

	var req models.UpdateTaskRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.ErrorResponse(w, http.StatusBadRequest, err, "Invalid request body")
		return
	}

	_, claims, _ := jwtauth.FromContext(r.Context())
	userIDStr, ok := claims["user_id"].(string)
	userId, err := strconv.ParseInt(userIDStr, 10, 64)
	if !ok || err != nil || userId <= 0 {
		utils.ErrorResponse(w, http.StatusUnauthorized, err, "Invalid credentials")
		return
	}

	if err := h.service.EditTask(userId, taskId, req); err != nil {
		switch {
		case errors.Is(err, sql.ErrNoRows):
			utils.ErrorResponse(w, http.StatusNotFound, err, "Task is not found")
		case errors.Is(err, errs.ErrEmptyTaskTitle), errors.Is(err, errs.ErrInvalidTaskDueDate), errors.Is(err, errs.ErrInvalidTaskDoneDate):
			utils.ErrorResponse(w, http.StatusBadRequest, err, err.Error())
		default:
			utils.ErrorResponse(w, http.StatusInternalServerError, err, "Failed to update the task. Please try again.")
		}
		return
	}

	utils.SuccessResponse(w, http.StatusOK, nil, "completed")
}

func (h *TaskHandler) DeleteTask(w http.ResponseWriter, r *http.Request) {
	taskIDStr := chi.URLParam(r, "id")
	taskId, err := strconv.ParseInt(taskIDStr, 10, 64)
	if err != nil || taskId <= 0 {
		utils.ErrorResponse(w, http.StatusBadRequest, err, "Invalid task ID")
		return
	}

	_, claims, _ := jwtauth.FromContext(r.Context())
	userIDStr, ok := claims["user_id"].(string)
	userId, err := strconv.ParseInt(userIDStr, 10, 64)
	if !ok || err != nil || userId <= 0 {
		utils.ErrorResponse(w, http.StatusUnauthorized, err, "Invalid credentials")
		return
	}

	if err := h.service.DeleteTask(userId, taskId); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			utils.ErrorResponse(w, http.StatusNotFound, err, "Task is not found")
			return
		}
		utils.ErrorResponse(w, http.StatusInternalServerError, err, "Failed to delete the task. Please try again.")
		return
	}

	utils.SuccessResponse(w, http.StatusOK, map[string]int64{"task_id": taskId}, "completed")
}

// --- Unsorted Handlers ---

func (h *TaskHandler) CreateUnsortedTask(w http.ResponseWriter, r *http.Request) {
	_, claims, _ := jwtauth.FromContext(r.Context())
	userIDStr, ok := claims["user_id"].(string)
	userId, err := strconv.ParseInt(userIDStr, 10, 64)
	if !ok || err != nil || userId <= 0 {
		utils.ErrorResponse(w, http.StatusUnauthorized, err, "Invalid credentials")
		return
	}

	var req models.CreateUnsortedTask
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.ErrorResponse(w, http.StatusBadRequest, err, "Invalid request body")
		return
	}

	if strings.TrimSpace(req.UnsortedTitle) == "" {
		utils.ErrorResponse(w, http.StatusBadRequest, nil, "Task title is required")
		return
	}

	unsortedId, err := h.service.AddUnsortedTask(userId, req)
	if err != nil {
		utils.ErrorResponse(w, http.StatusInternalServerError, err, "Failed to create unsorted task")
		return
	}

	utils.SuccessResponse(w, http.StatusOK, map[string]int64{"unsorted_id": unsortedId, "user_id": userId}, "succeed")
}

func (h *TaskHandler) PatchUnsortedTask(w http.ResponseWriter, r *http.Request) {
	unsortedIDStr := chi.URLParam(r, "id")
	unsortedId, err := strconv.ParseInt(unsortedIDStr, 10, 64)
	if err != nil || unsortedId <= 0 {
		utils.ErrorResponse(w, http.StatusBadRequest, err, "Invalid request body")
		return
	}

	_, claims, _ := jwtauth.FromContext(r.Context())
	userIDStr, ok := claims["user_id"].(string)
	userId, err := strconv.ParseInt(userIDStr, 10, 64)
	if !ok || err != nil || userId <= 0 {
		utils.ErrorResponse(w, http.StatusUnauthorized, err, "Invalid credentials")
		return
	}

	var req models.UpdateUnsortedStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.ErrorResponse(w, http.StatusBadRequest, err, "Invalid request body")
		return
	}
	req.UnsortedId = unsortedId

	if err := h.service.UpdateUnsortedStatus(req, userId); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			utils.ErrorResponse(w, http.StatusNotFound, err, "Unsorted task is not found")
			return
		}
		utils.ErrorResponse(w, http.StatusInternalServerError, err, "Failed to update the unsorted task. Please try again.")
		return
	}

	utils.SuccessResponse(w, http.StatusOK, nil, "completed")
}

func (h *TaskHandler) DeleteUnsortedTask(w http.ResponseWriter, r *http.Request) {
	unsortedIDStr := chi.URLParam(r, "id")
	unsortedId, err := strconv.ParseInt(unsortedIDStr, 10, 64)
	if err != nil || unsortedId <= 0 {
		utils.ErrorResponse(w, http.StatusBadRequest, err, "Invalid request body")
		return
	}

	_, claims, _ := jwtauth.FromContext(r.Context())
	userIDStr, ok := claims["user_id"].(string)
	userId, err := strconv.ParseInt(userIDStr, 10, 64)
	if !ok || err != nil || userId <= 0 {
		utils.ErrorResponse(w, http.StatusUnauthorized, err, "Invalid credentials")
		return
	}

	deletedUnsortedId, err := h.service.DeleteUnsortedTask(userId, unsortedId)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			utils.ErrorResponse(w, http.StatusNotFound, err, "Unsorted task is not found")
			return
		}
		utils.ErrorResponse(w, http.StatusInternalServerError, err, "Failed to delete the unsorted task. Please try again.")
		return
	}

	utils.SuccessResponse(w, http.StatusOK, map[string]int64{"unsorted_id": deletedUnsortedId}, "succeed")
}

func (h *TaskHandler) AssignUnsortedTask(w http.ResponseWriter, r *http.Request) {
	unsortedIDStr := chi.URLParam(r, "id")
	unsortedId, err := strconv.ParseInt(unsortedIDStr, 10, 64)
	if err != nil || unsortedId <= 0 {
		utils.ErrorResponse(w, http.StatusBadRequest, err, "Invalid unsorted ID")
		return
	}

	_, claims, _ := jwtauth.FromContext(r.Context())
	userIDStr, ok := claims["user_id"].(string)
	userId, err := strconv.ParseInt(userIDStr, 10, 64)
	if !ok || err != nil || userId <= 0 {
		utils.ErrorResponse(w, http.StatusUnauthorized, err, "Invalid credentials")
		return
	}

	var req models.AssignUnsortedTask
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.ErrorResponse(w, http.StatusBadRequest, err, "Invalid request body")
		return
	}
	projectId, err := strconv.ParseInt(req.ProjectId, 10, 64)
	if err != nil || projectId <= 0 {
		utils.ErrorResponse(w, http.StatusBadRequest, err, "Invalid project ID")
		return
	}

	task, err := h.service.AssignUnsortedTask(userId, projectId, unsortedId)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			utils.ErrorResponse(w, http.StatusNotFound, err, "Unsorted task or project is not found")
			return
		}
		utils.ErrorResponse(w, http.StatusInternalServerError, err, "Failed to assign the unsorted task. Please try again.")
		return
	}

	utils.SuccessResponse(w, http.StatusOK, map[string]models.Task{"task": task}, "succeed")
}
