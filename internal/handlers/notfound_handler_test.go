package handlers

import (
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tasksmanagement/internal/repository"
	"tasksmanagement/internal/service"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/jwtauth/v5"
)

func TestNotFoundPageMessages(t *testing.T) {
	t.Chdir("../..")
	for _, test := range []struct {
		name, message, want string
	}{
		{name: "default", want: "We couldn’t find the page you’re looking for."},
		{name: "custom", message: "This project is unavailable.", want: "This project is unavailable."},
		{name: "escaped", message: "<script>alert('test')</script>", want: "&lt;script&gt;"},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			if test.message == "" {
				NotFoundHandler(response, httptest.NewRequest(http.MethodGet, "/missing", nil))
			} else {
				renderNotFound(response, test.message)
			}
			if response.Code != http.StatusNotFound || response.Header().Get("Content-Type") != "text/html; charset=utf-8" {
				t.Fatalf("unexpected response: status %d, headers %v", response.Code, response.Header())
			}
			if !strings.Contains(response.Body.String(), test.want) {
				t.Fatalf("response does not contain %q", test.want)
			}
			if test.name == "escaped" && strings.Contains(response.Body.String(), test.message) {
				t.Fatal("message was rendered as raw HTML")
			}
		})
	}
}

func TestProjectPageMissingProject(t *testing.T) {
	for _, test := range []struct {
		name, nanoid string
		brokenDB     bool
		status       int
	}{
		{name: "missing", nanoid: "missing", status: http.StatusNotFound},
		{name: "other user", nanoid: "other", status: http.StatusNotFound},
		{name: "database failure", nanoid: "first", brokenDB: true, status: http.StatusInternalServerError},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := goalCreationTestDB(t)
			t.Chdir("../..")
			if test.brokenDB {
				if err := db.Close(); err != nil {
					t.Fatal(err)
				}
			}
			handler := &ProjectHandler{
				projectService: service.NewProjectService(db, repository.NewProjectRepository(db), repository.NewTaskRepository(db)),
			}
			router := chi.NewRouter()
			router.Get("/project/{projectNanoID}", handler.ProjectPage)
			token, _, err := jwtauth.New("HS256", []byte("test-secret"), nil).Encode(map[string]interface{}{"user_id": "1"})
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodGet, "/project/"+test.nanoid, nil)
			req = req.WithContext(jwtauth.NewContext(req.Context(), token, nil))
			response := httptest.NewRecorder()
			router.ServeHTTP(response, req)
			if response.Code != test.status {
				t.Fatalf("status = %d, want %d; body = %s", response.Code, test.status, response.Body.String())
			}
			if test.status == http.StatusNotFound {
				body := html.UnescapeString(response.Body.String())
				if !strings.Contains(body, "We couldn’t find this project.") || !strings.Contains(body, "Back to Home") {
					t.Fatal("missing styled project-specific 404 response")
				}
			}
		})
	}
}
