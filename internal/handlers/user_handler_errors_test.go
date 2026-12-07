package handlers

import (
	"net/http/httptest"
	"strings"
	"testing"

	"tasksmanagement/internal/repository"
	"tasksmanagement/internal/service"

	"github.com/go-chi/jwtauth/v5"
	"golang.org/x/crypto/bcrypt"
)

func TestUserActionErrors(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("correct-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, action, body, userID, setupSQL string
		status                               int
		closedDB                             bool
	}{
		{name: "sign in missing fields", action: "signin", body: "username=first", status: 400},
		{name: "sign in unknown user", action: "signin", body: "username=missing&password=correct-password", status: 401},
		{name: "sign in wrong password", action: "signin", body: "username=first&password=wrong", status: 401},
		{name: "sign in database failure", action: "signin", body: "username=first&password=correct-password", closedDB: true, status: 500},
		{name: "sign in success", action: "signin", body: "username=first&password=correct-password", status: 303},
		{name: "last login update remains optional", action: "signin", body: "username=first&password=correct-password", setupSQL: `CREATE TRIGGER fail_login_update BEFORE UPDATE ON users BEGIN SELECT RAISE(ABORT, 'login update failed'); END`, status: 303},
		{name: "sign up validation", action: "signup", body: "username=new&email=invalid&password=correct-password&confirm_password=correct-password", status: 400},
		{name: "sign up duplicate", action: "signup", body: "username=first&email=first@example.com&password=correct-password&confirm_password=correct-password", status: 400},
		{name: "sign up database failure", action: "signup", body: "username=new&email=new@example.com&password=correct-password&confirm_password=correct-password", closedDB: true, status: 500},
		{name: "sign up success", action: "signup", body: "username=new&email=new@example.com&password=correct-password&confirm_password=correct-password", status: 200},
		{name: "edit account validation remains HTML", action: "edit", body: "email=invalid", userID: "1", status: 200},
		{name: "edit malformed form remains HTML", action: "edit", body: "email=%invalid", userID: "1", status: 200},
		{name: "edit missing account", action: "edit", body: "username=new", userID: "999", status: 404},
		{name: "edit database failure", action: "edit", body: "username=new", userID: "1", closedDB: true, status: 500},
		{name: "edit success", action: "edit", body: "username=new", userID: "1", status: 200},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := goalCreationTestDB(t)
			if _, err := db.Exec(`UPDATE users SET password=? WHERE user_id=1`, string(hash)); err != nil {
				t.Fatal(err)
			}
			if test.setupSQL != "" {
				if _, err := db.Exec(test.setupSQL); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir("../..")
			jwt := jwtauth.New("HS256", []byte("test-secret"), nil)
			handler := NewUserHandler(service.NewUserService(repository.NewUserRepository(db), jwt))
			if test.closedDB {
				db.Close()
			}
			req := httptest.NewRequest("POST", "/", strings.NewReader(test.body))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if test.userID != "" {
				token, _, err := jwt.Encode(map[string]interface{}{"user_id": test.userID})
				if err != nil {
					t.Fatal(err)
				}
				req = req.WithContext(jwtauth.NewContext(req.Context(), token, nil))
			}
			response := httptest.NewRecorder()
			switch test.action {
			case "signin":
				handler.SignIn(response, req)
			case "signup":
				handler.SignUp(response, req)
			case "edit":
				handler.EditAccount(response, req)
			}
			if response.Code != test.status {
				t.Fatalf("status=%d, want %d; body=%s", response.Code, test.status, response.Body.String())
			}
			for _, detail := range []string{"database is closed", "no such table", "constraint failed"} {
				if strings.Contains(response.Body.String(), detail) {
					t.Fatalf("response exposed database error: %s", response.Body.String())
				}
			}
			if test.status == 303 && (response.Header().Get("Location") != "/home" || len(response.Result().Cookies()) == 0) {
				t.Fatal("successful sign in did not set a cookie and redirect")
			}
			if test.name == "edit success" && response.Header().Get("HX-Redirect") != "/account" {
				t.Fatal("successful account edit lost its HTMX redirect")
			}
			if strings.Contains(test.name, "remains HTML") && !strings.Contains(response.Body.String(), "<form") {
				t.Fatal("validation error lost its HTML form")
			}
			if test.status >= 400 && response.Header().Get("HX-Redirect") != "" {
				t.Fatal("failed action sent a success redirect")
			}
		})
	}
}
