package handlers

import (
	"bytes"
	"database/sql"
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

	"github.com/go-chi/jwtauth/v5"
	"golang.org/x/crypto/bcrypt"
)

type UserHandler struct {
	service   *service.UserService
	templates *template.Template
}

func NewUserHandler(service *service.UserService) *UserHandler {
	tmpl := template.New("")
	tmpl = template.Must(tmpl.ParseGlob("web/templates/index.html"))
	tmpl = template.Must(tmpl.ParseGlob("web/templates/signup.html"))
	tmpl = template.Must(tmpl.ParseGlob("web/templates/account/*.html"))
	tmpl = template.Must(tmpl.ParseGlob("web/templates/components/*.html"))
	return &UserHandler{
		service:   service,
		templates: tmpl,
	}
}

const (
	index  = "index"
	signup = "signup"
)

type authResponse struct {
	Message string
}

func (h *UserHandler) render(w http.ResponseWriter, name string, data any, httpCode int) {
	var body bytes.Buffer
	if err := h.templates.ExecuteTemplate(&body, name, data); err != nil {
		log.Println("Template execute error:", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(httpCode)
	if _, err := body.WriteTo(w); err != nil {
		log.Println("Write page response:", err)
	}
}

func (h *UserHandler) SignInPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, index, authResponse{Message: ""}, http.StatusOK)
}

func (h *UserHandler) SignUpPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, signup, authResponse{Message: ""}, http.StatusOK)
}

func (h *UserHandler) SignIn(w http.ResponseWriter, r *http.Request) {
	// Parse form data
	if err := r.ParseForm(); err != nil {
		h.render(w, index, authResponse{Message: "Invalid request"}, http.StatusBadRequest)
		return
	}

	formData := models.SignInRequest{
		Username: utils.NormalizeIdentifier(r.FormValue("username")),
		Password: r.FormValue("password"),
		Remember: r.FormValue("remember") == "on",
	}
	if formData.Username == "" || formData.Password == "" {
		h.render(w, index, authResponse{Message: "Please enter your username and password"}, http.StatusBadRequest)
		return
	}

	token, err := h.service.SignIn(formData)
	if err != nil {
		log.Printf("SignIn failed: %v", err)
		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			h.render(w, index, authResponse{Message: "Invalid credentials"}, http.StatusUnauthorized)
			return
		}
		h.render(w, index, authResponse{Message: "Failed to sign in. Please try again."}, http.StatusInternalServerError)
		return
	}

	// Set the cookie and redirect
	utils.SetTokenCookie(w, token, formData.Remember)
	http.Redirect(w, r, "/home", http.StatusSeeOther)
}

func (h *UserHandler) SignUp(w http.ResponseWriter, r *http.Request) {
	// Parse form data
	if err := r.ParseForm(); err != nil {
		h.render(w, signup, authResponse{Message: "Invalid request"}, http.StatusBadRequest)
		return
	}

	formData := models.SignUpRequest{
		Username:        utils.NormalizeIdentifier(r.FormValue("username")),
		Email:           utils.NormalizeIdentifier(r.FormValue("email")),
		Password:        r.FormValue("password"),
		ConfirmPassword: r.FormValue("confirm_password"),
	}
	if strings.TrimSpace(formData.Username) == "" {
		h.render(w, signup, authResponse{Message: "Username is required"}, http.StatusBadRequest)
		return
	}

	err := h.service.SignUp(formData)
	if err != nil {
		log.Printf("SignUp failed: %v", err)
		if errors.Is(err, errs.ErrInvalidEmailFormat) || errors.Is(err, errs.ErrPasswordTooShort) ||
			errors.Is(err, errs.ErrPasswordsMismatch) || errors.Is(err, errs.ErrUsernameOrEmailTaken) ||
			errors.Is(err, bcrypt.ErrPasswordTooLong) {
			message := err.Error()
			if errors.Is(err, bcrypt.ErrPasswordTooLong) {
				message = "Password is too long. Please use a shorter password."
			}
			h.render(w, signup, authResponse{Message: message}, http.StatusBadRequest)
			return
		}
		h.render(w, signup, authResponse{Message: "Failed to create your account. Please try again."}, http.StatusInternalServerError)
		return
	}

	h.render(w, signup, authResponse{Message: "Success creating your account"}, http.StatusOK)
}

func (h *UserHandler) SignOut(w http.ResponseWriter, r *http.Request) {
	utils.ClearTokenCookie(w)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (h *UserHandler) AccountPage(w http.ResponseWriter, r *http.Request) {
	// Get user info from context
	_, claims, _ := jwtauth.FromContext(r.Context())
	userIDStr, ok := claims["user_id"].(string)
	userId, err := strconv.ParseInt(userIDStr, 10, 64)
	if !ok || err != nil || userId <= 0 {
		log.Println("Parse user_id error:", err)
		http.Error(w, "Invalid credentials", http.StatusUnauthorized)
		return
	}

	user, err := h.service.GetAccount(userId)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			renderNotFound(w, "We couldn’t find your account. Please sign in again.")
			return
		}
		log.Println("Query account error:", err)
		http.Error(w, "Failed to load your account. Please try again.", http.StatusInternalServerError)
		return
	}

	// Pass data to template
	data := struct {
		IsDemo   bool
		UserJSON template.JS
	}{
		IsDemo:   false,
		UserJSON: template.JS(toJSON(user)),
	}

	h.render(w, "account", data, http.StatusOK)
}

type editAccountResponse struct {
	Message string
}

func (h *UserHandler) EditAccountForm(w http.ResponseWriter, r *http.Request) {
	h.render(w, "edit_account_form", editAccountResponse{Message: "You're allowed to only change 1 field"}, http.StatusOK)
}

func (h *UserHandler) EditAccount(w http.ResponseWriter, r *http.Request) {
	// Get user info from context
	_, claims, _ := jwtauth.FromContext(r.Context())
	userIDStr, ok := claims["user_id"].(string)
	userId, err := strconv.ParseInt(userIDStr, 10, 64)
	if !ok || err != nil || userId <= 0 {
		log.Println("Parse user_id error:", err)
		http.Error(w, "Invalid credentials", http.StatusUnauthorized)
		return
	}

	// Parse form data
	if err := r.ParseForm(); err != nil {
		// if we return http.StatusBadRequest, the htmx won't swap the html we sent
		h.render(w, "edit_account_form", editAccountResponse{Message: "Invalid request"}, http.StatusOK)
		return
	}

	formData := models.UpdateAccountRequest{
		Username:        utils.NormalizeIdentifier(r.FormValue("username")),
		Email:           utils.NormalizeIdentifier(r.FormValue("email")),
		Password:        r.FormValue("password"),
		ConfirmPassword: r.FormValue("confirm-password"),
	}

	err = h.service.UpdateAccount(userId, formData)
	if err != nil {
		log.Printf("Error updating profile: %v", err)
		if errors.Is(err, sql.ErrNoRows) {
			h.render(w, "edit_account_form", editAccountResponse{Message: "Your account is no longer available. Please sign in again."}, http.StatusNotFound)
			return
		}

		// Catch all our specific validation errors
		if errors.Is(err, errs.ErrNoFieldsToUpdate) ||
			errors.Is(err, errs.ErrUsernameTaken) ||
			errors.Is(err, errs.ErrInvalidEmailFormat) ||
			errors.Is(err, errs.ErrEmailTaken) ||
			errors.Is(err, errs.ErrPasswordsMismatch) {

			// if we return http.StatusBadRequest, the htmx won't swap the html we sent
			h.render(w, "edit_account_form", editAccountResponse{Message: err.Error()}, http.StatusOK)
			return
		}

		http.Error(w, "Failed to update profile", http.StatusInternalServerError)
		return
	}

	w.Header().Set("HX-Redirect", "/account")
	w.WriteHeader(http.StatusOK)
}
