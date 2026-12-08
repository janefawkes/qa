package bonus

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPIAccrualAndBalance(t *testing.T) {
	s := NewService(fakeOrders{"o1": {ID: "o1", UserID: "u1", TotalAmount: 1000, Status: "SUCCESS"}})
	h := NewAPI(s)
	request := httptest.NewRequest(http.MethodPost, "/accruals", strings.NewReader(`{"operationId":"a1","orderId":"o1"}`))
	response := httptest.NewRecorder()
	h.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("got %d: %s", response.Code, response.Body.String())
	}
	request = httptest.NewRequest(http.MethodGet, "/balances/u1", nil)
	response = httptest.NewRecorder()
	h.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"balance":50`) {
		t.Fatalf("got %d: %s", response.Code, response.Body.String())
	}
}

func TestAPIRejectsInvalidRequest(t *testing.T) {
	h := NewAPI(NewService(fakeOrders{}))
	request := httptest.NewRequest(http.MethodPost, "/redemptions", strings.NewReader(`{"operationId":"r1","orderId":"o1","amount":0}`))
	response := httptest.NewRecorder()
	h.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "INVALID_REQUEST") {
		t.Fatalf("got %d: %s", response.Code, response.Body.String())
	}
}

func TestAPIMapsMissingOrderToNotFound(t *testing.T) {
	h := NewAPI(NewService(fakeOrders{}))
	request := httptest.NewRequest(http.MethodPost, "/accruals", strings.NewReader(`{"operationId":"a1","orderId":"missing"}`))
	response := httptest.NewRecorder()
	h.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound || !strings.Contains(response.Body.String(), "ORDER_NOT_FOUND") {
		t.Fatalf("got %d: %s", response.Code, response.Body.String())
	}
}
