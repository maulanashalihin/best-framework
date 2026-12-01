# best-framework

Honest web-framework benchmarks for **realistic SQLite apps**: Go
(stdlib, chi, echo, gin, fiber) vs Rust (axum + rusqlite).

Not synthetic hello-worlds — every server uses a SQLite file (WAL,
`busy_timeout=5000`, pool of 25), 5000 seeded rows, and identical endpoints:
`/hello`, `GET /users/:id`, `POST /users`, a 512KB static file, and an
SSR page of 100 todos.

```
best-framework/
  benchlib/    # shared DB setup, load generator, SSR page render
  go-stdlib/ go-chi/ go-echo/ go-gin/ go-fiber/  # one folder per framework
  rust-axum/   # axum + rusqlite (r2d2 pool), askama SSR at /page
  cmd/hammer/  # the load runner (scenarios A-E)
```

## run

```sh
# terminal 1-6 (or &): one server per port
go run ./go-stdlib &  # :18081
go run ./go-chi &     # :18082
go run ./go-echo &    # :18083
go run ./go-gin &     # :18084
go run ./go-fiber &   # :18085
(cd rust-axum && cargo build --release) && ./rust-axum/target/release/bench-axum &
# hammer everything (A hello, B select, C/C2 insert, D static file, E SSR page):
AXUM_PORT=18086 go run ./cmd/hammer
```

Ports are overridable (`STDLIB_PORT`, `CHI_PORT`, `ECHO_PORT`, `GIN_PORT`,
`FIBER_PORT`, `AXUM_PORT`). Omit `AXUM_PORT` for Go-only.

## results (Mac localhost, 5s per scenario)

| scenario | stdlib | chi | echo | gin | fiber | axum |
|---|---|---|---|---|---|---|
| A hello (rps) | 126k | 126k | 129k | 128k | 136k | **138k** |
| B SELECT (rps) | 121k | 120k | 121k | 122k | 126k | 110k |
| C INSERT conc=20 (ok-rps, err=0) | 30k | 29.5k | 30k | 30k | **33k** | 26k |
| C2 INSERT conc=5 (ok-rps, err=0) | 23.6k | 23.4k | 24k | 24k | **29k** | 23.2k |
| D 512KB file (rps / GB/s) | 15.5k / 7.7 | 15.8k / 7.9 | 10.3k / 5.1 | 10.2k / 5.1 | **16.8k / 8.4** | 13.9k / 7.0 |
| E SSR page 100 todos (rps) | 12.7k | 12.8k | 12.1k | 12.2k | 13.8k | **87.6k** |

SSR, 100 todos over HTTP (DB query + render + serve, conc=50, Apple M4):

Go serves the page with `html/template`, axum with askama — byte-identical
output (27,178 bytes). askama wins ~7x here: `html/template` reflects per
node, askama writes straight-line code.

Render-only microbench (same 100-item list, no HTTP/DB):

| engine | per render | output |
|---|---|---|
| askama 0.12 (compiled) | ~12µs | 33KB |
| templ (partial) | ~37µs | 40KB |
| templ (full page) | ~35µs | 42KB |

fondasi uses templ, not `html/template` — served templ would land between
the two (render cost 37µs vs 12µs is noise next to 0.1–1ms of DB work).
SSR is not a reason to pick Rust.

## conclusion

- Raw HTTP: axum is fastest (+4–15%), but everything does >120k rps —
  irrelevant for real apps (DB + auth + JSON dominate).
- SQLite read/write: Go wins across the board. Framework + driver
  efficiency matter more than language here.
- SSR: askama renders ~3x faster than templ, but 12 vs 37µs for 100 items
  is noise next to 0.1–1ms of DB work. templ's Go-native components win
  on ergonomics.
- Static files: all saturate loopback (7–8GB/s). On a real VPS everything
  saturates a 1Gbps NIC long before CPU — what matters is cache headers
  (`immutable`) + `sendfile`, not the framework.
- Lesson learned the hard way: SQLite pragmas must be set per connection
  (DSN `_pragma`). A pooled `Exec` loop only hits random connections and
  causes mass `SQLITE_BUSY`. See `benchlib/db.go`.
