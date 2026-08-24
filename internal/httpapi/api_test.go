package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/auth"
	"github.com/11DingKing/youth-football-pathway/internal/clock"
	"github.com/11DingKing/youth-football-pathway/internal/httpapi"
	"github.com/11DingKing/youth-football-pathway/internal/service"
	"github.com/11DingKing/youth-football-pathway/internal/storage/sqlite"
)

type httpEnvironment struct {
	server *httptest.Server
	store  *sqlite.Store
	client *http.Client
}

type apiErrorResponse struct {
	Error struct {
		Code      string `json:"code"`
		Message   string `json:"message"`
		RequestID string `json:"request_id"`
	} `json:"error"`
}

func newHTTPEnvironment(t *testing.T) *httpEnvironment {
	t.Helper()
	ctx := context.Background()
	store, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "http.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	manual := clock.NewManual(time.Date(2026, 8, 24, 9, 0, 0, 0, time.UTC))
	authService := auth.New(store, manual, time.Hour)
	if _, err := authService.Bootstrap(ctx, "Center", "Haidian", "Asia/Shanghai",
		"director@example.test", "correct-password"); err != nil {
		store.Close()
		t.Fatalf("bootstrap: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	api := httpapi.New(store, authService, service.NewIdentityService(store, manual),
		service.NewAthleteService(store, manual), service.NewTrainingService(store, manual),
		service.NewCompetitionService(store, manual), service.NewDisciplineService(store, manual),
		service.NewAuditService(store), logger)
	server := httptest.NewServer(api.Handler())
	environment := &httpEnvironment{server: server, store: store, client: server.Client()}
	t.Cleanup(func() {
		server.Close()
		_ = store.Close()
	})
	return environment
}

func (e *httpEnvironment) request(t *testing.T, method, path, token, requestID string, body any) (*http.Response, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request: %v", err)
		}
		reader = bytes.NewReader(encoded)
	}
	request, err := http.NewRequest(method, e.server.URL+path, reader)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	if requestID != "" {
		request.Header.Set("X-Request-ID", requestID)
	}
	response, err := e.client.Do(request)
	if err != nil {
		t.Fatalf("perform request: %v", err)
	}
	defer response.Body.Close()
	payload, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return response, payload
}

func (e *httpEnvironment) login(t *testing.T, email, password string) string {
	t.Helper()
	response, payload := e.request(t, http.MethodPost, "/v1/login", "", "login-request", map[string]string{
		"email": email, "password": password,
	})
	if response.StatusCode != http.StatusOK {
		t.Fatalf("login status = %d body=%s", response.StatusCode, payload)
	}
	var result struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(payload, &result); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	if result.Token == "" {
		t.Fatal("empty login token")
	}
	return result.Token
}

func TestHealthReadinessAndRequestID(t *testing.T) {
	env := newHTTPEnvironment(t)
	for _, path := range []string{"/healthz", "/readyz"} {
		response, payload := env.request(t, http.MethodGet, path, "", "external-request-id", nil)
		if response.StatusCode != http.StatusOK {
			t.Fatalf("%s status = %d body=%s", path, response.StatusCode, payload)
		}
		if got := response.Header.Get("X-Request-ID"); got != "external-request-id" {
			t.Errorf("%s request id = %q", path, got)
		}
	}
}

func TestProtectedEndpointRequiresSession(t *testing.T) {
	env := newHTTPEnvironment(t)
	tests := []struct {
		name  string
		token string
	}{
		{"missing", ""},
		{"unknown", "unknown-token"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response, payload := env.request(t, http.MethodGet, "/v1/athletes", test.token, "auth-failure", nil)
			if response.StatusCode != http.StatusUnauthorized {
				t.Fatalf("status = %d body=%s", response.StatusCode, payload)
			}
			var decoded apiErrorResponse
			if err := json.Unmarshal(payload, &decoded); err != nil {
				t.Fatalf("decode error: %v", err)
			}
			if decoded.Error.Code != "unauthorized" || decoded.Error.RequestID != "auth-failure" {
				t.Fatalf("error response = %#v", decoded)
			}
		})
	}
}

func TestDirectorCreatesRolesAndCoachCannotCreateUsers(t *testing.T) {
	env := newHTTPEnvironment(t)
	directorToken := env.login(t, "director@example.test", "correct-password")
	response, payload := env.request(t, http.MethodPost, "/v1/users", directorToken, "create-coach", map[string]any{
		"email": "coach@example.test", "display_name": "Coach", "role": "coach", "password": "coach-password",
	})
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("create coach status = %d body=%s", response.StatusCode, payload)
	}
	var created map[string]any
	if err := json.Unmarshal(payload, &created); err != nil {
		t.Fatalf("decode created user: %v", err)
	}
	if created["role"] != "coach" {
		t.Fatalf("created role = %#v", created["role"])
	}
	if _, exists := created["password_hash"]; exists {
		t.Fatal("password hash leaked")
	}
	coachToken := env.login(t, "coach@example.test", "coach-password")
	response, payload = env.request(t, http.MethodPost, "/v1/users", coachToken, "coach-create-user", map[string]any{
		"email": "other@example.test", "display_name": "Other", "role": "coach", "password": "other-password",
	})
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("coach create status = %d body=%s", response.StatusCode, payload)
	}
}

func TestLogoutRevokesBearerToken(t *testing.T) {
	env := newHTTPEnvironment(t)
	token := env.login(t, "director@example.test", "correct-password")
	response, payload := env.request(t, http.MethodPost, "/v1/logout", token, "logout-request", map[string]any{})
	if response.StatusCode != http.StatusOK {
		t.Fatalf("logout status = %d body=%s", response.StatusCode, payload)
	}
	response, payload = env.request(t, http.MethodGet, "/v1/audit-events", token, "after-logout", nil)
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked token status = %d body=%s", response.StatusCode, payload)
	}
}

func TestAthleteHTTPWorkflowAndPagination(t *testing.T) {
	env := newHTTPEnvironment(t)
	token := env.login(t, "director@example.test", "correct-password")
	birthDate := time.Date(2012, 3, 10, 0, 0, 0, 0, time.UTC)
	response, payload := env.request(t, http.MethodPost, "/v1/athletes", token, "create-athlete", map[string]any{
		"registration_no": "bj-http-001", "full_name": "HTTP Athlete", "birth_date": birthDate,
		"school_name": "HTTP School", "guardian_name": "Guardian", "term": "2026-autumn", "attendance_percent": 91,
	})
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("create athlete status = %d body=%s", response.StatusCode, payload)
	}
	var athlete struct {
		ID             int64  `json:"id"`
		RegistrationNo string `json:"registration_no"`
		Version        int64  `json:"version"`
	}
	if err := json.Unmarshal(payload, &athlete); err != nil {
		t.Fatalf("decode athlete: %v", err)
	}
	if athlete.ID == 0 || athlete.RegistrationNo != "BJ-HTTP-001" || athlete.Version != 1 {
		t.Fatalf("athlete = %#v", athlete)
	}
	response, payload = env.request(t, http.MethodGet, "/v1/athletes?search=HTTP&limit=5&offset=0", token, "list-athletes", nil)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("list athletes status = %d body=%s", response.StatusCode, payload)
	}
	var page struct {
		Total int               `json:"total"`
		Items []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(payload, &page); err != nil {
		t.Fatalf("decode page: %v", err)
	}
	if page.Total != 1 || len(page.Items) != 1 {
		t.Fatalf("page = %#v", page)
	}
	response, payload = env.request(t, http.MethodGet, "/v1/athletes/not-a-number", token, "invalid-path", nil)
	if response.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("invalid path status = %d body=%s", response.StatusCode, payload)
	}
}

func TestJSONContractRejectsUnknownAndTrailingFields(t *testing.T) {
	env := newHTTPEnvironment(t)
	token := env.login(t, "director@example.test", "correct-password")
	request, err := http.NewRequest(http.MethodPost, env.server.URL+"/v1/users",
		bytes.NewBufferString(`{"email":"user@example.test","display_name":"User","role":"coach","password":"user-password","unexpected":true}`))
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	response, err := env.client.Do(request)
	if err != nil {
		t.Fatalf("perform request: %v", err)
	}
	payload, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	if response.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("unknown field status = %d body=%s", response.StatusCode, payload)
	}
	request, err = http.NewRequest(http.MethodPost, env.server.URL+"/v1/login",
		bytes.NewBufferString(`{"email":"director@example.test","password":"correct-password"}{}`))
	if err != nil {
		t.Fatalf("create trailing request: %v", err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err = env.client.Do(request)
	if err != nil {
		t.Fatalf("perform trailing request: %v", err)
	}
	payload, err = io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		t.Fatalf("read trailing response: %v", err)
	}
	if response.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("trailing data status = %d body=%s", response.StatusCode, payload)
	}
}

func TestLoginFailureDoesNotExposeCredentialDetails(t *testing.T) {
	env := newHTTPEnvironment(t)
	response, payload := env.request(t, http.MethodPost, "/v1/login", "", "bad-login", map[string]string{
		"email": "director@example.test", "password": "wrong-password",
	})
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("bad login status = %d body=%s", response.StatusCode, payload)
	}
	var decoded apiErrorResponse
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("decode login error: %v", err)
	}
	if decoded.Error.Code != "unauthorized" || decoded.Error.Message == "wrong-password" {
		t.Fatalf("login error = %#v", decoded)
	}
}
