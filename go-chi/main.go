package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"

	"best-framework/benchlib"
)

func main() {
	db := benchlib.MustDB(benchlib.DBPath("/tmp/bench_chi.db"))
	r := chi.NewRouter()
	r.Get("/hello", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok"}`))
	})
	r.Get("/img", func(w http.ResponseWriter, req *http.Request) { http.ServeFile(w, req, benchlib.ImgPath) })
	r.Get("/page", func(w http.ResponseWriter, req *http.Request) {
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
	r.Get("/users/{id}", func(w http.ResponseWriter, req *http.Request) {
		id := chi.URLParam(req, "id")
		var name string
		if err := db.QueryRow(`SELECT name FROM users WHERE id=?`, id).Scan(&name); err != nil {
			http.Error(w, "not found", 404)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"name": name})
	})
	r.Post("/users", func(w http.ResponseWriter, req *http.Request) {
		var body struct{ Name string }
		json.NewDecoder(req.Body).Decode(&body)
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
	addr := benchlib.Addr(":18082")
	log.Printf("chi listening %s", addr)
	log.Fatal(http.ListenAndServe(addr, r))
}
