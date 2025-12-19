package main

import (
	"time"
	"github.com/google/uuid"
)

type GradeEvent struct {
	EventId     uuid.UUID `json:"eventId"`
	StudentName string    `json:"studentName"`
	Subject     string    `json:"subject"`
	Grade       int       `json:"grade"`
	RecordedAt  time.Time `json:"recordedAt"`
}

type LogEntry struct {
	Level     string    `json:"level"`
	Source    string    `json:"source"`
	Message   string    `json:"message"`
	Timestamp time.Time `json:"timestamp"`
}
