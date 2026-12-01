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
  rust-axum-cmp/ # axum A/B: /page (askama) vs /page_sf (sailfish), same DB
  cmd/hammer/  # the load runner (scenarios A-E)
```

## run

```sh
# generate templ code once (benchlib/todos_templ.go is gitignored):
go install github.com/a-h/templ/cmd/templ@v0.3.1118
templ generate ./benchlib/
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

runtime:

| scenario | stdlib | chi | echo | gin | fiber | axum |
|---|---|---|---|---|---|---|
| A hello (rps) | 126k | 126k | 129k | 128k | 136k | **138k** |
| B SELECT (rps) | 121k | 120k | 121k | 122k | 126k | 110k |
| C INSERT ×20 (ok-rps) | 30k | 29.5k | 30k | 30k | **33k** | 26k |
| C2 INSERT ×5 (ok-rps) | 23.6k | 23.4k | 24k | 24k | **29k** | 23.2k |
| D file 512KB (rps) | 15.5k | 15.8k | 10.3k | 10.2k | **16.8k** | 13.9k |
| D file 512KB (GB/s) | 7.7 | 7.9 | 5.1 | 5.1 | **8.4** | 7.0 |
| E SSR page (rps) | 32.4k | 30.5k | 31.1k | 32.6k | 38.3k | **83.2k** |

concurrency: 50 (A, B, E), 20 (C, D), 5 (C2); err=0 everywhere.

build (cold cache, one framework at a time):

| metric | stdlib | chi | echo | gin | fiber | axum |
|---|---|---|---|---|---|---|
| clean build | 6.6s | 6.0s | 6.3s | 9.1s | 6.3s | 19s |
| binary size | 15MB | 15MB | 15MB | 34MB | 17MB | 3.7MB |

SSR, 100 todos over HTTP (DB query + render + serve, conc=50, Apple M4):

Go serves the page with **templ** (same stack as fondasi), axum with askama
— byte-identical output (27,178 bytes). askama still wins ~2.5x served
(83k vs 30-38k rps): render cost 12 vs 37µs plus lighter HTTP overhead.
Swapping `html/template` for templ lifted Go from ~13k to ~30k+ rps.

Render-only microbench (same 100-item list, no HTTP/DB):

| engine | per render | output |
|---|---|---|
| sailfish 0.11.9 (compiled) | ~1.4µs | 27KB |
| askama 0.12 (compiled) | ~12µs | 27KB |
| templ (partial) | ~37µs | 40KB |
| templ (full page) | ~35µs | 42KB |

Sailfish vs askama on the `/page` shape (100 todos + `if done` + escaping,
`rust-axum-cmp/src/bin/render_bench.rs`): `11.8µs -> 1.38µs` (~8.5x),
byte-identical output (27,178 bytes). Served over HTTP on the same
server/DB (`rust-axum-cmp`, conc=50, 5s x3): `/page` 81-82k rps vs
`/page_sf` 85-89k rps (+5-9%, p50 ~517µs -> ~487µs). The 10µs render
saving is ~2% of a ~500µs request — visible at saturation, but doesn't
change the Go-vs-Rust picture (30-38k vs 81-88k).

Served over HTTP the gap is ~2.5x (askama's lighter render + HTTP stack),
not ~7x — but absolute cost stays small next to DB work. SSR is not a
reason to pick Rust for a SQLite app.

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
