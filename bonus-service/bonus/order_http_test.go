package bonus

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHTTPOrderClientContractRequestAndResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s", r.Method)
		}
		if r.URL.EscapedPath() != "/orders/o%2F1" {
			t.Errorf("path = %q", r.URL.EscapedPath())
		}
		if r.Header.Get("Accept") != "application/json" {
			t.Errorf("accept = %q", r.Header.Get("Accept"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"orderId":"o/1","userId":"u1","totalAmount":1000,"bonusPaid":200,"status":"SUCCESS","ignored":"allowed"}`))
	}))
	defer server.Close()
	order, err := (HTTPOrderClient{BaseURL: server.URL}).GetOrder(context.Background(), "o/1")
	if err != nil {
		t.Fatal(err)
	}
	if order.UserID != "u1" || order.TotalAmount != 1000 || order.BonusPaid != 200 {
		t.Fatalf("unexpected order: %+v", order)
	}
}

func TestHTTPOrderClientRejectsBadContract(t *testing.T) {
	cases := []string{
		`{"orderId":"o1","userId":"u1","totalAmount":1000,"bonusPaid":0}`,
		`{"orderId":"other","userId":"u1","totalAmount":1000,"bonusPaid":0,"status":"SUCCESS"}`,
		`{"orderId":"o1","userId":"u1","totalAmount":-1,"bonusPaid":0,"status":"SUCCESS"}`,
		`{"orderId":"o1","userId":"u1","totalAmount":1000,"bonusPaid":0,"status":"UNKNOWN"}`,
		`not json`,
	}
	for _, body := range cases {
		t.Run(body, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }))
			defer server.Close()
			_, err := (HTTPOrderClient{BaseURL: server.URL}).GetOrder(context.Background(), "o1")
			if !errors.Is(err, ErrOrderBadResponse) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestHTTPOrderClientMapsProviderErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) }))
	defer server.Close()
	_, err := (HTTPOrderClient{BaseURL: server.URL}).GetOrder(context.Background(), "o1")
	if !errors.Is(err, ErrOrderNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestHTTPOrderClientMapsUnavailableProvider(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	defer server.Close()
	_, err := (HTTPOrderClient{BaseURL: server.URL}).GetOrder(context.Background(), "o1")
	if !errors.Is(err, ErrOrderUnavailable) {
		t.Fatalf("got %v", err)
	}
}
