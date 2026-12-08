# Bonus Service

Реализация варианта 4 для ПР6: сервис хранит бонусный баланс, начисляет 5% от денежной части успешного заказа, списывает бонусы с лимитом 30% цены и отменяет начисление при возврате. Хранилище намеренно in-memory: постоянная БД в задании не требуется.

## Запуск тестов

```bash
go test ./...
```

## HTTP API

- `GET /balances/{userId}`
- `POST /accruals` — `{"operationId":"a1","orderId":"o1"}`
- `POST /redemptions` — `{"operationId":"r1","orderId":"o2","amount":100}`
- `POST /refunds` — `{"operationId":"f1","orderId":"o1"}`

`HTTPOrderClient` запрашивает `GET /orders/{orderId}` с `Accept: application/json`. Ожидаемый JSON содержит `orderId`, `userId`, `totalAmount`, `bonusPaid` и `status`; денежные значения — неотрицательные целые числа.

Тесты разделены на unit (`service_test.go`), API (`http_test.go`), contract для Order Service (`order_http_test.go`) и system (`system_test.go`).
