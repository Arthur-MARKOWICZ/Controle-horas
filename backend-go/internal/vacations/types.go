// Package vacations lets users request a vacation period and managers decide. Approved vacations
// are a day off of that user only, exposed to the calculation as a holidaycal.Source.
package vacations

import (
	"time"

	"controle-horas/backend-go/internal/domain"
)

type Status string

const (
	StatusPending   Status = "PENDING"
	StatusApproved  Status = "APPROVED"
	StatusRejected  Status = "REJECTED"
	StatusCancelled Status = "CANCELLED"
)

// Vacation is one requested period, both dates inclusive.
type Vacation struct {
	ID           string
	UserID       string
	UserName     string
	StartDate    string
	EndDate      string
	Note         *string
	Status       Status
	DecidedByID  *string
	DecidedAt    *time.Time
	DecisionNote *string
	CreatedAt    time.Time
}

// Response is the public contract of a vacation.
type Response struct {
	ID           string  `json:"id"`
	UserID       string  `json:"userId"`
	UserName     string  `json:"userName"`
	StartDate    string  `json:"startDate"`
	EndDate      string  `json:"endDate"`
	Note         *string `json:"note"`
	Status       Status  `json:"status"`
	DecidedByID  *string `json:"decidedById"`
	DecidedAt    *string `json:"decidedAt"`
	DecisionNote *string `json:"decisionNote"`
	CreatedAt    string  `json:"createdAt"`
}

func ToResponse(item Vacation) Response {
	return Response{
		ID: item.ID, UserID: item.UserID, UserName: item.UserName, StartDate: item.StartDate, EndDate: item.EndDate,
		Note: item.Note, Status: item.Status, DecidedByID: item.DecidedByID, DecidedAt: domain.ISOPtr(item.DecidedAt),
		DecisionNote: item.DecisionNote, CreatedAt: domain.ISO(item.CreatedAt),
	}
}

func ToResponses(items []Vacation) []Response {
	result := make([]Response, 0, len(items))
	for _, item := range items {
		result = append(result, ToResponse(item))
	}
	return result
}
