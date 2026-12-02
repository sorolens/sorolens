package middleware

import (
	"encoding/json"
	"net/http"
)

// Error codes shared with handler/errors.go so middleware rejections use the
// same envelope as handler errors (issue #775).
const (
	codeUnauthorized = "UNAUTHORIZED"
	codeForbidden    = "FORBIDDEN"
)

type errorBody struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
}

type errorEnvelope struct {
	Error errorBody `json:"error"`
}

// writeError writes the documented {"error":{code,message,request_id}}
// envelope. It mirrors handler.writeError; the handler package imports this
// one, so the helper cannot be shared without an import cycle.
func writeError(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	reqID := ""
	if r != nil {
		reqID = GetRequestID(r.Context())
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(errorEnvelope{Error: errorBody{Code: code, Message: message, RequestID: reqID}})
}
