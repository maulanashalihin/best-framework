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

func hammerWrite(url string, conc int, dur time.Duration) (float64, time.Duration, time.Duration, int, int) {
	client := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: conc, MaxConnsPerHost: conc}}
	body := []byte(`{"name":"bench"}`)
	var mu sync.Mutex
	lats := []time.Duration{}
	ok, errs := 0, 0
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

func runWriteCompare() {
	fmt.Println("\n=== Skenario C2: POST /users conc=5 (kontensi rendah, realistis) ===")
	servers := []struct{ name, port string }{{"stdlib", "18081"}, {"chi", "18082"}, {"echo", "18083"}, {"gin", "18084"}, {"fiber", "18085"}}
	if port := os.Getenv("AXUM_PORT"); port != "" {
		servers = append(servers, struct{ name, port string }{"axum", port})
	}
	for _, n := range servers {
		rps, p50, p99, ok, errs := hammerWrite("http://127.0.0.1:"+n.port+"/users", 5, 5*time.Second)
		fmt.Printf("%-7s %8.0f ok-rps  p50=%-8s p99=%-8s ok=%d err=%d\n", n.name, rps, p50, p99, ok, errs)
	}
}
