package httpapi_test

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestLogoutRevokesTokenAfterRepeatedProtectedAccess(t *testing.T) {
	env := newHTTPEnvironment(t)
	token := env.login(t, "director@example.test", "correct-password")

	for _, requestID := range []string{"warm-session-1", "warm-session-2"} {
		response, payload := env.request(t, http.MethodGet, "/v1/audit-events", token, requestID, nil)
		if response.StatusCode != http.StatusOK {
			t.Fatalf("protected access %s status = %d body=%s", requestID, response.StatusCode, payload)
		}
	}

	response, payload := env.request(t, http.MethodPost, "/v1/logout", token, "revoke-hot-session", map[string]any{})
	if response.StatusCode != http.StatusOK {
		t.Fatalf("logout status = %d body=%s", response.StatusCode, payload)
	}

	response, payload = env.request(t, http.MethodGet, "/v1/audit-events", token, "reuse-revoked-session", nil)
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked token retained protected access: status = %d body=%s", response.StatusCode, payload)
	}
	var decoded apiErrorResponse
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("decode unauthorized response: %v", err)
	}
	if decoded.Error.Code != "unauthorized" || decoded.Error.RequestID != "reuse-revoked-session" {
		t.Fatalf("revoked token error response = %#v", decoded.Error)
	}
}
