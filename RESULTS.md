# Benchmark: Go frameworks vs Rust axum (SQLite app)

Mac localhost, 5 detik per skenario. Payload kecil, DB SQLite file per server
(WAL, busy_timeout 5000, synchronous NORMAL, pool 25).

PENTING: pragma harus per-koneksi (DSN `_pragma`, bukan Exec loop — Exec loop
cuma kena koneksi acak dari pool dan bikin error BUSY massal).

## 2026-12-01 (harness fixed, axum = axum 0.8 + rusqlite r2d2 pool 25)

| skenario | stdlib | chi | echo | gin | fiber | axum |
|---|---|---|---|---|---|---|
| A hello (rps) | 124k | 122k* | 122k | 121k | 135k | **140k** |
| B SELECT (rps) | 122k | 122k | 120k | 124k | 124k | 116k |
| C INSERT conc=20 (ok-rps) | 25k | 27k | 27k | 24.5k | **28k** | 21.8k |
| C2 INSERT conc=5 (ok-rps) | 16k | 20k | 22.5k | 22.5k | **24k** | 14.8k |

\* chi A 122k vs run sebelumnya 125-127k = noise antar-run ~5%.

## D: file statis 512KB (conc=20, `ServeFile` vs axum baca-disk)

| | stdlib | chi | echo | gin | fiber | axum |
|---|---|---|---|---|---|---|
| rps | 15.7k | 15.9k | 10.4k | 10.4k | **16.6k** | 13.8k |
| GB/s | 7.9 | 7.9 | 5.2 | 5.2 | 8.3 | 6.9 |

Catatan: 8GB/s = loopback jenuh, bukan limit framework. Di VPS nyata
(1Gbps = 125MB/s) semua framework jenuh NIC jauh sebelum CPU — yang
penting header cache (`immutable`) + `sendfile`, bukan pilihan framework.
Go `ServeFile`/fiber `SendFile` pakai sendfile; axum di sini baca-disk
manual per request (tower-http `ServeDir` setara).

## SSR: templ (Go) vs askama (Rust)

Render daftar 100 todos (li + strike + 2 tombol), Apple M4:

| engine | waktu/render | output | throughput |
|---|---|---|---|
| askama 0.12 (compiled, type-safe) | ~12µs | ~33KB | ~2.7GB/s |
| templ (partial `TodoList`) | ~37µs | ~40KB* | ~1.1GB/s |
| templ (halaman penuh + layout) | ~35µs | ~42KB | ~1.2GB/s |

\* templ mempertahankan whitespace template, jadi byte sedikit lebih besar.

Interpretasi: askama ~3x lebih cepat render mentah — tapi absolutnya kecil
(12 vs 37µs untuk 100 item). Dalam request nyata (DB 0.1-1ms + network),
selisih ini noise. templ menang di DX Go-native (komponen = fungsi Go,
type-safe sama seperti askama). SSR bukan alasan pindah Rust.

## Kesimpulan

- HTTP mentah: axum tercepat (+4% dari fiber, +15% dari chi) — tapi semua
  >120k rps, tidak relevan untuk app nyata (DB/auth/JSON yang dominan).
- SQLite read/write: Go menang semua. chi +5% read, +20-30% write vs axum.
  Penyebab utama di sisi axum: query lewat spawn_blocking + pool checkout
  (sqlx async tidak bisa build di Mac ini karena dylib proc-macro rusak,
  jadi pakai rusqlite blocking).
- Antar Go: fiber tercepat, chi dalam ~5-10%. fondasi tetap chi (ergonomi).
- Satu file SQLite = single-writer lock: semua write ~sama orde, framework
  bukan faktor.
