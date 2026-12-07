package errs

import "errors"

var (
	ErrEmptyTaskTitle      = errors.New("task title is required")
	ErrInvalidTaskDueDate  = errors.New("invalid due date format. Use YYYY-MM-DD")
	ErrInvalidTaskDoneDate = errors.New("invalid done date format. Use unix epoch time")
)
