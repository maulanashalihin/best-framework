# best-framework

Benchmark jujur framework web untuk **aplikasi SQLite nyata**: Go
(stdlib, chi, echo, gin, fiber) vs Rust (axum + rusqlite).

Bukan hello-world sintetis — tiap server: SQLite file (WAL, busy_timeout,
pool 25), seed 5000 rows, endpoint identik (`/hello`, `GET /users/:id`,
`POST /users`, file statis 512KB, render SSR 100 todos).

Hasil lengkap: [RESULTS.md](RESULTS.md).

## run

```sh
go run .                              # hanya Go (port 18081-18085)
# + Rust axum:
(cd rust-axum && cargo build --release)
./rust-axum/target/release/bench-axum &
AXUM_PORT=18086 go run .
```

## kesimpulan singkat

- HTTP mentah: axum tercepat, tapi semua >120k rps — tidak relevan.
- SQLite read/write: Go menang semua (chi +5% read, +20-30% write).
- SSR 100 todos: askama ~12µs, templ ~37µs — noise vs DB 0.1-1ms.
- File 512KB: semua 10-16k rps (loopback jenuh); di VPS yang penting
  header cache + sendfile, bukan framework.
