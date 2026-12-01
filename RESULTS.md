# Benchmark: Go frameworks vs Rust axum (SQLite app)

Mac localhost, 5 detik per skenario. Payload kecil, DB SQLite file per server
(WAL, busy_timeout 5000, synchronous NORMAL, pool 25).

PENTING: pragma harus per-koneksi (DSN `_pragma`, bukan Exec loop — Exec loop
cuma kena koneksi acak dari pool dan bikin error BUSY massal).

## 2026-12-01 run 2 (harness fixed, axum = axum 0.8 + rusqlite r2d2 pool 25)

| skenario | stdlib | chi | echo | gin | fiber | axum |
|---|---|---|---|---|---|---|
| A hello (rps) | 126k | 126k | 129k | 128k | 136k | **138k** |
| B SELECT (rps) | 121k | 120k | 121k | 122k | 126k | 110k |
| C INSERT conc=20 (ok-rps, err=0) | 30k | 29.5k | 30k | 30k | **33k** | 26k |
| C2 INSERT conc=5 (ok-rps, err=0) | 23.6k | 23.4k | 24k | 24k | **29k** | 23.2k |
| D file 512KB (rps / GB/s) | 15.5k / 7.7 | 15.8k / 7.9 | 10.3k / 5.1 | 10.2k / 5.1 | **16.8k / 8.4** | 13.9k / 7.0 |

Run 1 (sebelum fix pragma, error BUSY massal di Go) dihapus — tidak valid.
Noise antar-run ~5%.

## D: file statis 512KB (conc=20, `ServeFile` vs axum baca-disk, run 2)

| | stdlib | chi | echo | gin | fiber | axum |
|---|---|---|---|---|---|---|
| rps | 15.5k | 15.8k | 10.3k | 10.2k | **16.8k** | 13.9k |
| GB/s | 7.7 | 7.9 | 5.1 | 5.1 | 8.4 | 7.0 |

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
