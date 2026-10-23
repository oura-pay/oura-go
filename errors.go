package oura

import "fmt"

// Error is raised for every non-2xx API response and transport failure.
type Error struct {
	Code      string
	Message   string
	Status    int // HTTP status, or 0 for connection errors
	Details   any
	RequestID string
}

func (e *Error) Error() string {
	return fmt.Sprintf("oura: %s (%s, status %d)", e.Message, e.Code, e.Status)
}
