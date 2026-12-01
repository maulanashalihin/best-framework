package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-chi/chi/v5"
	"github.com/gofiber/fiber/v2"
	"github.com/labstack/echo/v4"
	_ "modernc.org/sqlite"
)

const imgPath = "/tmp/bench_img_512k.bin"

func mustDB(path string) *sql.DB {
	os.Remove(path)
	// Pragmas via DSN so EVERY pooled connection gets them (a plain
	// Exec loop would only hit whichever conn the pool hands out).
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(ON)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		panic(err)
	}
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(25)
	// Realistic web-app pragmas (CREATE still needs one Exec; the
	// connection pragmas above already came from the DSN).
	if _, err := db.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT);`); err != nil {
		panic(fmt.Sprintf("create: %v", err))
	}
	// seed 5000 rows
	tx, _ := db.Begin()
	stmt, _ := tx.Prepare(`INSERT INTO users(name) VALUES(?)`)
	for i := 0; i < 5000; i++ {
		stmt.Exec(fmt.Sprintf("user-%d", i))
	}
	stmt.Close()
	tx.Commit()
	return db
}

func jsonOK(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"status":"ok"}`))
}

// ---------- stdlib ----------
func startStdlib(addr, dbPath string) {
	db := mustDB(dbPath)
	mux := http.NewServeMux()
	mux.HandleFunc("/hello", func(w http.ResponseWriter, r *http.Request) {
		jsonOK(w)
	})
	mux.HandleFunc("/users/", func(w http.ResponseWriter, r *http.Request) {
		var name string
		// path /users/123
		id := r.URL.Path[len("/users/"):]
		err := db.QueryRow(`SELECT name FROM users WHERE id=?`, id).Scan(&name)
		if err != nil {
			http.Error(w, "not found", 404)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"name": name})
	})
	mux.HandleFunc("/img", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, imgPath)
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
	s := &http.Server{Addr: addr, Handler: mux}
	go s.ListenAndServe()
}

// ---------- chi ----------
func startChi(addr, dbPath string) {
	db := mustDB(dbPath)
	r := chi.NewRouter()
	r.Get("/hello", func(w http.ResponseWriter, req *http.Request) { jsonOK(w) })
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
	r.Get("/img", func(w http.ResponseWriter, req *http.Request) { http.ServeFile(w, req, imgPath) })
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
	go http.ListenAndServe(addr, r)
}

// ---------- echo ----------
func startEcho(addr, dbPath string) {
	db := mustDB(dbPath)
	e := echo.New()
	e.HideBanner = true
	e.GET("/hello", func(c echo.Context) error {
		return c.JSONBlob(200, []byte(`{"status":"ok"}`))
	})
	e.GET("/img", func(c echo.Context) error { return c.File(imgPath) })
	e.GET("/users/:id", func(c echo.Context) error {
		var name string
		if err := db.QueryRow(`SELECT name FROM users WHERE id=?`, c.Param("id")).Scan(&name); err != nil {
			return c.String(404, "not found")
		}
		return c.JSON(200, map[string]string{"name": name})
	})
	e.POST("/users", func(c echo.Context) error {
		var body struct{ Name string }
		c.Bind(&body)
		if body.Name == "" {
			body.Name = "anon"
		}
		res, err := db.Exec(`INSERT INTO users(name) VALUES(?)`, body.Name)
		if err != nil {
			return c.String(500, "busy")
		}
		id, _ := res.LastInsertId()
		return c.JSON(200, map[string]int64{"id": id})
	})
	go e.Start(addr)
}

// ---------- gin ----------
func startGin(addr, dbPath string) {
	gin.SetMode(gin.ReleaseMode)
	db := mustDB(dbPath)
	r := gin.New()
	r.GET("/hello", func(c *gin.Context) { c.Data(200, "application/json", []byte(`{"status":"ok"}`)) })
	r.GET("/img", func(c *gin.Context) { c.File(imgPath) })
	r.GET("/users/:id", func(c *gin.Context) {
		var name string
		if err := db.QueryRow(`SELECT name FROM users WHERE id=?`, c.Param("id")).Scan(&name); err != nil {
			c.String(404, "not found")
			return
		}
		c.JSON(200, gin.H{"name": name})
	})
	r.POST("/users", func(c *gin.Context) {
		var body struct{ Name string }
		c.ShouldBindJSON(&body)
		if body.Name == "" {
			body.Name = "anon"
		}
		res, err := db.Exec(`INSERT INTO users(name) VALUES(?)`, body.Name)
		if err != nil {
			c.String(500, "busy")
			return
		}
		id, _ := res.LastInsertId()
		c.JSON(200, gin.H{"id": id})
	})
	go http.ListenAndServe(addr, r)
}

// ---------- fiber (fasthttp) ----------
func startFiber(addr, dbPath string) {
	db := mustDB(dbPath)
	app := fiber.New(fiber.Config{DisableStartupMessage: true})
	app.Get("/hello", func(c *fiber.Ctx) error {
		return c.SendString(`{"status":"ok"}`)
	})
	app.Get("/img", func(c *fiber.Ctx) error { return c.SendFile(imgPath) })
	app.Get("/users/:id", func(c *fiber.Ctx) error {
		var name string
		if err := db.QueryRow(`SELECT name FROM users WHERE id=?`, c.Params("id")).Scan(&name); err != nil {
			return c.Status(404).SendString("not found")
		}
		return c.JSON(fiber.Map{"name": name})
	})
	app.Post("/users", func(c *fiber.Ctx) error {
		var body struct{ Name string }
		c.BodyParser(&body)
		if body.Name == "" {
			body.Name = "anon"
		}
		res, err := db.Exec(`INSERT INTO users(name) VALUES(?)`, body.Name)
		if err != nil {
			return c.Status(500).SendString("busy")
		}
		id, _ := res.LastInsertId()
		return c.JSON(fiber.Map{"id": id})
	})
	go app.Listen(addr)
}

func waitReady(url string) {
	for i := 0; i < 50; i++ {
		resp, err := http.Get(url)
		if err == nil {
			resp.Body.Close()
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	panic("not ready: " + url)
}
