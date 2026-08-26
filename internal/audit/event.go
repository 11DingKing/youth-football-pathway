package audit

import (
	"encoding/json"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/domain"
)

func Event(principal domain.Principal, action, objectType, requestID string, metadata map[string]any, now time.Time) domain.AuditEvent {
	payload := "{}"
	if len(metadata) != 0 {
		if encoded, err := json.Marshal(metadata); err == nil {
			payload = string(encoded)
		}
	}
	return domain.AuditEvent{
		ActorID:    principal.ID,
		CenterID:   principal.CenterID,
		Action:     action,
		ObjectType: objectType,
		Result:     "success",
		RequestID:  requestID,
		Metadata:   payload,
		CreatedAt:  now,
	}
}
