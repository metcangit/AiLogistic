package response

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

type envelope struct {
	Data  any        `json:"data"`
	Meta  any        `json:"meta,omitempty"`
	Error *errorBody `json:"error"`
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

func JSON(w http.ResponseWriter, status int, data any) {
	write(w, status, envelope{Data: data})
}

// JSONWithMeta adds paging or other list metadata next to data.
func JSONWithMeta(w http.ResponseWriter, status int, data, meta any) {
	write(w, status, envelope{Data: data, Meta: meta})
}

func Error(w http.ResponseWriter, status int, code, message string) {
	write(w, status, envelope{Error: &errorBody{Code: code, Message: message}})
}

// ErrorWithDetails carries machine-readable details, such as the current status of a refused move.
func ErrorWithDetails(w http.ResponseWriter, status int, code, message string, details any) {
	write(w, status, envelope{Error: &errorBody{Code: code, Message: message, Details: details}})
}

func write(w http.ResponseWriter, status int, body envelope) {
	payload, err := json.Marshal(body)
	if err != nil {
		status = http.StatusInternalServerError
		payload = []byte(`{"data":null,"error":{"code":"INTERNAL_ERROR","message":"Internal server error"}}`)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if _, err := w.Write(append(payload, '\n')); err != nil {
		slog.Debug("could not write JSON response")
	}
}
