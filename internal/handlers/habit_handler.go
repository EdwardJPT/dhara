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
	"strings"

	errs "tasksmanagement/internal/errors"
	"tasksmanagement/internal/models"
	"tasksmanagement/internal/service"
	"tasksmanagement/internal/utils"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/jwtauth/v5"
)

type HabitHandler struct {
	habitService *service.HabitService
	templates    *template.Template
}

func NewHabitHandler(habitService *service.HabitService) *HabitHandler {
	tmpl := template.New("")
	tmpl = template.Must(tmpl.ParseGlob("web/templates/habits/*.html"))
	tmpl = template.Must(tmpl.ParseGlob("web/templates/components/*.html"))
	return &HabitHandler{
		habitService: habitService,
		templates:    tmpl,
	}
}

func (h *HabitHandler) HabitPage(w http.ResponseWriter, r *http.Request) {
	// Get user info from context
	_, claims, _ := jwtauth.FromContext(r.Context())
	userIDStr, ok := claims["user_id"].(string)
	userId, err := strconv.ParseInt(userIDStr, 10, 64)
	if !ok || err != nil || userId <= 0 {
		log.Println("Invalid credentials", err)
		http.Error(w, "Invalid credentials", http.StatusUnauthorized)
		return
	}

	habitsGroups, err := h.habitService.GetUserHabitsGroups(userId)
	if err != nil {
		log.Println("Query habits group with habits error:", err)
		http.Error(w, "Failed to load your habit groups. Please try again.", http.StatusInternalServerError)
		return
	}
	habitsDate, err := h.habitService.GetUserHabitsDoneDate(userId)
	if err != nil {
		log.Println("Query habits date error:", err)
		http.Error(w, "Failed to load your habit history. Please try again.", http.StatusInternalServerError)
		return
	}

	data := struct {
		IsDemo         bool
		HabitsJSON     template.JS
		HabitsDateJSON template.JS
	}{
		IsDemo:         false,
		HabitsJSON:     template.JS(toJSON(habitsGroups)),
		HabitsDateJSON: template.JS(toJSON(habitsDate)),
	}

	var body bytes.Buffer
	if err := h.templates.ExecuteTemplate(&body, "habits", data); err != nil {
		log.Println("Template error:", err)
		http.Error(w, "There's a problem in the server.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if _, err := body.WriteTo(w); err != nil {
		log.Println("Write page response:", err)
	}
}

func (h *HabitHandler) AddHabit(w http.ResponseWriter, r *http.Request) {
	_, claims, _ := jwtauth.FromContext(r.Context())
	userIDStr, ok := claims["user_id"].(string)
	userId, err := strconv.ParseInt(userIDStr, 10, 64)
	if !ok || err != nil || userId <= 0 {
		utils.ErrorResponse(w, http.StatusUnauthorized, err, "Invalid credentials")
		return
	}

	// Parse the post body
	var req models.CreateNewHabitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.ErrorResponse(w, http.StatusBadRequest, err, "Invalid request body")
		return
	}

	if strings.TrimSpace(req.HabitTitle) == "" ||
		req.Frequency <= 0 ||
		(strings.TrimSpace(req.HabitsGroupTitle) == "" && req.HabitsGroupID <= 0) {
		utils.ErrorResponse(
			w,
			http.StatusBadRequest,
			nil,
			"Please provide a habit title, a positive frequency, and a habit group",
		)
		return
	}

	err = h.habitService.CreateHabit(userId, req)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			utils.ErrorResponse(w, http.StatusNotFound, err, "Habits group is not found")
			return
		}
		utils.ErrorResponse(w, http.StatusInternalServerError, err, "Failed to create the habit. Please try again.")
		return
	}

	utils.SuccessResponse(w, http.StatusCreated, nil, "")
}

func (h *HabitHandler) PatchHabitsGroupTitle(w http.ResponseWriter, r *http.Request) {
	groupIDStr := chi.URLParam(r, "group_id")
	groupId, err := strconv.ParseInt(groupIDStr, 10, 64)
	if err != nil || groupId <= 0 {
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

	// Parse the post body
	var req models.UpdateHabitsGroupTitleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.ErrorResponse(w, http.StatusBadRequest, err, "Invalid request body")
		return
	}

	// Check if the title is empty
	if strings.TrimSpace(req.HabitsGroupTitle) == "" {
		utils.ErrorResponse(w, http.StatusBadRequest, nil, "Habits group title cannot be empty")
		return
	}

	// Update the title of the group habit
	habitsGroupAffected, err := h.habitService.UpdateHabitsGroupTitle(groupId, req.HabitsGroupTitle, userId)
	if err != nil {
		utils.ErrorResponse(w, http.StatusInternalServerError, err, "Failed to update the group title. Please try again.")
		return
	}
	if habitsGroupAffected == 0 {
		utils.ErrorResponse(w, http.StatusNotFound, sql.ErrNoRows, "Habits group is not found")
		return
	}

	utils.SuccessResponse(w, http.StatusOK, nil, "")
}

func (h *HabitHandler) PatchHabitsGroupIsShow(w http.ResponseWriter, r *http.Request) {
	groupIDStr := chi.URLParam(r, "group_id")
	groupId, err := strconv.ParseInt(groupIDStr, 10, 64)
	if err != nil || groupId <= 0 {
		h.failHabitCheckIn(w, err, "Invalid request", http.StatusBadRequest)
		return
	}

	_, claims, _ := jwtauth.FromContext(r.Context())
	userIDStr, ok := claims["user_id"].(string)
	userId, err := strconv.ParseInt(userIDStr, 10, 64)
	if !ok || err != nil || userId <= 0 {
		h.failHabitCheckIn(w, err, "Invalid credentials", http.StatusUnauthorized)
		return
	}

	// Parse the post body
	var req models.UpdateHabitsGroupIsShowRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.ErrorResponse(w, http.StatusBadRequest, err, "Invalid request body")
		return
	}
	if req.HabitsGroupID != groupId {
		utils.ErrorResponse(w, http.StatusBadRequest, err, "Invalid request body")
		return
	}

	// Update the status or is_show of the group habit
	habitsGroupAffected, err := h.habitService.UpdateHabitsGroupIsShow(req, userId)
	if err != nil {
		utils.ErrorResponse(w, http.StatusInternalServerError, err, "Failed to update group visibility. Please try again.")
		return
	}
	if habitsGroupAffected == 0 {
		utils.ErrorResponse(w, http.StatusNotFound, sql.ErrNoRows, "Habits group is not found")
		return
	}

	utils.SuccessResponse(w, http.StatusOK, nil, "")
}

func (h *HabitHandler) DeleteHabitsGroup(w http.ResponseWriter, r *http.Request) {
	groupIDStr := chi.URLParam(r, "group_id")
	groupId, err := strconv.ParseInt(groupIDStr, 10, 64)
	if err != nil || groupId <= 0 {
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

	// Delete the group habit
	err = h.habitService.DeleteHabitsGroup(groupId, userId)
	if err != nil {
		// Catch our custom "has children" error from the service
		if errors.Is(err, errs.ErrHabitGroupNotEmpty) {
			utils.ErrorResponse(w, http.StatusBadRequest, err, "Cannot delete this group because it still contains habits. Please delete them first.")
			return
		}

		if errors.Is(err, sql.ErrNoRows) {
			utils.ErrorResponse(w, http.StatusNotFound, err, "Habits group is not found")
			return
		}
		utils.ErrorResponse(w, http.StatusInternalServerError, err, "Failed to delete the habits group. Please try again.")
		return
	}

	utils.SuccessResponse(w, http.StatusOK, nil, "")
}

type HabitCheckInResponse struct {
	Success   bool             `json:"success"`
	Status    string           `json:"status"`
	DoneDates map[string]int64 `json:"done_dates"`
}

func (h *HabitHandler) failHabitCheckIn(w http.ResponseWriter, err error, message string, statusError int) {
	log.Println(message, err)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusError)
	json.NewEncoder(w).Encode(HabitCheckInResponse{
		Success:   false,
		Status:    "failed",
		DoneDates: map[string]int64{},
	})
}

func (h *HabitHandler) HabitCheckIn(w http.ResponseWriter, r *http.Request) {
	groupIDStr := chi.URLParam(r, "group_id")
	groupId, err := strconv.ParseInt(groupIDStr, 10, 64)
	if err != nil || groupId <= 0 {
		h.failHabitCheckIn(w, err, "Invalid request", http.StatusBadRequest)
		return
	}

	habitIDStr := chi.URLParam(r, "habit_id")
	habitId, err := strconv.ParseInt(habitIDStr, 10, 64)
	if err != nil || habitId <= 0 {
		h.failHabitCheckIn(w, err, "Invalid request", http.StatusBadRequest)
		return
	}

	_, claims, _ := jwtauth.FromContext(r.Context())
	userIDStr, ok := claims["user_id"].(string)
	userId, err := strconv.ParseInt(userIDStr, 10, 64)
	if !ok || err != nil || userId <= 0 {
		h.failHabitCheckIn(w, err, "Invalid credentials", http.StatusUnauthorized)
		return
	}

	// Parse the post body
	var req models.HabitCheckInRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.failHabitCheckIn(w, err, "Invalid request body", http.StatusBadRequest)
		return
	}
	if req.HabitsGroupID != groupId || req.HabitID != habitId {
		h.failHabitCheckIn(w, err, "Invalid request body", http.StatusBadRequest)
		return
	}

	ids, doneDates, err := h.habitService.CheckIn(userId, req)
	if err != nil {
		if errors.Is(err, errs.ErrInvalidHabitOffset) {
			h.failHabitCheckIn(w, err, "Invalid timezone offset. Please reload and try again.", http.StatusBadRequest)
			return
		}
		if errors.Is(err, errs.ErrHabitAlreadyCheckedIn) {
			h.failHabitCheckIn(w, err, "You already checked in today!", http.StatusConflict)
			return
		}
		if errors.Is(err, sql.ErrNoRows) {
			h.failHabitCheckIn(w, err, "Habit is not found", http.StatusNotFound)
			return
		}
		h.failHabitCheckIn(w, err, "Failed to check in the habit. Please try again.", http.StatusInternalServerError)
		return
	}

	newDoneDates := make(map[string]int64)
	for i, d := range doneDates {
		newDoneDates[d] = ids[i]
	}

	// Succeed create the habit
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(HabitCheckInResponse{
		Success:   true,
		Status:    "completed",
		DoneDates: newDoneDates,
		// IDs?
	})
}
func (h *HabitHandler) EditHabit(w http.ResponseWriter, r *http.Request) {
	// Get user info from context
	_, claims, _ := jwtauth.FromContext(r.Context())
	userIDStr, ok := claims["user_id"].(string)
	userId, err := strconv.ParseInt(userIDStr, 10, 64)
	if !ok || err != nil || userId <= 0 {
		utils.ErrorResponse(w, http.StatusUnauthorized, err, "Invalid credentials")
		return
	}

	// Get habit_id from chi URL params
	habitIdParam := chi.URLParam(r, "habit_id")
	habitId, err := strconv.ParseInt(habitIdParam, 10, 64)
	if err != nil || habitId <= 0 {
		utils.ErrorResponse(w, http.StatusBadRequest, err, "Invalid habit ID")
		return
	}

	// Parse JSON body
	var reqBody models.EditHabitRequest
	if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
		utils.ErrorResponse(w, http.StatusBadRequest, err, "Invalid request format")
		return
	}

	if strings.TrimSpace(reqBody.HabitTitle) == "" || reqBody.HabitFrequency <= 0 {
		utils.ErrorResponse(w, http.StatusBadRequest, nil, "Please provide a habit title and a positive frequency")
		return
	}

	// Execute update
	err = h.habitService.EditHabit(userId, habitId, reqBody)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			utils.ErrorResponse(w, http.StatusNotFound, err, "Habit is not found")
			return
		}
		utils.ErrorResponse(w, http.StatusInternalServerError, err, "Failed to update the habit. Please try again.")
		return
	}

	utils.SuccessResponse(w, http.StatusOK, nil, "Habit updated successfully")
}

func (h *HabitHandler) DeleteHabit(w http.ResponseWriter, r *http.Request) {
	// Get user info from context
	_, claims, _ := jwtauth.FromContext(r.Context())
	userIDStr, ok := claims["user_id"].(string)
	userId, err := strconv.ParseInt(userIDStr, 10, 64)
	if !ok || err != nil || userId <= 0 {
		utils.ErrorResponse(w, http.StatusUnauthorized, err, "Invalid credentials")
		return
	}

	// Get habit_id from chi URL params
	habitIdParam := chi.URLParam(r, "habit_id")
	habitId, err := strconv.ParseInt(habitIdParam, 10, 64)
	if err != nil || habitId <= 0 {
		utils.ErrorResponse(w, http.StatusBadRequest, err, "Invalid habit ID")
		return
	}

	// Execute deletion
	err = h.habitService.DeleteHabit(userId, habitId)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			utils.ErrorResponse(w, http.StatusNotFound, err, "Habit is not found")
			return
		}
		utils.ErrorResponse(w, http.StatusInternalServerError, err, "Failed to delete the habit. Please try again.")
		return
	}

	utils.SuccessResponse(w, http.StatusOK, nil, "Habit deleted successfully")
}
