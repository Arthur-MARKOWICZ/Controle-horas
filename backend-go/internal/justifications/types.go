// Package justifications lets employees ask for the credit of minutes of a day and managers decide.
package justifications

import (
	"time"

	"controle-horas/backend-go/internal/domain"
)

type Status string

const (
	StatusPending  Status = "PENDING"
	StatusApproved Status = "APPROVED"
	StatusRejected Status = "REJECTED"
)

// Justification is one request for credited minutes on a date.
type Justification struct {
	ID               string
	UserID           string
	UserName         string
	Date             string
	Text             string
	RequestedMinutes int
	ApprovedMinutes  *int
	Status           Status
	DecidedByID      *string
	DecidedAt        *time.Time
	DecisionNote     *string
	CreatedAt        time.Time
}

// Response is the public contract of a justification.
type Response struct {
	ID               string  `json:"id"`
	UserID           string  `json:"userId"`
	UserName         string  `json:"userName"`
	Date             string  `json:"date"`
	Text             string  `json:"text"`
	RequestedMinutes int     `json:"requestedMinutes"`
	ApprovedMinutes  *int    `json:"approvedMinutes"`
	Status           Status  `json:"status"`
	DecidedByID      *string `json:"decidedById"`
	DecidedAt        *string `json:"decidedAt"`
	DecisionNote     *string `json:"decisionNote"`
	CreatedAt        string  `json:"createdAt"`
}

// ToResponse maps a justification to its response.
func ToResponse(item Justification) Response {
	return Response{
		ID: item.ID, UserID: item.UserID, UserName: item.UserName, Date: item.Date, Text: item.Text,
		RequestedMinutes: item.RequestedMinutes, ApprovedMinutes: item.ApprovedMinutes, Status: item.Status,
		DecidedByID: item.DecidedByID, DecidedAt: domain.ISOPtr(item.DecidedAt), DecisionNote: item.DecisionNote,
		CreatedAt: domain.ISO(item.CreatedAt),
	}
}

// ToResponses maps a slice, never returning nil.
func ToResponses(items []Justification) []Response {
	result := make([]Response, 0, len(items))
	for _, item := range items {
		result = append(result, ToResponse(item))
	}
	return result
}
