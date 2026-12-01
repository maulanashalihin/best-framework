package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"sync"
	"time"
)

type result struct {
	name     string
	endpoint string
	rps      float64
	p50      time.Duration
	p99      time.Duration
	errors   int
}

func hammer(name, url, method string, body []byte, conc int, dur time.Duration) result {
	client := &http.Client{Transport: &http.Transport{
		MaxIdleConnsPerHost: conc,
		MaxConnsPerHost:     conc,
		DisableKeepAlives:   false,
	}}
	var mu sync.Mutex
	lats := make([]time.Duration, 0, 20000)
	errs := 0
	total := 0
	stop := time.Now().Add(dur)
	var wg sync.WaitGroup
	for i := 0; i < conc; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			for time.Now().Before(stop) {
				var req *http.Request
				if method == "POST" {
					req, _ = http.NewRequest("POST", url, bytes.NewReader(body))
					req.Header.Set("Content-Type", "application/json")
				} else if bytes.Contains([]byte(url), []byte("%d")) {
					// vary id to avoid cache: /users/<1..5000>
					id := int(time.Now().UnixNano()%5000) + 1
					if id < 0 {
						id = -id
					}
					id = id%5000 + 1
					req, _ = http.NewRequest("GET", fmt.Sprintf(url, id), nil)
				} else {
					req, _ = http.NewRequest("GET", url, nil)
				}
				start := time.Now()
				resp, err := client.Do(req)
				lat := time.Since(start)
				if err != nil {
					mu.Lock()
					errs++
					mu.Unlock()
					continue
				}
				io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
				if resp.StatusCode >= 500 {
					mu.Lock()
					errs++
					mu.Unlock()
					continue
				}
				mu.Lock()
				lats = append(lats, lat)
				total++
				mu.Unlock()
			}
		}(i)
	}
	wg.Wait()
	sort.Slice(lats, func(i, j int) bool { return lats[i] < lats[j] })
	p := func(q float64) time.Duration {
		if len(lats) == 0 {
			return 0
		}
		return lats[int(float64(len(lats))*q)]
	}
	return result{name: name, endpoint: method + " " + url, rps: float64(total) / dur.Seconds(), p50: p(0.5), p99: p(0.99), errors: errs}
}

func main() {
	startStdlib(":18081", "/tmp/bench_stdlib.db")
	startChi(":18082", "/tmp/bench_chi.db")
	startEcho(":18083", "/tmp/bench_echo.db")
	startGin(":18084", "/tmp/bench_gin.db")
	startFiber(":18085", "/tmp/bench_fiber.db")

	waitReady("http://127.0.0.1:18081/hello")
	waitReady("http://127.0.0.1:18082/hello")
	waitReady("http://127.0.0.1:18083/hello")
	waitReady("http://127.0.0.1:18084/hello")
	waitReady("http://127.0.0.1:18085/hello")
	fmt.Println("all servers ready")
	time.Sleep(500 * time.Millisecond)

	ports := map[string]string{
		"stdlib": "18081",
		"chi":    "18082",
		"echo":   "18083",
		"gin":    "18084",
		"fiber":  "18085",
	}
	order := []string{"stdlib", "chi", "echo", "gin", "fiber"}
	if port := os.Getenv("AXUM_PORT"); port != "" {
		// server eksternal (rust-axum): jangan start, langsung tembak
		waitReady("http://127.0.0.1:" + port + "/hello")
		ports["axum"] = port
		order = append(order, "axum")
	}

	fmt.Println("\n=== Skenario A: GET /hello (tanpa DB, murni overhead HTTP) conc=50 dur=5s ===")
	var resA []result
	for _, n := range order {
		r := hammer(n, "http://127.0.0.1:"+ports[n]+"/hello", "GET", nil, 50, 5*time.Second)
		resA = append(resA, r)
		fmt.Printf("%-7s %8.0f rps  p50=%-8s p99=%-8s err=%d\n", r.name, r.rps, r.p50, r.p99, r.errors)
	}

	fmt.Println("\n=== Skenario B: GET /users/:id (SQLite SELECT) conc=50 dur=5s ===")
	var resB []result
	for _, n := range order {
		r := hammer(n, "http://127.0.0.1:"+ports[n]+"/users/%d", "GET", nil, 50, 5*time.Second)
		resB = append(resB, r)
		fmt.Printf("%-7s %8.0f rps  p50=%-8s p99=%-8s err=%d\n", r.name, r.rps, r.p50, r.p99, r.errors)
	}

	fmt.Println("\n=== Skenario C: POST /users (SQLite INSERT, single-writer) conc=20 dur=5s ===")
	var resC []result
	postBody := []byte(`{"name":"bench"}`)
	for _, n := range order {
		r := hammer(n, "http://127.0.0.1:"+ports[n]+"/users", "POST", postBody, 20, 5*time.Second)
		resC = append(resC, r)
		fmt.Printf("%-7s %8.0f rps  p50=%-8s p99=%-8s err=%d\n", r.name, r.rps, r.p50, r.p99, r.errors)
	}
	runWriteCompare()

	fmt.Println("\n=== Skenario D: GET /img (512KB static file) conc=20 dur=5s ===")
	for _, n := range order {
		r := hammer(n, "http://127.0.0.1:"+ports[n]+"/img", "GET", nil, 20, 5*time.Second)
		fmt.Printf("%-7s %8.0f rps  %8.0f MB/s  p50=%-8s p99=%-8s err=%d\n", r.name, r.rps, r.rps*0.5, r.p50, r.p99, r.errors)
	}
	fmt.Println("\nDONE")
}
