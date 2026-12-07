package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"tasksmanagement/internal/middleware"
	"tasksmanagement/internal/repository"
	"tasksmanagement/internal/service"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/jwtauth/v5"
)

func TestDeleteProject(t *testing.T) {
	for _, test := range []struct {
		name, nanoid, failureSQL string
		status                   int
		unauthorized             bool
		invalidUser              bool
	}{
		{name: "project and its tasks", nanoid: "first", status: http.StatusOK},
		{name: "project without tasks", nanoid: "second", status: http.StatusOK},
		{name: "other user project", nanoid: "other", status: http.StatusNotFound},
		{name: "missing project", nanoid: "missing", status: http.StatusNotFound},
		{name: "unauthenticated", nanoid: "first", status: http.StatusSeeOther, unauthorized: true},
		{name: "invalid user claim", nanoid: "first", status: http.StatusUnauthorized, invalidUser: true},
		{
			name: "project deletion failure rolls back tasks", nanoid: "first", status: http.StatusInternalServerError,
			failureSQL: `CREATE TRIGGER block_project_delete BEFORE DELETE ON projects BEGIN SELECT RAISE(ABORT, 'delete failed'); END`,
		},
		{
			name: "goal cleanup failure rolls back project and tasks", nanoid: "first", status: http.StatusInternalServerError,
			failureSQL: `CREATE TRIGGER block_goal_update BEFORE UPDATE ON goals BEGIN SELECT RAISE(ABORT, 'cleanup failed'); END`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := goalCreationTestDB(t)
			for _, query := range []string{
				`INSERT INTO tasks (task_id, project_id, user_id, task_title, is_done) VALUES (1, 11, 1, 'First task', 0), (2, 11, 1, 'Done task', 1), (3, 21, 2, 'Other user task', 0)`,
				`INSERT INTO goals (goal_id, user_id, goal_title, project_ids) VALUES (1, 1, 'Multiple projects', '[11,12]'), (2, 1, 'Single project', '[11]'), (3, 2, 'Other user goal', '[21]')`,
			} {
				if _, err := db.Exec(query); err != nil {
					t.Fatal(err)
				}
			}
			if test.failureSQL != "" {
				if _, err := db.Exec(test.failureSQL); err != nil {
					t.Fatal(err)
				}
			}

			handler := &ProjectHandler{
				projectService: service.NewProjectService(db, repository.NewProjectRepository(db), repository.NewTaskRepository(db)),
			}
			jwt := jwtauth.New("HS256", []byte("test-secret"), nil)
			router := chi.NewRouter()
			router.Route("/project", func(r chi.Router) {
				r.Use(middleware.Auth(jwt))
				r.Delete("/{projectNanoID}", handler.DeleteProject)
			})
			req := httptest.NewRequest(http.MethodDelete, "/project/"+test.nanoid, nil)
			if !test.unauthorized {
				var userID any = "1"
				if test.invalidUser {
					userID = 1
				}
				_, token, err := jwt.Encode(map[string]interface{}{"user_id": userID})
				if err != nil {
					t.Fatal(err)
				}
				req.AddCookie(&http.Cookie{Name: "bearer", Value: token})
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, req)
			if response.Code != test.status {
				t.Fatalf("status = %d, want %d; body = %s", response.Code, test.status, response.Body.String())
			}

			deletedID := 0
			if test.status == http.StatusOK {
				deletedID = 11
				if test.nanoid == "second" {
					deletedID = 12
				}
			}
			for _, id := range []int{11, 12, 13, 21} {
				var count int
				if err := db.QueryRow(`SELECT COUNT(*) FROM projects WHERE project_id = ?`, id).Scan(&count); err != nil {
					t.Fatal(err)
				}
				want := 1
				if id == deletedID {
					want = 0
				}
				if count != want {
					t.Fatalf("project %d count = %d, want %d", id, count, want)
				}
			}
			var taskCount int
			if err := db.QueryRow(`SELECT COUNT(*) FROM tasks`).Scan(&taskCount); err != nil {
				t.Fatal(err)
			}
			wantTasks := 3
			if deletedID == 11 {
				wantTasks = 1
			}
			if taskCount != wantTasks {
				t.Fatalf("task count = %d, want %d", taskCount, wantTasks)
			}
			if deletedID != 11 {
				var all, done int
				if err := db.QueryRow(`SELECT to_dos_all, to_dos_done FROM projects WHERE project_id = 11`).Scan(&all, &done); err != nil || all != 2 || done != 1 {
					t.Fatalf("project counters changed: %d/%d (%v)", done, all, err)
				}
			}
			wantGoals := []string{"[11,12]", "[11]", "[21]"}
			if deletedID == 11 {
				wantGoals = []string{"[12]", "[]", "[21]"}
			} else if deletedID == 12 {
				wantGoals[0] = "[11]"
			}
			for i, want := range wantGoals {
				var ids string
				if err := db.QueryRow(`SELECT project_ids FROM goals WHERE goal_id = ?`, i+1).Scan(&ids); err != nil || ids != want {
					t.Fatalf("goal %d attachments = %q, want %q (%v)", i+1, ids, want, err)
				}
			}
		})
	}
}
