package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tasksmanagement/internal/models"
	"tasksmanagement/internal/repository"
	"tasksmanagement/internal/service"
	"tasksmanagement/internal/utils"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/jwtauth/v5"
)

func TestProjectActionQueries(t *testing.T) {
	const addTasks = `{"projectId":11,"task_data":[{"task_title":"First task"},{"task_title":"Second task"}]}`
	const editProject = `{"project_id":11,"project_title":"Updated project","start_date":"2026-11-10"}`
	for _, test := range []struct {
		name, method, nanoid, body, setupSQL string
		status                               int
		closedDB                             bool
	}{
		{name: "add tasks", method: "POST", nanoid: "first", body: addTasks, status: 200},
		{name: "add using URL ID", method: "POST", nanoid: "first", body: `{"task_data":[{"task_title":"First task"},{"task_title":"Second task"}]}`, status: 200},
		{name: "add to missing project", method: "POST", nanoid: "missing", body: addTasks, status: 404},
		{name: "add to other user project", method: "POST", nanoid: "other", body: addTasks, status: 404},
		{name: "add mismatched project ID", method: "POST", nanoid: "second", body: addTasks, status: 400},
		{name: "empty tasks", method: "POST", nanoid: "first", body: `{"projectId":11,"task_data":[]}`, status: 400},
		{name: "invalid task JSON", method: "POST", nanoid: "first", body: `{`, status: 400},
		{name: "add lookup failure", method: "POST", nanoid: "first", body: addTasks, closedDB: true, status: 500},
		{
			name: "insert failure rolls back earlier tasks", method: "POST", nanoid: "first", body: addTasks, status: 500,
			setupSQL: `CREATE TRIGGER fail_task_insert BEFORE INSERT ON tasks WHEN NEW.task_title = 'Second task' BEGIN SELECT RAISE(ABORT, 'insert failed'); END`,
		},
		{
			name: "commit failure rolls back tasks", method: "POST", nanoid: "first", body: addTasks, status: 500,
			setupSQL: `CREATE TABLE task_checks (user_id INTEGER REFERENCES users(user_id) DEFERRABLE INITIALLY DEFERRED);
			CREATE TRIGGER fail_task_commit AFTER INSERT ON tasks BEGIN INSERT INTO task_checks VALUES (999); END;`,
		},
		{name: "edit project", method: "PATCH", nanoid: "first", body: editProject, status: 200},
		{name: "edit using URL ID", method: "PATCH", nanoid: "first", body: `{"project_title":"Updated project","start_date":"2026-11-10"}`, status: 200},
		{name: "edit missing project", method: "PATCH", nanoid: "missing", body: editProject, status: 404},
		{name: "edit other user project", method: "PATCH", nanoid: "other", body: editProject, status: 404},
		{name: "edit mismatched project ID", method: "PATCH", nanoid: "second", body: editProject, status: 400},
		{name: "invalid edit JSON", method: "PATCH", nanoid: "first", body: `{`, status: 400},
		{name: "edit lookup failure", method: "PATCH", nanoid: "first", body: editProject, closedDB: true, status: 500},
		{
			name: "update failure", method: "PATCH", nanoid: "first", body: editProject, status: 500,
			setupSQL: `CREATE TRIGGER fail_project_update BEFORE UPDATE ON projects BEGIN SELECT RAISE(ABORT, 'update failed'); END`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := goalCreationTestDB(t)
			if test.setupSQL != "" {
				if _, err := db.Exec(test.setupSQL); err != nil {
					t.Fatal(err)
				}
			}
			handler := &ProjectHandler{
				projectService: service.NewProjectService(db, repository.NewProjectRepository(db), repository.NewTaskRepository(db)),
				taskService:    service.NewTaskService(db, repository.NewTaskRepository(db), repository.NewUnsortedRepository(db)),
			}
			if test.closedDB {
				db.Close()
			}
			router := chi.NewRouter()
			router.Post("/project/{projectNanoID}", handler.AddTasks)
			router.Patch("/project/{projectNanoID}", handler.EditProject)
			req := httptest.NewRequest(test.method, "/project/"+test.nanoid, strings.NewReader(test.body))
			token, _, err := jwtauth.New("HS256", []byte("test-secret"), nil).Encode(map[string]interface{}{"user_id": "1"})
			if err != nil {
				t.Fatal(err)
			}
			req = req.WithContext(jwtauth.NewContext(req.Context(), token, nil))
			response := httptest.NewRecorder()
			router.ServeHTTP(response, req)
			if response.Code != test.status {
				t.Fatalf("status = %d, want %d; body = %s", response.Code, test.status, response.Body.String())
			}
			var payload utils.APIResponse
			if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
				t.Fatal(err)
			}
			if response.Header().Get("Content-Type") != "application/json" || payload.Success != (test.status == 200) {
				t.Fatalf("unexpected API response: %+v", payload)
			}
			if test.status != 200 && payload.Message == "" {
				t.Fatal("error response has no message")
			}
			if test.closedDB {
				return
			}
			var taskCount, counter int
			var title, otherTitle string
			if err := db.QueryRow(`SELECT COUNT(*) FROM tasks`).Scan(&taskCount); err != nil {
				t.Fatal(err)
			}
			if err := db.QueryRow(`SELECT project_title, to_dos_all FROM projects WHERE project_id = 11`).Scan(&title, &counter); err != nil {
				t.Fatal(err)
			}
			if err := db.QueryRow(`SELECT project_title FROM projects WHERE project_id = 21`).Scan(&otherTitle); err != nil {
				t.Fatal(err)
			}
			wantTasks, wantTitle := 0, "First project"
			if test.status == 200 {
				if test.method == "POST" {
					wantTasks = 2
				} else {
					wantTitle = "Updated project"
				}
			}
			if taskCount != wantTasks || counter != wantTasks || title != wantTitle || otherTitle != "Other user project" {
				t.Fatalf("unexpected saved data: tasks=%d, counter=%d, title=%q, other title=%q", taskCount, counter, title, otherTitle)
			}
		})
	}
}

func TestProjectPageQueryFailures(t *testing.T) {
	for _, test := range []struct {
		name, setupSQL, message string
		status                  int
	}{
		{name: "empty task list", status: 200, message: "First project"},
		{name: "tasks query failure", setupSQL: `DROP TABLE tasks`, status: 500, message: "Failed to load this project's tasks"},
		{name: "priority query failure uses large fallback", setupSQL: `ALTER TABLE projects RENAME COLUMN project_id TO renamed_project_id`, status: 200, message: "window.countPriorityProjects = JSON.parse(`2147483647`)"},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := goalCreationTestDB(t)
			if test.setupSQL != "" {
				if _, err := db.Exec(test.setupSQL); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir("../..")
			handler := NewProjectHandler(
				service.NewProjectService(db, repository.NewProjectRepository(db), repository.NewTaskRepository(db)),
				service.NewTaskService(db, repository.NewTaskRepository(db), repository.NewUnsortedRepository(db)),
			)
			router := chi.NewRouter()
			router.Get("/project/{projectNanoID}", handler.ProjectPage)
			token, _, err := jwtauth.New("HS256", []byte("test-secret"), nil).Encode(map[string]interface{}{"user_id": "1"})
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodGet, "/project/first", nil)
			req = req.WithContext(jwtauth.NewContext(req.Context(), token, nil))
			response := httptest.NewRecorder()
			router.ServeHTTP(response, req)
			if response.Code != test.status || !strings.Contains(response.Body.String(), test.message) {
				t.Fatalf("status = %d, want %d; body = %s", response.Code, test.status, response.Body.String())
			}
		})
	}
}

func TestProjectInvalidClaims(t *testing.T) {
	handler := &ProjectHandler{}
	router := chi.NewRouter()
	router.Get("/project/{projectNanoID}", handler.ProjectPage)
	router.Post("/project/{projectNanoID}", handler.AddTasks)
	router.Patch("/project/{projectNanoID}", handler.EditProject)
	router.Delete("/project/{projectNanoID}", handler.DeleteProject)
	for _, method := range []string{"GET", "POST", "PATCH", "DELETE"} {
		for _, userID := range []any{nil, 1, "invalid", "0", "-1"} {
			token, _, err := jwtauth.New("HS256", []byte("test-secret"), nil).Encode(map[string]interface{}{"user_id": userID})
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(method, "/project/first", nil)
			req = req.WithContext(jwtauth.NewContext(req.Context(), token, nil))
			response := httptest.NewRecorder()
			router.ServeHTTP(response, req)
			if response.Code != http.StatusUnauthorized {
				t.Fatalf("%s with claim %v: status = %d", method, userID, response.Code)
			}
		}
	}
}

func TestProjectUpdateUnavailableProject(t *testing.T) {
	db := goalCreationTestDB(t)
	projectService := service.NewProjectService(db, repository.NewProjectRepository(db), repository.NewTaskRepository(db))
	for _, id := range []int64{999, 21} {
		if err := projectService.UpdateProject(1, id, models.EditProjectRequest{Title: "Updated"}); !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("update project %d: %v", id, err)
		}
	}
}

func TestProjectTemplateFailure(t *testing.T) {
	handler := &ProjectHandler{templates: template.Must(template.New("project").Parse("partial content {{.Missing}}"))}
	response := httptest.NewRecorder()
	handler.render(response, "project", struct{}{})
	if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "partial content") {
		t.Fatalf("unexpected template failure response: %d, %s", response.Code, response.Body.String())
	}
}
