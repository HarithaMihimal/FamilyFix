package main

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"familyflix/internal/db"
	"familyflix/internal/storage"
)

type healthStatus struct {
	Status string            `json:"status"`
	Checks map[string]string `json:"checks,omitempty"`
}

func livenessHandler(w http.ResponseWriter, _ *http.Request) {
	writeHealthStatus(w, http.StatusOK, healthStatus{Status: "ok"})
}

func readinessHandler(database *db.DB, storageDir string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		checks := map[string]string{
			"database": "ok",
			"storage":  "ok",
		}
		statusCode := http.StatusOK

		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := database.PingContext(ctx); err != nil {
			checks["database"] = "unavailable"
			statusCode = http.StatusServiceUnavailable
		}
		if err := storage.CheckWritableDir(storageDir); err != nil {
			checks["storage"] = "unavailable"
			statusCode = http.StatusServiceUnavailable
		}

		status := "ok"
		if statusCode != http.StatusOK {
			status = "unavailable"
		}
		writeHealthStatus(w, statusCode, healthStatus{Status: status, Checks: checks})
	}
}

func writeHealthStatus(w http.ResponseWriter, statusCode int, status healthStatus) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(status)
}
