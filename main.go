package main

import (
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/ryancarnegie/gammascope-api/limiter"
)

func main() {
	lim := limiter.NewClientLimiter(5, 1) // burst of 5, then 1 request per second

	mux := http.NewServeMux()
	mux.HandleFunc("GET /ping", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "pong %s\n", time.Now().Format("15:04:05.000"))
	})

	log.Println("listening on http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", lim.Middleware(mux)))
}