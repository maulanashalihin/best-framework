// Package benchlib: shared setup + load generator for all benchmark servers.
package benchlib

import (
	"database/sql"
	"fmt"
	"net/http"
	"os"
	"time"

	_ "modernc.org/sqlite"
)

// ImgPath is the 512KB random file served by the /img endpoint.
const ImgPath = "/tmp/bench_img_512k.bin"

// MustDB opens a fresh SQLite file with production-like pragmas on EVERY
// connection (via DSN _pragma — a pooled Exec loop would only hit random
// connections and cause mass SQLITE_BUSY). Seeds 5000 rows.
func MustDB(path string) *sql.DB {
	os.Remove(path)
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(ON)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		panic(err)
	}
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(25)
	if _, err := db.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT);`); err != nil {
		panic(fmt.Sprintf("create: %v", err))
	}
	tx, _ := db.Begin()
	stmt, _ := tx.Prepare(`INSERT INTO users(name) VALUES(?)`)
	for i := 0; i < 5000; i++ {
		stmt.Exec(fmt.Sprintf("user-%d", i))
	}
	stmt.Close()
	tx.Commit()
	return db
}

// WaitReady polls until the server answers (or panics).
func WaitReady(url string) {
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

// Addr resolves the listen address: PORT env or the given default.
func Addr(def string) string {
	if p := os.Getenv("PORT"); p != "" {
		return ":" + p
	}
	return def
}

// DBPath resolves the sqlite file: arg[1] or the given default.
func DBPath(def string) string {
	if len(os.Args) > 1 {
		return os.Args[1]
	}
	return def
}
