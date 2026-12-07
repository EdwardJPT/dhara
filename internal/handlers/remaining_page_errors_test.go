package handlers

import (
	"context"
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tasksmanagement/internal/repository"
	"tasksmanagement/internal/service"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/jwtauth/v5"
)

func TestRemainingDataPages(t *testing.T) {
	for _, test := range []struct {
		name, page, setupSQL, userID string
		status                       int
	}{
		{"empty projects", "projects", "", "3", 200},
		{"projects query failure", "projects", "DROP TABLE projects", "1", 500},
		{"goals query failure", "projects", "DROP TABLE goals", "1", 500},
		{"empty habits", "habits", "", "3", 200},
		{"habit groups query failure", "habits", "DROP TABLE habits_group", "1", 500},
		{"habit dates query failure", "habits", "DROP TABLE habits_done_date", "1", 500},
		{"empty reports", "reports", "", "3", 200},
		{"report project failure", "reports", "DROP TABLE projects", "1", 500},
		{"report task failure", "reports", "DROP TABLE tasks", "1", 500},
		{"report habits failure", "reports", "DROP TABLE habits_done_date", "1", 500},
		{"missing account", "account", "", "999", 404},
		{"account query failure", "account", "ALTER TABLE users RENAME COLUMN username TO unavailable_username", "1", 500},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := goalCreationTestDB(t)
			if test.setupSQL != "" {
				if _, err := db.Exec(test.setupSQL); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir("../..")
			projectService := service.NewProjectService(db, repository.NewProjectRepository(db), repository.NewTaskRepository(db))
			taskService := service.NewTaskService(db, repository.NewTaskRepository(db), repository.NewUnsortedRepository(db))
			habitService := service.NewHabitService(db, repository.NewHabitRepository(db))
			jwt := jwtauth.New("HS256", []byte("test-secret"), nil)
			var handle http.HandlerFunc
			switch test.page {
			case "projects":
				handle = NewProjectsHandler(projectService, service.NewGoalService(db, repository.NewGoalRepository(db))).ProjectsPage
			case "habits":
				handle = NewHabitHandler(habitService).HabitPage
			case "reports":
				handle = NewReportHandler(projectService, taskService, habitService).ReportPage
			case "account":
				handle = NewUserHandler(service.NewUserService(repository.NewUserRepository(db), jwt)).AccountPage
			}
			token, _, err := jwt.Encode(map[string]interface{}{"user_id": test.userID})
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest("GET", "/"+test.page, nil)
			req = req.WithContext(jwtauth.NewContext(req.Context(), token, nil))
			response := httptest.NewRecorder()
			handle(response, req)
			if response.Code != test.status {
				t.Fatalf("status=%d, want %d; body=%s", response.Code, test.status, response.Body.String())
			}
			if test.status == 404 && !strings.Contains(response.Body.String(), "not-found-message") {
				t.Fatal("missing styled 404")
			}
			for _, detail := range []string{"no such table", "database is closed"} {
				if strings.Contains(response.Body.String(), detail) {
					t.Fatalf("response exposed database error: %s", response.Body.String())
				}
			}
		})
	}
}

func TestRemainingPageTemplatesAreBuffered(t *testing.T) {
	db := goalCreationTestDB(t)
	t.Chdir("../..")
	projectService := service.NewProjectService(db, repository.NewProjectRepository(db), repository.NewTaskRepository(db))
	taskService := service.NewTaskService(db, repository.NewTaskRepository(db), repository.NewUnsortedRepository(db))
	habitService := service.NewHabitService(db, repository.NewHabitRepository(db))
	jwt := jwtauth.New("HS256", []byte("test-secret"), nil)
	broken := template.New("")
	for _, name := range []string{"index", "signup", "account", "edit_account_form", "projects", "habits", "reports", "home", "project", "calendar", "create_project", "about", "terms", "help"} {
		template.Must(broken.New(name).Parse("partial content {{.Missing}}"))
	}
	user := &UserHandler{service: service.NewUserService(repository.NewUserRepository(db), jwt), templates: broken}
	projects := &ProjectsHandler{projectService: projectService, goalService: service.NewGoalService(db, repository.NewGoalRepository(db)), templates: broken}
	habits := &HabitHandler{habitService: habitService, templates: broken}
	report := &ReportHandler{projectService: projectService, taskService: taskService, habitService: habitService, templates: broken}
	misc := &MiscHandler{templates: broken}
	demo := &DemoHandler{homeTmpl: broken, projectTmpl: broken, projectsTmpl: broken, calendarTmpl: broken, reportsTmpl: broken, habitsTmpl: broken}
	for name, handle := range map[string]http.HandlerFunc{
		"sign in": user.SignInPage, "sign up": user.SignUpPage, "account": user.AccountPage, "edit account": user.EditAccountForm,
		"projects": projects.ProjectsPage, "habits": habits.HabitPage, "reports": report.ReportPage,
		"about": misc.AboutPage, "terms": misc.TermsPage, "help": misc.HelpPage,
		"demo home": demo.DemoHomePage, "demo projects": demo.DemoProjectsPage, "demo project": demo.DemoProjectPage,
		"demo form": demo.DemoCreateProjectForm, "demo calendar": demo.DemoCalendarPage, "demo habits": demo.DemoHabitPage, "demo reports": demo.DemoReportPage,
	} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/", nil)
			ctx := chi.NewRouteContext()
			ctx.URLParams.Add("projectNanoID", "demo-proj-1")
			token, _, err := jwt.Encode(map[string]interface{}{"user_id": "1"})
			if err != nil {
				t.Fatal(err)
			}
			req = req.WithContext(jwtauth.NewContext(req.Context(), token, nil))
			req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, ctx))
			response := httptest.NewRecorder()
			handle(response, req)
			if response.Code != 500 || strings.Contains(response.Body.String(), "partial content") {
				t.Fatalf("status=%d; body=%s", response.Code, response.Body.String())
			}
		})
	}
}

func TestRemainingPageInvalidClaims(t *testing.T) {
	user := &UserHandler{}
	for name, handle := range map[string]http.HandlerFunc{
		"account": user.AccountPage, "edit account": user.EditAccount,
		"projects": (&ProjectsHandler{}).ProjectsPage, "reports": (&ReportHandler{}).ReportPage, "habits": (&HabitHandler{}).HabitPage,
	} {
		t.Run(name, func(t *testing.T) {
			for _, claim := range []any{nil, 1, "0", "-1", "invalid"} {
				token, _, err := jwtauth.New("HS256", []byte("test-secret"), nil).Encode(map[string]interface{}{"user_id": claim})
				if err != nil {
					t.Fatal(err)
				}
				req := httptest.NewRequest("GET", "/", nil)
				req = req.WithContext(jwtauth.NewContext(req.Context(), token, nil))
				response := httptest.NewRecorder()
				handle(response, req)
				if response.Code != 401 {
					t.Fatalf("claim %v: status=%d; body=%s", claim, response.Code, response.Body.String())
				}
			}
		})
	}
}
