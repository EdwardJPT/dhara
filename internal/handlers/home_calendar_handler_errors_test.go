package handlers

import (
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"tasksmanagement/internal/repository"
	"tasksmanagement/internal/service"

	"github.com/go-chi/jwtauth/v5"
)

func TestHomeAndCalendarQueryErrors(t *testing.T) {
	for _, test := range []struct {
		name, page, setupSQL, message string
		status                        int
		brokenTemplate                bool
	}{
		{name: "empty home", page: "home", status: 200, message: "window.projectList = JSON.parse(`[]`)"},
		{name: "home projects failure", page: "home", setupSQL: "DROP TABLE projects", status: 500, message: "Failed to load your projects"},
		{name: "home tasks failure", page: "home", setupSQL: "DROP TABLE tasks", status: 500, message: "Failed to load your tasks"},
		{name: "home unsorted failure", page: "home", setupSQL: "DROP TABLE unsorted", status: 500, message: "Failed to load your unsorted tasks"},
		{name: "home goals failure", page: "home", setupSQL: "DROP TABLE goals", status: 500, message: "Failed to load your goals"},
		{name: "home template failure", page: "home", brokenTemplate: true, status: 500, message: "Internal Server Error"},
		{name: "empty calendar", page: "calendar", status: 200, message: "<title>Calendar | Dhara</title>"},
		{name: "calendar tasks failure", page: "calendar", setupSQL: "DROP TABLE tasks", status: 500, message: "Failed to load your calendar tasks"},
		{name: "calendar unsorted failure", page: "calendar", setupSQL: "DROP TABLE unsorted", status: 500, message: "Failed to load your calendar's unsorted tasks"},
		{name: "calendar without habit check-ins", page: "calendar", setupSQL: "DROP TABLE habits_done_date", status: 200, message: "<title>Calendar | Dhara</title>"},
		{name: "calendar template failure", page: "calendar", brokenTemplate: true, status: 500, message: "There's a problem in the server."},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := goalCreationTestDB(t)
			if _, err := db.Exec(`INSERT INTO users (user_id, username, email, password) VALUES (3, 'empty', 'empty@example.com', 'test')`); err != nil {
				t.Fatal(err)
			}
			if test.setupSQL != "" {
				if _, err := db.Exec(test.setupSQL); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir("../..")
			var handle http.HandlerFunc
			if test.page == "home" {
				handler := NewHomeHandler(
					service.NewProjectService(db, repository.NewProjectRepository(db), repository.NewTaskRepository(db)),
					service.NewTaskService(db, repository.NewTaskRepository(db), repository.NewUnsortedRepository(db)),
					service.NewGoalService(db, repository.NewGoalRepository(db)),
				)
				if test.brokenTemplate {
					handler.templates = template.Must(template.New("home").Parse("partial content {{.Missing}}"))
				}
				handle = handler.HomePage
			} else {
				handler := NewCalendarHandler(db)
				if test.brokenTemplate {
					handler.templates = template.Must(template.New("calendar").Parse("partial content {{.Missing}}"))
				}
				handle = handler.CalendarPage
			}
			token, _, err := jwtauth.New("HS256", []byte("test-secret"), nil).Encode(map[string]interface{}{"user_id": "3"})
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodGet, "/"+test.page, nil)
			req = req.WithContext(jwtauth.NewContext(req.Context(), token, nil))
			response := httptest.NewRecorder()
			handle(response, req)
			if response.Code != test.status || !strings.Contains(response.Body.String(), test.message) {
				t.Fatalf("status = %d, want %d; body = %s", response.Code, test.status, response.Body.String())
			}
			if strings.Contains(response.Body.String(), "partial content") {
				t.Fatal("failed template sent partial HTML")
			}
			if test.status == 200 && response.Header().Get("Content-Type") != "text/html; charset=utf-8" {
				t.Fatal("successful page has incorrect content type")
			}
		})
	}
}

func TestHomeAndCalendarInvalidClaims(t *testing.T) {
	home := &HomeHandler{templates: template.Must(template.New("create_project_resp").Parse("<p>{{.Message}}</p>"))}
	calendar := &CalendarHandler{}
	for name, handle := range map[string]http.HandlerFunc{
		"home": home.HomePage, "create project": home.CreateProject, "calendar": calendar.CalendarPage,
	} {
		t.Run(name, func(t *testing.T) {
			for _, userID := range []any{nil, 1, "invalid", "0", "-1"} {
				token, _, err := jwtauth.New("HS256", []byte("test-secret"), nil).Encode(map[string]interface{}{"user_id": userID})
				if err != nil {
					t.Fatal(err)
				}
				req := httptest.NewRequest(http.MethodPost, "/", nil)
				req = req.WithContext(jwtauth.NewContext(req.Context(), token, nil))
				response := httptest.NewRecorder()
				handle(response, req)
				if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), "Invalid credentials") {
					t.Fatalf("claim %v: status = %d; body = %s", userID, response.Code, response.Body.String())
				}
			}
		})
	}
}

func TestHomeCreateProjectResponses(t *testing.T) {
	for _, test := range []struct {
		name, missingField, setupSQL string
		status                       int
		malformed, brokenTemplate    bool
	}{
		{name: "success", status: 201},
		{name: "missing title", missingField: "title", status: 400},
		{name: "missing description", missingField: "desc", status: 400},
		{name: "missing due date", missingField: "due_date", status: 400},
		{name: "missing task title", missingField: "task-title", status: 400},
		{name: "missing task due date", missingField: "task-due_date", status: 400},
		{name: "malformed form", malformed: true, status: 400},
		{name: "project insert failure", setupSQL: `CREATE TRIGGER fail_project_insert BEFORE INSERT ON projects BEGIN SELECT RAISE(ABORT, 'insert failed'); END`, status: 500},
		{name: "task insert failure rolls back project", setupSQL: `CREATE TRIGGER fail_task_insert BEFORE INSERT ON tasks BEGIN SELECT RAISE(ABORT, 'insert failed'); END`, status: 500},
		{name: "response template failure", brokenTemplate: true, status: 500},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := goalCreationTestDB(t)
			if test.setupSQL != "" {
				if _, err := db.Exec(test.setupSQL); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir("../..")
			handler := NewHomeHandler(service.NewProjectService(db, repository.NewProjectRepository(db), repository.NewTaskRepository(db)), nil, nil)
			if test.brokenTemplate {
				handler.templates = template.Must(template.New("create_project_resp").Parse("partial content {{.Missing}}"))
			}
			form := url.Values{
				"title": {"New project"}, "desc": {"Description"}, "due_date": {"2026-11-15"},
				"task-title": {"First task"}, "task-due_date": {"2026-11-15"},
			}
			if test.missingField != "" {
				form.Set(test.missingField, " \t")
			}
			body := form.Encode()
			if test.malformed {
				body = "title=%invalid"
			}
			req := httptest.NewRequest(http.MethodPost, "/home/create-project", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("HX-Request", "true")
			token, _, err := jwtauth.New("HS256", []byte("test-secret"), nil).Encode(map[string]interface{}{"user_id": "1"})
			if err != nil {
				t.Fatal(err)
			}
			req = req.WithContext(jwtauth.NewContext(req.Context(), token, nil))
			response := httptest.NewRecorder()
			handler.CreateProject(response, req)
			if response.Code != test.status {
				t.Fatalf("status = %d, want %d; body = %s", response.Code, test.status, response.Body.String())
			}
			if strings.Contains(response.Body.String(), "partial content") {
				t.Fatal("failed response template sent partial HTML")
			}
			if !test.brokenTemplate && (response.Header().Get("Content-Type") != "text/html; charset=utf-8" || !strings.Contains(response.Body.String(), "<div")) {
				t.Fatal("create project response is not an HTML fragment")
			}
			var projects, tasks int
			if err := db.QueryRow(`SELECT COUNT(*) FROM projects`).Scan(&projects); err != nil {
				t.Fatal(err)
			}
			if err := db.QueryRow(`SELECT COUNT(*) FROM tasks`).Scan(&tasks); err != nil {
				t.Fatal(err)
			}
			wantProjects, wantTasks := 4, 0
			if test.status == 201 || test.brokenTemplate {
				wantProjects, wantTasks = 5, 1
			}
			if projects != wantProjects || tasks != wantTasks {
				t.Fatalf("unexpected saved data: projects=%d, tasks=%d", projects, tasks)
			}
		})
	}
}
