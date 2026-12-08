package bonus

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// HTTPOrderClient requests GET {BaseURL}/orders/{orderId} from Order Service.
// Amounts are integral values in the same minimal currency unit used by the API.
type HTTPOrderClient struct {
	BaseURL string
	Client  *http.Client
}

func (c HTTPOrderClient) GetOrder(ctx context.Context, orderID string) (Order, error) {
	if orderID == "" {
		return Order{}, ErrOrderBadResponse
	}
	endpoint := strings.TrimRight(c.BaseURL, "/") + "/orders/" + url.PathEscape(orderID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Order{}, fmt.Errorf("create order request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	client := c.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return Order{}, fmt.Errorf("%w: %v", ErrOrderUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return Order{}, ErrOrderNotFound
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return Order{}, fmt.Errorf("%w: status %d", ErrOrderUnavailable, resp.StatusCode)
	}
	var payload struct {
		ID          *string `json:"orderId"`
		UserID      *string `json:"userId"`
		TotalAmount *int64  `json:"totalAmount"`
		BonusPaid   *int64  `json:"bonusPaid"`
		Status      *string `json:"status"`
	}
	decoder := json.NewDecoder(io.LimitReader(resp.Body, 1<<20))
	if err := decoder.Decode(&payload); err != nil || decoder.Decode(&struct{}{}) != io.EOF {
		return Order{}, ErrOrderBadResponse
	}
	if payload.ID == nil || payload.UserID == nil || payload.TotalAmount == nil || payload.BonusPaid == nil || payload.Status == nil {
		return Order{}, ErrOrderBadResponse
	}
	order := Order{ID: *payload.ID, UserID: *payload.UserID, TotalAmount: *payload.TotalAmount, BonusPaid: *payload.BonusPaid, Status: *payload.Status}
	if order.ID != orderID || !validOrderStatus(order.Status) || validOrder(order) != nil {
		return Order{}, ErrOrderBadResponse
	}
	return order, nil
}

func validOrderStatus(status string) bool {
	switch status {
	case "SUCCESS", "PENDING", "CANCELLED", "REFUNDED":
		return true
	default:
		return false
	}
}
