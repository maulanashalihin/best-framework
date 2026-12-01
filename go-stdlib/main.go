package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"

	"best-framework/benchlib"
)

func main() {
	db := benchlib.MustDB(benchlib.DBPath("/tmp/bench_stdlib.db"))
	mux := http.NewServeMux()
	mux.HandleFunc("/hello", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("/img", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, benchlib.ImgPath)
	})
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		items, err := benchlib.FetchPageItems(db)
		if err != nil {
			http.Error(w, "busy", 500)
			return
		}
		html, err := benchlib.RenderPage(items)
		if err != nil {
			http.Error(w, "tmpl", 500)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(html))
	})
	mux.HandleFunc("/users/", func(w http.ResponseWriter, r *http.Request) {
		var name string
		id := r.URL.Path[len("/users/"):]
		if err := db.QueryRow(`SELECT name FROM users WHERE id=?`, id).Scan(&name); err != nil {
			http.Error(w, "not found", 404)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"name": name})
	})
	mux.HandleFunc("/users", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "method", 405)
			return
		}
		var body struct{ Name string }
		json.NewDecoder(r.Body).Decode(&body)
		if body.Name == "" {
			body.Name = "anon"
		}
		res, err := db.Exec(`INSERT INTO users(name) VALUES(?)`, body.Name)
		if err != nil {
			http.Error(w, "busy", 500)
			return
		}
		id, _ := res.LastInsertId()
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"id":%d}`, id)
	})
	addr := benchlib.Addr(":18081")
	log.Printf("stdlib listening %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
