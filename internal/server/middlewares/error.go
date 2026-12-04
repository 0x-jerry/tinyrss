package middlewares

import (
	"encoding/json"
	"log"
	"net/http"
)

type jsonError struct {
	Error string `json:"error"`
	Code  string `json:"code,omitempty"`
}

// writeJSONError writes {"error": msg, "code": code} as JSON, mirroring the
// server's error shape so middleware-generated errors match handler ones.
func writeJSONError(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(jsonError{Error: msg, Code: code}); err != nil {
		log.Printf("encode middleware error response: %v", err)
	}
}
