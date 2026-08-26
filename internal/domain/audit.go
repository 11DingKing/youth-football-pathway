package domain

import "time"

type AuditEvent struct {
	ID         int64     `json:"id"`
	ActorID    int64     `json:"actor_id"`
	CenterID   int64     `json:"center_id"`
	Action     string    `json:"action"`
	ObjectType string    `json:"object_type"`
	ObjectID   int64     `json:"object_id"`
	Result     string    `json:"result"`
	RequestID  string    `json:"request_id"`
	Metadata   string    `json:"metadata"`
	CreatedAt  time.Time `json:"created_at"`
}

type OutboxStatus string

const (
	OutboxPending   OutboxStatus = "pending"
	OutboxLeased    OutboxStatus = "leased"
	OutboxDelivered OutboxStatus = "delivered"
	OutboxDead      OutboxStatus = "dead"
)

type OutboxJob struct {
	ID          int64        `json:"id"`
	Kind        string       `json:"kind"`
	Payload     string       `json:"payload"`
	Status      OutboxStatus `json:"status"`
	Attempts    int          `json:"attempts"`
	AvailableAt time.Time    `json:"available_at"`
	LeaseUntil  *time.Time   `json:"lease_until,omitempty"`
	LastError   string       `json:"last_error"`
	CreatedAt   time.Time    `json:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at"`
}

type OutboxDeliveryResult struct {
	Job         OutboxJob
	Err         error
	CompletedAt time.Time
}
