package dojah

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
)

// TestDoubleServer is an httptest mock of Dojah's REST API for unit and integration tests ONLY.
type TestDoubleServer struct {
	Server *httptest.Server

	mu         sync.Mutex
	AppID      string
	PrivateKey string
	Mode       string // "approve", "selfie_mismatch", "liveness_fail", "name_mismatch", "timeout_503"
	Calls      int
}

func NewTestDoubleServer(appID, privateKey string) *TestDoubleServer {
	td := &TestDoubleServer{
		AppID:      appID,
		PrivateKey: privateKey,
		Mode:       "approve",
	}
	td.Server = httptest.NewServer(http.HandlerFunc(td.handle))
	return td
}

func (td *TestDoubleServer) Close() {
	td.Server.Close()
}

func (td *TestDoubleServer) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	// Verify exact Dojah auth headers: raw secret key (NO "Bearer ") + AppId.
	auth := r.Header.Get("Authorization")
	if strings.HasPrefix(auth, "Bearer ") || auth != td.PrivateKey || r.Header.Get("AppId") != td.AppID {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "Unauthorized"})
		return
	}

	td.mu.Lock()
	td.Calls++
	mode := td.Mode
	td.mu.Unlock()

	if mode == "timeout_503" {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "Service temporarily unavailable"})
		return
	}

	switch r.URL.Path {
	case "/api/v1/ml/liveness":
		livenessPass := mode != "liveness_fail"
		_ = json.NewEncoder(w).Encode(map[string]any{
			"entity": map[string]any{
				"face": map[string]any{
					"face_detected":      livenessPass,
					"multiface_detected": false,
					"message":            "face detected",
				},
				"liveness": map[string]any{
					"liveness_check":       livenessPass,
					"liveness_probability": 98.0,
				},
			},
		})

	case "/api/v1/kyc/bvn/verify":
		match := mode != "selfie_mismatch"
		first, last := "ADA", "OBI"
		if mode == "name_mismatch" {
			first, last = "DIFFERENT", "PERSON"
		}
		conf := 99.5
		if !match {
			conf = 42.1
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"entity": map[string]any{
				"bvn":        "2*****22222",
				"first_name": first,
				"last_name":  last,
				"selfie_verification": map[string]any{
					"confidence_value": conf,
					"match":            match,
				},
			},
		})

	case "/api/v1/kyc/nin/verify":
		match := mode != "selfie_mismatch"
		first, last := "ADA", "OBI"
		if mode == "name_mismatch" {
			first, last = "DIFFERENT", "PERSON"
		}
		conf := 99.1
		if !match {
			conf = 41.0
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"entity": map[string]any{
				"nin":       "7*****56789",
				"firstname": first,
				"surname":   last,
				"selfie_verification": map[string]any{
					"confidence_value": conf,
					"match":            match,
				},
			},
		})

	default:
		w.WriteHeader(http.StatusNotFound)
	}
}
