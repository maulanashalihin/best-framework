package benchlib

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"sort"
	"sync"
	"time"
)

type Result struct {
	Name     string
	Endpoint string
	RPS      float64
	P50      time.Duration
	P99      time.Duration
	Errors   int
}

func (r Result) PrintMB(mbPerReq float64) {
	fmt.Printf("%-7s %8.0f rps  %8.0f MB/s  p50=%-8s p99=%-8s err=%d\n", r.Name, r.RPS, r.RPS*mbPerReq, r.P50, r.P99, r.Errors)
}

func (r Result) Print() {
	fmt.Printf("%-7s %8.0f rps  p50=%-8s p99=%-8s err=%d\n", r.Name, r.RPS, r.P50, r.P99, r.Errors)
}

// Hammer hammers url for dur with conc workers. URLs containing %d get a
// random id 1..5000 (avoids cache effects on /users/:id).
func Hammer(name, url, method string, body []byte, conc int, dur time.Duration) Result {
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
	return Result{Name: name, Endpoint: method + " " + url, RPS: float64(total) / dur.Seconds(), P50: p(0.5), P99: p(0.99), Errors: errs}
}

// HammerWrite is hammer specialized for POST /users, reporting ok-rps.
func HammerWrite(url string, conc int, dur time.Duration) (okRPS float64, p50, p99 time.Duration, ok, errs int) {
	client := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: conc, MaxConnsPerHost: conc}}
	body := []byte(`{"name":"bench"}`)
	var mu sync.Mutex
	lats := []time.Duration{}
	stop := time.Now().Add(dur)
	var wg sync.WaitGroup
	for i := 0; i < conc; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for time.Now().Before(stop) {
				req, _ := http.NewRequest("POST", url, bytes.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				s := time.Now()
				resp, err := client.Do(req)
				lat := time.Since(s)
				if err != nil {
					mu.Lock()
					errs++
					mu.Unlock()
					continue
				}
				io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
				mu.Lock()
				if resp.StatusCode >= 500 {
					errs++
				} else {
					ok++
					lats = append(lats, lat)
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	sort.Slice(lats, func(i, j int) bool { return lats[i] < lats[j] })
	p := func(q float64) time.Duration {
		if len(lats) == 0 {
			return 0
		}
		return lats[int(float64(len(lats))*q)]
	}
	return float64(ok) / dur.Seconds(), p(0.5), p(0.99), ok, errs
}
