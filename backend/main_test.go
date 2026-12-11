package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"familyflix/internal/db"
)

func TestDetectNetworkInfo(t *testing.T) {
	info := detectNetworkInfo(3000)
	if info.Port != 3000 {
		t.Fatal("expected port 3000")
	}
	if len(info.URLs) == 0 {
		t.Fatal("expected at least one URL")
	}
}

func TestDeviceTrackerCountsUniqueActiveClients(t *testing.T) {
	tracker := newDeviceTracker()
	handler := tracker.middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	for _, remoteAddr := range []string{"192.168.8.10:4567", "192.168.8.10:4568", "192.168.8.11:4567"} {
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.RemoteAddr = remoteAddr
		handler.ServeHTTP(httptest.NewRecorder(), request)
	}

	if got := tracker.count(time.Now()); got != 2 {
		t.Fatalf("expected 2 active devices, got %d", got)
	}

	tracker.mu.Lock()
	tracker.lastSeen["192.168.8.12"] = time.Now().Add(-activeDeviceWindow - time.Second)
	tracker.mu.Unlock()
	if got := tracker.count(time.Now()); got != 2 {
		t.Fatalf("expected expired device to be excluded, got %d active devices", got)
	}
}

func TestRequestClientIPUsesForwardedAddressFromLoopbackProxy(t *testing.T) {
	request, _ := http.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "127.0.0.1:4567"
	request.Header.Set("X-Forwarded-For", "203.0.113.20, 192.168.8.173")

	if got := requestClientIP(request); got != "192.168.8.173" {
		t.Fatalf("expected forwarded client IP, got %q", got)
	}
}

func TestDBSeedAdmin(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	store, err := initDBForTest(dir)
	if err != nil {
		t.Fatalf("init db: %v", err)
	}
	defer store.Close()
	user, err := store.GetUserByUsername("admin")
	if err != nil {
		t.Fatalf("admin user missing: %v", err)
	}
	if user.Role != "admin" {
		t.Fatalf("expected admin role, got %s", user.Role)
	}
}

func TestLivenessHandler(t *testing.T) {
	recorder := httptest.NewRecorder()
	livenessHandler(recorder, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}
	var response healthStatus
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode health response: %v", err)
	}
	if response.Status != "ok" || len(response.Checks) != 0 {
		t.Fatalf("unexpected liveness response: %+v", response)
	}
}

func TestFrontendHandlerServesAssetsAndFallsBackToAppRoutes(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("app shell"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assets", "app.js"), []byte("asset"), 0o600); err != nil {
		t.Fatal(err)
	}
	handler := frontendHandler(dir)

	tests := []struct {
		path       string
		statusCode int
		body       string
	}{
		{path: "/", statusCode: http.StatusOK, body: "app shell"},
		{path: "/watch/1", statusCode: http.StatusOK, body: "app shell"},
		{path: "/assets/app.js", statusCode: http.StatusOK, body: "asset"},
		{path: "/assets/missing.js", statusCode: http.StatusNotFound},
	}
	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, test.path, nil))
			if recorder.Code != test.statusCode {
				t.Fatalf("status = %d, want %d", recorder.Code, test.statusCode)
			}
			if test.body != "" && recorder.Body.String() != test.body {
				t.Fatalf("body = %q, want %q", recorder.Body.String(), test.body)
			}
		})
	}
}

func TestReadinessHandlerChecksDatabaseAndStorage(t *testing.T) {
	dir := t.TempDir()
	store, err := initDBForTest(filepath.Join(dir, "data"))
	if err != nil {
		t.Fatalf("init db: %v", err)
	}
	defer store.Close()

	storageDir := filepath.Join(dir, "movies")
	if err := os.Mkdir(storageDir, 0o755); err != nil {
		t.Fatalf("create storage directory: %v", err)
	}
	handler := readinessHandler(store, storageDir)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}
	var response healthStatus
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode readiness response: %v", err)
	}
	if response.Status != "ok" || response.Checks["database"] != "ok" || response.Checks["storage"] != "ok" {
		t.Fatalf("unexpected readiness response: %+v", response)
	}

	if err := os.Remove(storageDir); err != nil {
		t.Fatalf("remove storage directory: %v", err)
	}
	if err := os.WriteFile(storageDir, []byte("not a directory"), 0o600); err != nil {
		t.Fatalf("replace storage directory with file: %v", err)
	}
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected status %d when storage is unavailable, got %d", http.StatusServiceUnavailable, recorder.Code)
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode unavailable readiness response: %v", err)
	}
	if response.Status != "unavailable" || response.Checks["database"] != "ok" || response.Checks["storage"] != "unavailable" {
		t.Fatalf("unexpected unavailable readiness response: %+v", response)
	}
}

func TestReadinessHandlerReportsUnavailableDatabase(t *testing.T) {
	dir := t.TempDir()
	store, err := initDBForTest(filepath.Join(dir, "data"))
	if err != nil {
		t.Fatalf("init db: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close db: %v", err)
	}

	storageDir := filepath.Join(dir, "movies")
	if err := os.Mkdir(storageDir, 0o755); err != nil {
		t.Fatalf("create storage directory: %v", err)
	}
	recorder := httptest.NewRecorder()
	handler := readinessHandler(store, storageDir)
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/readyz", nil))

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected status %d when database is unavailable, got %d", http.StatusServiceUnavailable, recorder.Code)
	}
	var response healthStatus
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode readiness response: %v", err)
	}
	if response.Status != "unavailable" || response.Checks["database"] != "unavailable" || response.Checks["storage"] != "ok" {
		t.Fatalf("unexpected unavailable readiness response: %+v", response)
	}
}

func initDBForTest(dir string) (*db.DB, error) {
	return db.New(dir)
}
