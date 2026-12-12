package control

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// TaskStopDir is the directory under .colony holding one stop file per task.
// The loop polls it, so any process can stop a task whoever started the loop.
const TaskStopDir = "stop"

const (
	// StatePaused is the state of a task the user stopped. The loop never
	// picks it up until it is set back to "open".
	StatePaused = "paused"
	// PausedFeedback is the LastFeedback of a paused task. Keep it when setting
	// the task back to "open": it tells the loop to continue the existing work
	// instead of building afresh.
	PausedFeedback = "paused by user"
)

// RequestTaskStop asks the loop to stop one running task by creating
// .colony/stop/<taskID>. Requesting twice is not an error.
func RequestTaskStop(colonyDir, taskID string) error {
	path, err := taskStopPath(colonyDir, taskID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("create stop dir: %w", err)
	}
	if err := os.WriteFile(path, nil, 0644); err != nil {
		return fmt.Errorf("write stop file: %w", err)
	}
	return nil
}

// TaskStopRequested reports whether a stop file exists for the task. An
// invalid ID can have no stop file, so it reports false.
func TaskStopRequested(colonyDir, taskID string) bool {
	path, err := taskStopPath(colonyDir, taskID)
	if err != nil {
		return false
	}
	_, err = os.Stat(path)
	return err == nil
}

// ClearTaskStop removes the task's stop file. A missing file is not an error.
func ClearTaskStop(colonyDir, taskID string) error {
	path, err := taskStopPath(colonyDir, taskID)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove stop file: %w", err)
	}
	return nil
}

// taskStopPath returns the task's stop file path, rejecting IDs that would
// resolve to anything but a file directly inside the stop directory.
func taskStopPath(colonyDir, taskID string) (string, error) {
	if colonyDir == "" {
		return "", errors.New("colony directory unknown")
	}
	if taskID == "" {
		return "", errors.New("task id is empty")
	}
	if taskID == "." || taskID == ".." || strings.ContainsAny(taskID, "/\\\x00") {
		return "", fmt.Errorf("invalid task id %q", taskID)
	}
	return filepath.Join(colonyDir, TaskStopDir, taskID), nil
}
