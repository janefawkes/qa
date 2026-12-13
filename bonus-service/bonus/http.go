package bonus

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

type API struct{ service *Service }

func NewAPI(service *Service) http.Handler {
	api := API{service: service}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /balances/", api.balance)
	mux.HandleFunc("POST /accruals", api.accrue)
	mux.HandleFunc("POST /redemptions", api.redeem)
	mux.HandleFunc("POST /refunds", api.refund)
	return mux
}

type command struct {
	OperationID string `json:"operationId"`
	OrderID     string `json:"orderId"`
	Amount      int64  `json:"amount"`
}

func (a API) balance(w http.ResponseWriter, r *http.Request) {
	userID := strings.TrimPrefix(r.URL.Path, "/balances/")
	if userID == "" || strings.Contains(userID, "/") {
		writeError(w, 400, "INVALID_REQUEST")
		return
	}
	writeJSON(w, 200, map[string]any{"userId": userID, "balance": a.service.Balance(userID)})
}
func (a API) accrue(w http.ResponseWriter, r *http.Request) {
	var cmd command
	if !decode(w, r, &cmd) {
		return
	}
	result, err := a.service.Accrue(r.Context(), cmd.OperationID, cmd.OrderID)
	a.writeResult(w, result, err)
}
func (a API) redeem(w http.ResponseWriter, r *http.Request) {
	var cmd command
	if !decode(w, r, &cmd) {
		return
	}
	result, err := a.service.Redeem(r.Context(), cmd.OperationID, cmd.OrderID, cmd.Amount)
	a.writeResult(w, result, err)
}
func (a API) refund(w http.ResponseWriter, r *http.Request) {
	var cmd command
	if !decode(w, r, &cmd) {
		return
	}
	result, err := a.service.Refund(r.Context(), cmd.OperationID, cmd.OrderID)
	a.writeResult(w, result, err)
}
func (a API) writeResult(w http.ResponseWriter, result Result, err error) {
	if err == nil {
		writeJSON(w, 200, result)
		return
	}
	status, code := 409, "RULE_VIOLATION"
	if errors.Is(err, ErrInvalidOperation) || errors.Is(err, ErrInvalidAmount) {
		status, code = 400, "INVALID_REQUEST"
	}
	if errors.Is(err, ErrOrderNotFound) {
		status, code = 404, "ORDER_NOT_FOUND"
	}
	if errors.Is(err, ErrOrderUnavailable) || errors.Is(err, ErrOrderBadResponse) {
		status, code = 502, "ORDER_SERVICE_ERROR"
	}
	writeError(w, status, code)
}
func decode(w http.ResponseWriter, r *http.Request, dst *command) bool {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil || dst.OperationID == "" || dst.OrderID == "" {
		writeError(w, 400, "INVALID_REQUEST")
		return false
	}
	return true
}
func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}
