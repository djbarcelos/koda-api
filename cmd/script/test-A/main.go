package main

import (
	"log"
	"net/http"
)

func main() {
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		
		w.Write([]byte("Payment Service A"))
	})

	log.Println("Payment service on :9001")
	log.Fatal(http.ListenAndServe(":9001", nil))
}
