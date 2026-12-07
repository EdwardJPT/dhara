package errs

import "errors"

var ErrHabitGroupNotEmpty = errors.New("group is not empty")
var ErrHabitAlreadyCheckedIn = errors.New("habit already checked in today")
var ErrInvalidHabitOffset = errors.New("invalid habit check-in timezone offset")
