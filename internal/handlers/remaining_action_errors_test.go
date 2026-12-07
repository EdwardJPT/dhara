package handlers

import (
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"tasksmanagement/internal/repository"
	"tasksmanagement/internal/service"
	"tasksmanagement/internal/utils"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/jwtauth/v5"
)

func remainingActionRouter(db *sql.DB) *chi.Mux {
	tasks := NewTaskHandler(service.NewTaskService(db, repository.NewTaskRepository(db), repository.NewUnsortedRepository(db)))
	habits := &HabitHandler{habitService: service.NewHabitService(db, repository.NewHabitRepository(db))}
	goals := NewGoalHandler(service.NewGoalService(db, repository.NewGoalRepository(db)))
	r := chi.NewRouter()
	r.Patch("/task/{id}/status", tasks.PatchTaskStatus)
	r.Patch("/task/{id}/due-date", tasks.PatchTaskDueDate)
	r.Put("/task/{id}", tasks.EditTask)
	r.Delete("/task/{id}", tasks.DeleteTask)
	r.Post("/unsorted-task", tasks.CreateUnsortedTask)
	r.Patch("/unsorted-task/{id}", tasks.PatchUnsortedTask)
	r.Delete("/unsorted-task/{id}", tasks.DeleteUnsortedTask)
	r.Post("/unsorted-task/{id}/assign", tasks.AssignUnsortedTask)
	r.Post("/habits", habits.AddHabit)
	r.Patch("/habits/group/{group_id}/title", habits.PatchHabitsGroupTitle)
	r.Patch("/habits/group/{group_id}/is-show", habits.PatchHabitsGroupIsShow)
	r.Delete("/habits/group/{group_id}", habits.DeleteHabitsGroup)
	r.Post("/habits/check-in/{group_id}/{habit_id}", habits.HabitCheckIn)
	r.Patch("/habits/{habit_id}", habits.EditHabit)
	r.Delete("/habits/{habit_id}", habits.DeleteHabit)
	r.Post("/goals", goals.AddGoal)
	r.Patch("/goals/{goal_id}", goals.EditGoal)
	r.Delete("/goals/{goal_id}", goals.DeleteGoal)
	return r
}

func TestRemainingActionErrors(t *testing.T) {
	for _, test := range []struct {
		name, method, path, body string
		status                   int
		closedDB                 bool
	}{
		{name: "task status", method: "PATCH", path: "/task/11/status", body: `{"doneStatus":true}`, status: 200},
		{name: "missing task status", method: "PATCH", path: "/task/999/status", body: `{}`, status: 404},
		{name: "other user task status", method: "PATCH", path: "/task/21/status", body: `{}`, status: 404},
		{name: "missing task due date", method: "PATCH", path: "/task/999/due-date", body: `{}`, status: 404},
		{name: "invalid task due date", method: "PATCH", path: "/task/11/due-date", body: `{"due_date":"wrong"}`, status: 400},
		{name: "edit task", method: "PUT", path: "/task/11", body: `{"task_title":"Updated"}`, status: 200},
		{name: "missing edit task", method: "PUT", path: "/task/999", body: `{"task_title":"Updated"}`, status: 404},
		{name: "invalid edit task", method: "PUT", path: "/task/11", body: `{"task_title":""}`, status: 400},
		{name: "missing delete task", method: "DELETE", path: "/task/999", status: 404},
		{name: "invalid task ID", method: "DELETE", path: "/task/0", status: 400},
		{name: "task database failure", method: "PATCH", path: "/task/11/due-date", body: `{}`, closedDB: true, status: 500},
		{name: "create unsorted task", method: "POST", path: "/unsorted-task", body: `{"unsorted_title":"New task"}`, status: 200},
		{name: "empty unsorted title", method: "POST", path: "/unsorted-task", body: `{}`, status: 400},
		{name: "missing unsorted status", method: "PATCH", path: "/unsorted-task/999", body: `{}`, status: 404},
		{name: "missing delete unsorted", method: "DELETE", path: "/unsorted-task/999", status: 404},
		{name: "missing assign unsorted", method: "POST", path: "/unsorted-task/999/assign", body: `{"project_id":"11"}`, status: 404},
		{name: "assign missing project", method: "POST", path: "/unsorted-task/31/assign", body: `{"project_id":"999"}`, status: 404},
		{name: "assign other user project", method: "POST", path: "/unsorted-task/31/assign", body: `{"project_id":"21"}`, status: 404},
		{name: "assign unsorted", method: "POST", path: "/unsorted-task/31/assign", body: `{"project_id":"11"}`, status: 200},
		{name: "add habit", method: "POST", path: "/habits", body: `{"habit_title":"New habit","habits_group_id":1,"frequency":1}`, status: 201},
		{name: "add habit new group", method: "POST", path: "/habits", body: `{"habit_title":"New habit","habits_group_title":"New group","frequency":1}`, status: 201},
		{name: "add habit missing group", method: "POST", path: "/habits", body: `{"habit_title":"New habit","habits_group_id":999,"frequency":1}`, status: 404},
		{name: "add habit other user group", method: "POST", path: "/habits", body: `{"habit_title":"New habit","habits_group_id":2,"frequency":1}`, status: 404},
		{name: "invalid frequency", method: "POST", path: "/habits", body: `{"habit_title":"New habit","habits_group_id":1,"frequency":0}`, status: 400},
		{name: "missing group title", method: "PATCH", path: "/habits/group/999/title", body: `{"habitsGroupTitle":"Updated"}`, status: 404},
		{name: "missing group visibility", method: "PATCH", path: "/habits/group/999/is-show", body: `{"habits_group_id":999,"checked":true}`, status: 404},
		{name: "visibility database failure", method: "PATCH", path: "/habits/group/1/is-show", body: `{"habits_group_id":1,"checked":true}`, closedDB: true, status: 500},
		{name: "missing group delete", method: "DELETE", path: "/habits/group/999", status: 404},
		{name: "nonempty group", method: "DELETE", path: "/habits/group/1", status: 400},
		{name: "empty group delete", method: "DELETE", path: "/habits/group/3", status: 200},
		{name: "missing habit edit", method: "PATCH", path: "/habits/999", body: `{"habit_title":"Updated","habit_frequency":1}`, status: 404},
		{name: "other user habit edit", method: "PATCH", path: "/habits/21", body: `{"habit_title":"Updated","habit_frequency":1}`, status: 404},
		{name: "missing habit delete", method: "DELETE", path: "/habits/999", status: 404},
		{name: "missing check in offset", method: "POST", path: "/habits/check-in/1/11", body: `{"habits_group_id":1,"habit_id":11}`, status: 400},
		{name: "invalid check in offset", method: "POST", path: "/habits/check-in/1/11", body: `{"habits_group_id":1,"habit_id":11,"utc_offset_minutes":841}`, status: 400},
		{name: "check in", method: "POST", path: "/habits/check-in/1/11", body: `{"utc_offset_minutes":420,"habits_group_id":1,"habit_id":11}`, status: 200},
		{name: "missing check in", method: "POST", path: "/habits/check-in/1/999", body: `{"utc_offset_minutes":420,"habits_group_id":1,"habit_id":999}`, status: 404},
		{name: "check in wrong group", method: "POST", path: "/habits/check-in/3/11", body: `{"utc_offset_minutes":420,"habits_group_id":3,"habit_id":11}`, status: 404},
		{name: "check in other user", method: "POST", path: "/habits/check-in/2/21", body: `{"utc_offset_minutes":420,"habits_group_id":2,"habit_id":21}`, status: 404},
		{name: "check in database failure", method: "POST", path: "/habits/check-in/1/11", body: `{"utc_offset_minutes":420,"habits_group_id":1,"habit_id":11}`, closedDB: true, status: 500},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := goalCreationTestDB(t)
			for _, query := range []string{
				`INSERT INTO tasks (task_id,project_id,user_id,task_title) VALUES (11,11,1,'Own task'), (21,21,2,'Other task')`,
				`INSERT INTO unsorted (unsorted_id,user_id,unsorted_title) VALUES (31,1,'Own unsorted'), (41,2,'Other unsorted')`,
				`INSERT INTO habits_group (habits_group_id,user_id,habits_group_title) VALUES (1,1,'Own group'), (2,2,'Other group'), (3,1,'Empty group')`,
				`INSERT INTO habits (habit_id,habits_group_id,user_id,habit_title,habit_icon) VALUES (11,1,1,'Own habit',''), (21,2,2,'Other habit','')`,
			} {
				if _, err := db.Exec(query); err != nil {
					t.Fatal(err)
				}
			}
			router := remainingActionRouter(db)
			if test.closedDB {
				db.Close()
			}
			req := httptest.NewRequest(test.method, test.path, strings.NewReader(test.body))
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
			if response.Header().Get("Content-Type") != "application/json" || payload.Success != (test.status < 400) {
				t.Fatalf("unexpected API response: %+v", payload)
			}
			if strings.Contains(test.path, "/check-in/") && !strings.Contains(response.Body.String(), `"done_dates":`) {
				t.Fatal("check-in response lost its done_dates field")
			}
			for _, detail := range []string{"database is closed", "no such table", "constraint failed"} {
				if strings.Contains(response.Body.String(), detail) {
					t.Fatalf("response exposed database details: %s", response.Body.String())
				}
			}
			if test.status >= 400 && !test.closedDB {
				var unsorted, otherTask, otherHabit, ownHabits int
				for query, target := range map[string]*int{
					`SELECT COUNT(*) FROM unsorted WHERE unsorted_id=31`: &unsorted,
					`SELECT COUNT(*) FROM tasks WHERE task_id=21`:        &otherTask,
					`SELECT COUNT(*) FROM habits WHERE habit_id=21`:      &otherHabit,
					`SELECT COUNT(*) FROM habits WHERE user_id=1`:        &ownHabits,
				} {
					if err := db.QueryRow(query).Scan(target); err != nil {
						t.Fatal(err)
					}
				}
				if unsorted != 1 || otherTask != 1 || otherHabit != 1 || ownHabits != 1 {
					t.Fatal("failed action changed saved data")
				}
			}
		})
	}
}

func TestRemainingActionInvalidClaims(t *testing.T) {
	router := remainingActionRouter(nil)
	for _, route := range []struct{ method, path string }{
		{"PATCH", "/task/11/status"}, {"PATCH", "/task/11/due-date"}, {"PUT", "/task/11"}, {"DELETE", "/task/11"},
		{"POST", "/unsorted-task"}, {"PATCH", "/unsorted-task/31"}, {"DELETE", "/unsorted-task/31"}, {"POST", "/unsorted-task/31/assign"},
		{"POST", "/habits"}, {"PATCH", "/habits/group/1/title"}, {"PATCH", "/habits/group/1/is-show"}, {"DELETE", "/habits/group/1"},
		{"POST", "/habits/check-in/1/11"}, {"PATCH", "/habits/11"}, {"DELETE", "/habits/11"},
		{"POST", "/goals"}, {"PATCH", "/goals/1"}, {"DELETE", "/goals/1"},
	} {
		for _, claim := range []any{nil, 1, "0", "-1", "invalid"} {
			req := httptest.NewRequest(route.method, route.path, strings.NewReader(`{}`))
			token, _, err := jwtauth.New("HS256", []byte("test-secret"), nil).Encode(map[string]interface{}{"user_id": claim})
			if err != nil {
				t.Fatal(err)
			}
			req = req.WithContext(jwtauth.NewContext(req.Context(), token, nil))
			response := httptest.NewRecorder()
			router.ServeHTTP(response, req)
			if response.Code != 401 {
				t.Fatalf("%s %s, claim %v: status %d, body %s", route.method, route.path, claim, response.Code, response.Body.String())
			}
		}
	}
}

func TestHabitCheckInRejectsDuplicate(t *testing.T) {
	db := goalCreationTestDB(t)
	if _, err := db.Exec(`
		INSERT INTO habits_group (habits_group_id, user_id, habits_group_title) VALUES (1, 1, 'Test group');
		INSERT INTO habits (habit_id, habits_group_id, user_id, habit_title, habit_icon, frequency) VALUES (11, 1, 1, 'Read', '', 3);
	`); err != nil {
		t.Fatal(err)
	}
	router := remainingActionRouter(db)
	token, _, err := jwtauth.New("HS256", []byte("test-secret"), nil).Encode(map[string]interface{}{"user_id": "1"})
	if err != nil {
		t.Fatal(err)
	}
	for _, status := range []int{200, 409} {
		req := httptest.NewRequest("POST", "/habits/check-in/1/11", strings.NewReader(`{"habit_id":11,"habits_group_id":1,"utc_offset_minutes":420}`))
		req = req.WithContext(jwtauth.NewContext(req.Context(), token, nil))
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		if response.Code != status {
			t.Fatalf("status=%d, want %d; body=%s", response.Code, status, response.Body.String())
		}
		var payload HabitCheckInResponse
		if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if payload.Success != (status == 200) {
			t.Fatalf("unexpected response: %+v", payload)
		}
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM habits_done_date WHERE habit_id = 11`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 3 {
		t.Fatalf("rows=%d; want one frequency batch of 3", count)
	}
}
