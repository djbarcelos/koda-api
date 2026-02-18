package main

import (
	"log"
	"net/http"
)

func main() {
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("Payment Service B"))
	})

	log.Println("Payment service on :9002")
	log.Fatal(http.ListenAndServe(":9002", nil))
}
