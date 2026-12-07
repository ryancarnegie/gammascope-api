package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/ryancarnegie/gammascope-api/limiter"
)

func main() {
	port := flag.String("port", "8080", "port to listen on")
	store := flag.String("store", "redis", "where buckets live: redis or memory")
	redisAddr := flag.String("redis", "localhost:6379", "Redis address")
	flag.Parse()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /ping", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "pong from :%s at %s\n", *port, time.Now().Format("15:04:05.000"))
	})

	var handler http.Handler
	if *store == "memory" {
		handler = limiter.NewClientLimiter(5, 1).Middleware(mux)
	} else {
		rdb := redis.NewClient(&redis.Options{Addr: *redisAddr})
		if err := rdb.Ping(context.Background()).Err(); err != nil {
			log.Fatalf("can't reach Redis at %s: %v", *redisAddr, err)
		}
		handler = limiter.NewRedisLimiter(rdb, 5, 1).Middleware(mux)
	}

	log.Printf("listening on http://localhost:%s (store: %s)", *port, *store)
	log.Fatal(http.ListenAndServe(":"+*port, handler))
}
