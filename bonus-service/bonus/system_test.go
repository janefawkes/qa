package bonus

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSystemPurchaseRedeemRefundWithHTTPOrderService(t *testing.T) {
	orders := map[string]string{
		"purchase": `{"orderId":"purchase","userId":"u1","totalAmount":2000,"bonusPaid":0,"status":"SUCCESS"}`,
		"payment":  `{"orderId":"payment","userId":"u1","totalAmount":1000,"bonusPaid":0,"status":"SUCCESS"}`,
	}
	orderService := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Path[len("/orders/"):]
		body, ok := orders[id]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	defer orderService.Close()
	service := NewService(HTTPOrderClient{BaseURL: orderService.URL})
	api := httptest.NewServer(NewAPI(service))
	defer api.Close()
	post := func(path, body string) int {
		response, err := http.Post(api.URL+path, "application/json", bytes.NewBufferString(body))
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		return response.StatusCode
	}
	if got := post("/accruals", `{"operationId":"a1","orderId":"purchase"}`); got != http.StatusOK {
		t.Fatalf("accrual = %d", got)
	}
	if got := post("/redemptions", `{"operationId":"r1","orderId":"payment","amount":100}`); got != http.StatusOK {
		t.Fatalf("redeem = %d", got)
	}
	if got := post("/refunds", `{"operationId":"f1","orderId":"purchase"}`); got != http.StatusOK {
		t.Fatalf("refund = %d", got)
	}
	if balance := service.Balance("u1"); balance != -100 {
		t.Fatalf("balance = %d, want -100", balance)
	}
	if _, err := service.Accrue(context.Background(), "a1", "purchase"); err != nil {
		t.Fatal(err)
	}
	if balance := service.Balance("u1"); balance != -100 {
		t.Fatalf("replay changed balance to %d", balance)
	}
}
