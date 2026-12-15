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
	orders["purchase"] = `{"orderId":"purchase","userId":"u1","totalAmount":2000,"bonusPaid":0,"status":"REFUNDED"}`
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

func TestSystemRejectsPendingOrder(t *testing.T) {
	orderService := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"orderId":"o1","userId":"u1","totalAmount":1000,"bonusPaid":0,"status":"PENDING"}`))
	}))
	defer orderService.Close()
	service := NewService(HTTPOrderClient{BaseURL: orderService.URL})
	api := httptest.NewServer(NewAPI(service))
	defer api.Close()
	response, err := http.Post(api.URL+"/accruals", "application/json", bytes.NewBufferString(`{"operationId":"a1","orderId":"o1"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusConflict || service.Balance("u1") != 0 {
		t.Fatalf("status=%d balance=%d", response.StatusCode, service.Balance("u1"))
	}
}

func TestSystemRejectsRedemptionOverThirtyPercent(t *testing.T) {
	orders := map[string]string{
		"purchase": `{"orderId":"purchase","userId":"u1","totalAmount":10000,"bonusPaid":0,"status":"SUCCESS"}`,
		"payment":  `{"orderId":"payment","userId":"u1","totalAmount":1000,"bonusPaid":0,"status":"SUCCESS"}`,
	}
	orderService := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(orders[r.URL.Path[len("/orders/"):]]))
	}))
	defer orderService.Close()
	service := NewService(HTTPOrderClient{BaseURL: orderService.URL})
	api := httptest.NewServer(NewAPI(service))
	defer api.Close()
	post := func(path, body string) *http.Response {
		response, err := http.Post(api.URL+path, "application/json", bytes.NewBufferString(body))
		if err != nil {
			t.Fatal(err)
		}
		return response
	}
	response := post("/accruals", `{"operationId":"a1","orderId":"purchase"}`)
	response.Body.Close()
	response = post("/redemptions", `{"operationId":"r1","orderId":"payment","amount":301}`)
	defer response.Body.Close()
	if response.StatusCode != http.StatusConflict || service.Balance("u1") != 500 {
		t.Fatalf("status=%d balance=%d", response.StatusCode, service.Balance("u1"))
	}
}

func TestSystemReplaysAccrual(t *testing.T) {
	orderService := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"orderId":"o1","userId":"u1","totalAmount":1000,"bonusPaid":0,"status":"SUCCESS"}`))
	}))
	defer orderService.Close()
	service := NewService(HTTPOrderClient{BaseURL: orderService.URL})
	api := httptest.NewServer(NewAPI(service))
	defer api.Close()
	post := func() string {
		response, err := http.Post(api.URL+"/accruals", "application/json", bytes.NewBufferString(`{"operationId":"a1","orderId":"o1"}`))
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		var body bytes.Buffer
		_, _ = body.ReadFrom(response.Body)
		if response.StatusCode != http.StatusOK {
			t.Fatalf("status=%d", response.StatusCode)
		}
		return body.String()
	}
	_ = post()
	if response := post(); !bytes.Contains([]byte(response), []byte(`"replayed":true`)) || service.Balance("u1") != 50 {
		t.Fatalf("response=%s balance=%d", response, service.Balance("u1"))
	}
}
