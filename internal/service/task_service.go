package service

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"tasksmanagement/internal/database"
	errs "tasksmanagement/internal/errors"
	"tasksmanagement/internal/models"
	"tasksmanagement/internal/repository"
)

type TaskService struct {
	repoTask     *repository.TaskRepository
	repoUnsorted *repository.UnsortedRepository
	transaction  *database.Transaction
}

func NewTaskService(db *sql.DB, repoTask *repository.TaskRepository, repoUnsorted *repository.UnsortedRepository) *TaskService {
	return &TaskService{
		repoTask:     repoTask,
		repoUnsorted: repoUnsorted,
		transaction:  database.InitTransactionObject(db),
	}
}

// --- Task Operations ---

func (s *TaskService) GetUserTasks(userId int64) ([]models.Task, error) {
	return s.repoTask.GetUserTasks(userId)
}

func (s *TaskService) UpdateTaskStatus(req models.UpdateTaskStatusRequest, userId int64) error {
	return s.repoTask.UpdateStatus(req, userId)
}

func (s *TaskService) UpdateTaskDueDate(req models.UpdateTaskDueRequest, userId int64) error {
	return s.repoTask.UpdateDueDate(req, userId)
}

func (s *TaskService) GetProjectTasks(userId, projectId int64) ([]models.Task, error) {
	return s.repoTask.GetProjectTasks(userId, projectId)
}

func (s *TaskService) CreateTasks(taskData []models.InputAddTask, projectId, userId int64) error {
	tx, err := s.transaction.Start()
	if err != nil {
		return fmt.Errorf("start task creation transaction: %w", err)
	}
	defer tx.Rollback()

	insertedTasks, err := s.repoTask.CreateTasks(taskData, projectId, userId, tx)
	if err != nil {
		return fmt.Errorf("insert tasks: %w", err)
	}
	if insertedTasks != len(taskData) {
		return errors.New("not all tasks were inserted")
	}
	return tx.Commit()
}

func (s *TaskService) EditTask(userId, taskId int64, req models.UpdateTaskRequest) error {
	// Validation
	if req.TaskTitle == "" {
		return errs.ErrEmptyTaskTitle
	}
	if req.TaskDueDate != "" {
		if _, err := time.Parse("2006-01-02", req.TaskDueDate); err != nil {
			return errs.ErrInvalidTaskDueDate
		}
	}
	if req.TaskIsDone && req.TaskDoneDate == 0 {
		return errs.ErrInvalidTaskDoneDate
	}
	return s.repoTask.Update(userId, taskId, req)
}

func (s *TaskService) DeleteTask(userId, taskId int64) error {
	return s.repoTask.Delete(userId, taskId)
}

// --- Unsorted Operations ---

func (s *TaskService) GetUserUnsorteds(userId int64) ([]models.UnsortedTask, error) {
	return s.repoUnsorted.GetUserUnsorteds(userId)
}

func (s *TaskService) AddUnsortedTask(userId int64, req models.CreateUnsortedTask) (int64, error) {
	return s.repoUnsorted.Create(userId, req)
}

func (s *TaskService) UpdateUnsortedStatus(req models.UpdateUnsortedStatusRequest, userId int64) error {
	return s.repoUnsorted.UpdateStatus(req, userId)
}

func (s *TaskService) DeleteUnsortedTask(userId, unsortedId int64) (int64, error) {
	deletedUnsorted, err := s.repoUnsorted.Delete(userId, unsortedId, nil)
	if err != nil {
		return 0, err
	}
	return deletedUnsorted.ID, nil
}

func (s *TaskService) AssignUnsortedTask(userId, projectId, unsortedId int64) (models.Task, error) {
	tx, err := s.transaction.Start()
	if err != nil {
		return models.Task{}, err
	}
	defer tx.Rollback()

	deletedUnsorted, err := s.repoUnsorted.Delete(userId, unsortedId, tx)
	if err != nil {
		return models.Task{}, err
	}

	task, err := s.repoTask.CreateWithUnsorted(deletedUnsorted, projectId, tx)
	if err != nil {
		return models.Task{}, err
	}

	if err := tx.Commit(); err != nil {
		return models.Task{}, err
	}

	return task, nil
}

func (s *TaskService) GetUserTaskStats(userID int64, offset, inverseOffset string) (*models.TaskStats, error) {
	return s.repoTask.GetTaskStatsByUserID(userID, offset, inverseOffset)
}
