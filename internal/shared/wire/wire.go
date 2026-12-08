package wire

import "time"

type Submission struct {
	ID           string    `json:"id"`
	StudentID    string    `json:"student_id"`
	AssignmentID string    `json:"assignment_id"`
	ArtifactID   string    `json:"artifact_id"`
	SubmittedAt  time.Time `json:"submitted_at"`
}

type SubmitRequest struct {
	SubmissionID string `json:"submission_id"`
	StudentID    string `json:"student_id"`
	AssignmentID string `json:"assignment_id"`
	FileName     string `json:"file_name"`
	Content      []byte `json:"content"`
}

type AnalyzeRequest struct {
	SubmissionID string `json:"submission_id"`
}

type Assignment struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	StrategyID string `json:"strategy_id"`
}

type CreateAssignment struct {
	Name       string `json:"name"`
	StrategyID string `json:"strategy_id"`
}

type Report struct {
	ID           string    `json:"id"`
	SubmissionID string    `json:"submission_id"`
	StudentID    string    `json:"student_id"`
	AssignmentID string    `json:"assignment_id"`
	StrategyID   string    `json:"strategy_id"`
	Success      bool      `json:"success"`
	Status       string    `json:"status"`
	Details      []string  `json:"details"`
	SubmittedAt  time.Time `json:"submitted_at"`
	CreatedAt    time.Time `json:"created_at"`
}

type Error struct {
	Code         string `json:"code"`
	Message      string `json:"message"`
	SubmissionID string `json:"submission_id,omitempty"`
}
