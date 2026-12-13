package main

import (
	"log"
	"net/http"
	"os"

	"bonus-service/bonus"
)

func main() {
	baseURL := os.Getenv("ORDER_SERVICE_URL")
	if baseURL == "" {
		log.Fatal("ORDER_SERVICE_URL must be set")
	}
	address := os.Getenv("LISTEN_ADDR")
	if address == "" {
		address = ":8080"
	}
	service := bonus.NewService(bonus.HTTPOrderClient{BaseURL: baseURL})
	log.Printf("bonus service listens on %s", address)
	log.Fatal(http.ListenAndServe(address, bonus.NewAPI(service)))
}
