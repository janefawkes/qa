package bonus

import (
	"context"
	"errors"
	"testing"
)

type fakeOrders map[string]Order

func (f fakeOrders) GetOrder(_ context.Context, id string) (Order, error) {
	order, ok := f[id]
	if !ok {
		return Order{}, ErrOrderNotFound
	}
	return order, nil
}

func TestAccrualUsesCashPartAndRoundsDown(t *testing.T) {
	s := NewService(fakeOrders{"o1": {ID: "o1", UserID: "u1", TotalAmount: 1999, BonusPaid: 1000, Status: "SUCCESS"}})
	result, err := s.Accrue(context.Background(), "a1", "o1")
	if err != nil {
		t.Fatal(err)
	}
	if result.Amount != 49 || result.Balance != 49 {
		t.Fatalf("got %+v, want amount and balance 49", result)
	}
}

func TestAccrualIsIdempotent(t *testing.T) {
	s := NewService(fakeOrders{"o1": {ID: "o1", UserID: "u1", TotalAmount: 1000, Status: "SUCCESS"}})
	first, err := s.Accrue(context.Background(), "a1", "o1")
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Accrue(context.Background(), "a1", "o1")
	if err != nil {
		t.Fatal(err)
	}
	if first.Balance != 50 || !second.Replayed || s.Balance("u1") != 50 {
		t.Fatalf("unexpected results: %+v %+v", first, second)
	}
}

func TestRedeemChecksLimitAndBalance(t *testing.T) {
	orders := fakeOrders{
		"purchase": {ID: "purchase", UserID: "u1", TotalAmount: 2000, Status: "SUCCESS"},
		"pay":      {ID: "pay", UserID: "u1", TotalAmount: 1000, Status: "SUCCESS"},
	}
	s := NewService(orders)
	if _, err := s.Accrue(context.Background(), "a1", "purchase"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Redeem(context.Background(), "r0", "pay", 0); !errors.Is(err, ErrInvalidAmount) {
		t.Fatalf("got %v", err)
	}
	if _, err := s.Redeem(context.Background(), "r1", "pay", 301); !errors.Is(err, ErrBonusLimit) {
		t.Fatalf("got %v", err)
	}
	if _, err := s.Redeem(context.Background(), "r2", "pay", 101); !errors.Is(err, ErrInsufficient) {
		t.Fatalf("got %v", err)
	}
	result, err := s.Redeem(context.Background(), "r3", "pay", 100)
	if err != nil {
		t.Fatal(err)
	}
	if result.Balance != 0 {
		t.Fatalf("got balance %d", result.Balance)
	}
}

func TestRefundCancelsAccrualOnlyOnce(t *testing.T) {
	orders := fakeOrders{"o1": {ID: "o1", UserID: "u1", TotalAmount: 1000, Status: "SUCCESS"}}
	s := NewService(orders)
	if _, err := s.Accrue(context.Background(), "a1", "o1"); err != nil {
		t.Fatal(err)
	}
	orders["o1"] = Order{ID: "o1", UserID: "u1", TotalAmount: 1000, Status: "REFUNDED"}
	if _, err := s.Refund(context.Background(), "f1", "o1"); err != nil {
		t.Fatal(err)
	}
	if s.Balance("u1") != 0 {
		t.Fatal("refund did not cancel balance")
	}
	if _, err := s.Refund(context.Background(), "f2", "o1"); !errors.Is(err, ErrAlreadyRefunded) {
		t.Fatalf("got %v", err)
	}
}

func TestRefundMakesSpentBonusesVisibleAsNegativeBalance(t *testing.T) {
	orders := fakeOrders{
		"purchase": {ID: "purchase", UserID: "u1", TotalAmount: 2000, Status: "SUCCESS"},
		"pay":      {ID: "pay", UserID: "u1", TotalAmount: 1000, Status: "SUCCESS"},
		"next":     {ID: "next", UserID: "u1", TotalAmount: 1000, Status: "SUCCESS"},
	}
	s := NewService(orders)
	if _, err := s.Accrue(context.Background(), "a1", "purchase"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Redeem(context.Background(), "r1", "pay", 100); err != nil {
		t.Fatal(err)
	}
	orders["purchase"] = Order{ID: "purchase", UserID: "u1", TotalAmount: 2000, Status: "REFUNDED"}
	if _, err := s.Refund(context.Background(), "f1", "purchase"); err != nil {
		t.Fatal(err)
	}
	if got := s.Balance("u1"); got != -100 {
		t.Fatalf("balance = %d, want -100", got)
	}
	if result, err := s.Accrue(context.Background(), "a2", "next"); err != nil || result.Amount != 50 || s.Balance("u1") != -50 {
		t.Fatalf("result=%+v err=%v balance=%d", result, err, s.Balance("u1"))
	}
}

func TestRefundRequiresRefundedOrder(t *testing.T) {
	s := NewService(fakeOrders{"o1": {ID: "o1", UserID: "u1", TotalAmount: 1000, Status: "SUCCESS"}})
	if _, err := s.Accrue(context.Background(), "a1", "o1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Refund(context.Background(), "f1", "o1"); !errors.Is(err, ErrOrderNotRefunded) {
		t.Fatalf("got %v", err)
	}
	if s.Balance("u1") != 50 {
		t.Fatal("failed refund changed balance")
	}
}

func TestAccrualCannotBeRepeatedForOrderWithNewOperationID(t *testing.T) {
	s := NewService(fakeOrders{"o1": {ID: "o1", UserID: "u1", TotalAmount: 1000, Status: "SUCCESS"}})
	if _, err := s.Accrue(context.Background(), "a1", "o1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Accrue(context.Background(), "a2", "o1"); !errors.Is(err, ErrAccrualExists) {
		t.Fatalf("got %v", err)
	}
	if s.Balance("u1") != 50 {
		t.Fatal("duplicate accrual changed balance")
	}
}

func TestRedeemCountsExistingBonusPaymentTowardLimit(t *testing.T) {
	orders := fakeOrders{
		"purchase": {ID: "purchase", UserID: "u1", TotalAmount: 4000, Status: "SUCCESS"},
		"pay":      {ID: "pay", UserID: "u1", TotalAmount: 1000, BonusPaid: 200, Status: "SUCCESS"},
	}
	s := NewService(orders)
	if _, err := s.Accrue(context.Background(), "a1", "purchase"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Redeem(context.Background(), "r1", "pay", 101); !errors.Is(err, ErrBonusLimit) {
		t.Fatalf("got %v", err)
	}
}

func TestRejectedAccrualDoesNotChangeBalance(t *testing.T) {
	s := NewService(fakeOrders{"o1": {ID: "o1", UserID: "u1", TotalAmount: 1000, Status: "PENDING"}})
	if _, err := s.Accrue(context.Background(), "a1", "o1"); !errors.Is(err, ErrOrderNotSuccess) {
		t.Fatalf("got %v", err)
	}
	if s.Balance("u1") != 0 {
		t.Fatal("rejected accrual changed balance")
	}
}

func TestRedeemIsIdempotent(t *testing.T) {
	s := NewService(fakeOrders{
		"purchase": {ID: "purchase", UserID: "u1", TotalAmount: 2000, Status: "SUCCESS"},
		"pay":      {ID: "pay", UserID: "u1", TotalAmount: 1000, Status: "SUCCESS"},
	})
	if _, err := s.Accrue(context.Background(), "a1", "purchase"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Redeem(context.Background(), "r1", "pay", 100); err != nil {
		t.Fatal(err)
	}
	result, err := s.Redeem(context.Background(), "r1", "pay", 100)
	if err != nil || !result.Replayed || s.Balance("u1") != 0 {
		t.Fatalf("result=%+v err=%v balance=%d", result, err, s.Balance("u1"))
	}
}
