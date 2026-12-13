package bonus

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

var (
	ErrInvalidOperation = errors.New("operationId must not be empty")
	ErrInvalidAmount    = errors.New("amount must be positive")
	ErrOrderNotSuccess  = errors.New("order is not successful")
	ErrBonusLimit       = errors.New("bonus payment exceeds 30% of order total")
	ErrInsufficient     = errors.New("insufficient bonus balance")
	ErrNoAccrual        = errors.New("no accrual exists for order")
	ErrAlreadyRefunded  = errors.New("accrual for order is already refunded")
	ErrOrderNotRefunded = errors.New("order is not refunded")
	ErrAccrualExists    = errors.New("accrual for order already exists")
	ErrOrderNotFound    = errors.New("order not found")
	ErrOrderUnavailable = errors.New("order service unavailable")
	ErrOrderBadResponse = errors.New("invalid response from order service")
)

type Order struct {
	ID          string
	UserID      string
	TotalAmount int64
	BonusPaid   int64
	Status      string
}

type OrderClient interface {
	GetOrder(ctx context.Context, orderID string) (Order, error)
}

type Result struct {
	OperationID string `json:"operationId"`
	Amount      int64  `json:"amount"`
	Balance     int64  `json:"balance"`
	Replayed    bool   `json:"replayed"`
}
type operation struct{ result Result }
type accrual struct {
	userID   string
	amount   int64
	refunded bool
}

// Service keeps balances and processed operations in one mutex-protected store.
// A production implementation can replace this storage with a database transaction.
type Service struct {
	orders     OrderClient
	mu         sync.Mutex
	balances   map[string]int64
	debts      map[string]int64
	operations map[string]operation
	accruals   map[string]*accrual
}

func NewService(orders OrderClient) *Service {
	return &Service{orders: orders, balances: make(map[string]int64), debts: make(map[string]int64), operations: make(map[string]operation), accruals: make(map[string]*accrual)}
}
func (s *Service) Balance(userID string) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.balances[userID]
}

func (s *Service) Accrue(ctx context.Context, operationID, orderID string) (Result, error) {
	if operationID == "" {
		return Result{}, ErrInvalidOperation
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if result, ok := s.replay(operationID); ok {
		return result, nil
	}
	order, err := s.orders.GetOrder(ctx, orderID)
	if err != nil {
		return Result{}, err
	}
	if err := validOrder(order); err != nil {
		return Result{}, err
	}
	if order.Status != "SUCCESS" {
		return Result{}, ErrOrderNotSuccess
	}
	if _, exists := s.accruals[order.ID]; exists {
		return Result{}, ErrAccrualExists
	}
	amount := (order.TotalAmount - order.BonusPaid) * 5 / 100
	credited := s.applyDebt(order.UserID, amount)
	result := s.save(operationID, credited, s.balances[order.UserID])
	s.accruals[order.ID] = &accrual{userID: order.UserID, amount: amount}
	return result, nil
}

func (s *Service) Redeem(ctx context.Context, operationID, orderID string, amount int64) (Result, error) {
	if operationID == "" {
		return Result{}, ErrInvalidOperation
	}
	if amount <= 0 {
		return Result{}, ErrInvalidAmount
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if result, ok := s.replay(operationID); ok {
		return result, nil
	}
	order, err := s.orders.GetOrder(ctx, orderID)
	if err != nil {
		return Result{}, err
	}
	if err := validOrder(order); err != nil {
		return Result{}, err
	}
	if order.Status != "SUCCESS" {
		return Result{}, ErrOrderNotSuccess
	}
	if amount+order.BonusPaid > order.TotalAmount*30/100 {
		return Result{}, ErrBonusLimit
	}
	if amount > s.balances[order.UserID] {
		return Result{}, ErrInsufficient
	}
	s.balances[order.UserID] -= amount
	return s.save(operationID, amount, s.balances[order.UserID]), nil
}

func (s *Service) Refund(ctx context.Context, operationID, orderID string) (Result, error) {
	if operationID == "" {
		return Result{}, ErrInvalidOperation
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if result, ok := s.replay(operationID); ok {
		return result, nil
	}
	order, err := s.orders.GetOrder(ctx, orderID)
	if err != nil {
		return Result{}, err
	}
	if err := validOrder(order); err != nil {
		return Result{}, err
	}
	if order.Status != "REFUNDED" {
		return Result{}, ErrOrderNotRefunded
	}
	entry, ok := s.accruals[orderID]
	if !ok {
		return Result{}, ErrNoAccrual
	}
	if entry.refunded {
		return Result{}, ErrAlreadyRefunded
	}
	if s.balances[entry.userID] >= entry.amount {
		s.balances[entry.userID] -= entry.amount
	} else {
		s.debts[entry.userID] += entry.amount - s.balances[entry.userID]
		s.balances[entry.userID] = 0
	}
	entry.refunded = true
	return s.save(operationID, entry.amount, s.balances[entry.userID]), nil
}

// applyDebt offsets any bonus debt created when a returned order's bonuses
// have already been spent. It returns the amount that actually reaches balance.
func (s *Service) applyDebt(userID string, amount int64) int64 {
	if s.debts[userID] >= amount {
		s.debts[userID] -= amount
		return 0
	}
	amount -= s.debts[userID]
	s.debts[userID] = 0
	s.balances[userID] += amount
	return amount
}

func validOrder(order Order) error {
	if order.ID == "" || order.UserID == "" || order.TotalAmount < 0 || order.BonusPaid < 0 || order.BonusPaid > order.TotalAmount {
		return fmt.Errorf("invalid order from Order Service")
	}
	return nil
}
func (s *Service) replay(operationID string) (Result, bool) {
	op, ok := s.operations[operationID]
	if !ok {
		return Result{}, false
	}
	result := op.result
	result.Replayed = true
	return result, true
}
func (s *Service) save(operationID string, amount, balance int64) Result {
	result := Result{OperationID: operationID, Amount: amount, Balance: balance}
	s.operations[operationID] = operation{result: result}
	return result
}
