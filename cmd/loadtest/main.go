// loadtest fires many requests at the API at once and reports speed, status codes and latency.
package main

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"sort"
	"sync"
	"time"
)

func main() {
	url := flag.String("url", "http://localhost:8080/ping", "target URL")
	n := flag.Int("n", 10000, "total requests")
	c := flag.Int("c", 50, "concurrent workers (goroutines)")
	keys := flag.Int("keys", 1, "spread requests across this many different API keys (clients)")
	flag.Parse()

	client := &http.Client{
		Timeout:   5 * time.Second,
		Transport: &http.Transport{MaxIdleConnsPerHost: *c}, // reuse connections instead of opening new ones
	}

	jobs := make(chan int) // a queue of request numbers; workers take from it

	var mu sync.Mutex // protects the results below (many workers write to them)
	codes := map[int]int{}
	latencies := make([]time.Duration, 0, *n)
	errs := 0

	var wg sync.WaitGroup
	start := time.Now()

	// Start c workers. Each one keeps taking jobs until the queue is closed.
	for w := 0; w < *c; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				req, _ := http.NewRequest("GET", *url, nil)
				req.Header.Set("X-API-Key", fmt.Sprintf("load-%d", i%*keys))

				t := time.Now()
				resp, err := client.Do(req)
				d := time.Since(t)

				if err == nil {
					io.Copy(io.Discard, resp.Body) // read the body fully so the connection can be reused
					resp.Body.Close()
				}

				mu.Lock()
				if err != nil {
					errs++
				} else {
					codes[resp.StatusCode]++
					latencies = append(latencies, d)
				}
				mu.Unlock()
			}
		}()
	}

	for i := 0; i < *n; i++ {
		jobs <- i
	}
	close(jobs) // tells the workers there's nothing left
	wg.Wait()
	elapsed := time.Since(start)

	sort.Slice(latencies, func(a, b int) bool { return latencies[a] < latencies[b] })
	pct := func(p float64) time.Duration {
		if len(latencies) == 0 {
			return 0
		}
		return latencies[int(float64(len(latencies)-1)*p)]
	}

	fmt.Printf("%d requests, %d workers, %d client keys in %v\n", *n, *c, *keys, elapsed.Round(time.Millisecond))
	fmt.Printf("throughput: %.0f requests/sec\n", float64(*n)/elapsed.Seconds())
	fmt.Printf("status codes: %v   errors: %d\n", codes, errs)
	fmt.Printf("latency  p50: %v   p95: %v   p99: %v\n",
		pct(0.50).Round(time.Microsecond), pct(0.95).Round(time.Microsecond), pct(0.99).Round(time.Microsecond))
}
