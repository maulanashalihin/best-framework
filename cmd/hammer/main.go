// Command hammer: load-test all benchmark servers (they must already run,
// each on its own port — start every go-*/rust-axum binary first).
package main

import (
	"fmt"
	"os"
	"time"

	"best-framework/benchlib"
)

func envPort(key, def string) string {
	if p := os.Getenv(key); p != "" {
		return p
	}
	return def
}

func main() {
	ports := map[string]string{
		"stdlib": envPort("STDLIB_PORT", "18081"),
		"chi":    envPort("CHI_PORT", "18082"),
		"echo":   envPort("ECHO_PORT", "18083"),
		"gin":    envPort("GIN_PORT", "18084"),
		"fiber":  envPort("FIBER_PORT", "18085"),
	}
	order := []string{"stdlib", "chi", "echo", "gin", "fiber"}
	if port := os.Getenv("AXUM_PORT"); port != "" {
		ports["axum"] = port
		order = append(order, "axum")
	}
	for _, n := range order {
		benchlib.WaitReady("http://127.0.0.1:" + ports[n] + "/hello")
	}
	fmt.Println("all servers ready")
	time.Sleep(500 * time.Millisecond)

	fmt.Println("\n=== Skenario A: GET /hello (tanpa DB, murni overhead HTTP) conc=50 dur=5s ===")
	for _, n := range order {
		benchlib.Hammer(n, "http://127.0.0.1:"+ports[n]+"/hello", "GET", nil, 50, 5*time.Second).Print()
	}

	fmt.Println("\n=== Skenario B: GET /users/:id (SQLite SELECT) conc=50 dur=5s ===")
	for _, n := range order {
		benchlib.Hammer(n, "http://127.0.0.1:"+ports[n]+"/users/%d", "GET", nil, 50, 5*time.Second).Print()
	}

	fmt.Println("\n=== Skenario C: POST /users (SQLite INSERT, single-writer) conc=20 dur=5s ===")
	postBody := []byte(`{"name":"bench"}`)
	for _, n := range order {
		benchlib.Hammer(n, "http://127.0.0.1:"+ports[n]+"/users", "POST", postBody, 20, 5*time.Second).Print()
	}

	fmt.Println("\n=== Skenario C2: POST /users conc=5 (kontensi rendah, realistis) ===")
	for _, n := range order {
		rps, p50, p99, ok, errs := benchlib.HammerWrite("http://127.0.0.1:"+ports[n]+"/users", 5, 5*time.Second)
		fmt.Printf("%-7s %8.0f ok-rps  p50=%-8s p99=%-8s ok=%d err=%d\n", n, rps, p50, p99, ok, errs)
	}

	fmt.Println("\n=== Skenario D: GET /img (512KB static file) conc=20 dur=5s ===")
	for _, n := range order {
		benchlib.Hammer(n, "http://127.0.0.1:"+ports[n]+"/img", "GET", nil, 20, 5*time.Second).PrintMB(0.5)
	}

	fmt.Println("\n=== Skenario E: GET /page (SSR 100 todos: DB + render HTML) conc=50 dur=5s ===")
	for _, n := range order {
		benchlib.Hammer(n, "http://127.0.0.1:"+ports[n]+"/page", "GET", nil, 50, 5*time.Second).Print()
	}
	fmt.Println("\nDONE")
}
