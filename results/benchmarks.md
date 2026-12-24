# Anchor — Go Benchmarks

## Environment
- **CPU:** Apple M2 (8 cores)
- **RAM:** 16 GB
- **OS / Arch:** macOS (`darwin/arm64`)
- **Go:** `go1.27.1`
- **Database:** PostgreSQL `16-alpine` (Docker `29.2.0` via `testcontainers-go`)

## Reproducible Command

```bash
go test -run='^$' -bench=. -benchmem -count=5 -benchtime=500ms ./internal/engine/... ./internal/adapters/postgres/...
```

## Summary (median of 5 runs)

| Benchmark | Package | Median Latency | Memory / op | Allocs / op | Notes |
|---|---|---:|---:|---:|---|
| `BenchmarkCanonicalJSON` | `internal/engine` | **5.36 µs** | 5,994 B | 107 | Key-sorted canonical JSON encoding |
| `BenchmarkRequestHash` | `internal/engine` | **5.82 µs** | 6,349 B | 117 | Canonical JSON + SHA-256 determinism digest |
| `BenchmarkReplay/steps=10` | `internal/engine` | **41.2 µs** | 51.4 KB | 888 | 10-step journal replay (~4.1 µs/step) |
| `BenchmarkReplay/steps=100` | `internal/engine` | **411.5 µs** | 508.4 KB | 8,821 | 100-step journal replay (strictly linear `O(steps)`) |
| `BenchmarkReplay/steps=1000` | `internal/engine` | **4.20 ms** | 5.10 MB | 88,804 | 1,000-step journal replay (D8 scaling verified) |
| `BenchmarkFencedAppend` | `internal/adapters/postgres` | **597 µs** | 904 B | 25 | Real Postgres `BEGIN + SELECT ... FOR SHARE + INSERT + COMMIT` (D1) |
| `BenchmarkClaimRuns` | `internal/adapters/postgres` | **387 µs** | 2,131 B | 39 | Real Postgres `FOR UPDATE SKIP LOCKED` + `UPDATE ... RETURNING` (D2) |

## Raw Output

```text
goos: darwin
goarch: arm64
pkg: github.com/HesandaLiyanage/anchor/internal/engine
cpu: Apple M2
BenchmarkCanonicalJSON-8      40371   17723 ns/op    5994 B/op    107 allocs/op
BenchmarkCanonicalJSON-8      69060    9074 ns/op    5994 B/op    107 allocs/op
BenchmarkCanonicalJSON-8      95463    5361 ns/op    5993 B/op    107 allocs/op
BenchmarkCanonicalJSON-8     121378    5252 ns/op    5993 B/op    107 allocs/op
BenchmarkCanonicalJSON-8     122619    5266 ns/op    5994 B/op    107 allocs/op
BenchmarkRequestHash-8        98593    5941 ns/op    6348 B/op    117 allocs/op
BenchmarkRequestHash-8        98391    6623 ns/op    6348 B/op    117 allocs/op
BenchmarkRequestHash-8       102422    5819 ns/op    6349 B/op    117 allocs/op
BenchmarkRequestHash-8       109087    5573 ns/op    6349 B/op    117 allocs/op
BenchmarkRequestHash-8       101138    5605 ns/op    6349 B/op    117 allocs/op
BenchmarkReplay/steps=10-8    14635   41357 ns/op   51404 B/op    888 allocs/op
BenchmarkReplay/steps=10-8    14804   40550 ns/op   51406 B/op    888 allocs/op
BenchmarkReplay/steps=10-8    14458   41709 ns/op   51407 B/op    888 allocs/op
BenchmarkReplay/steps=10-8    14008   41234 ns/op   51404 B/op    888 allocs/op
BenchmarkReplay/steps=10-8    14524   40766 ns/op   51407 B/op    888 allocs/op
BenchmarkReplay/steps=100-8    1482  406071 ns/op  508425 B/op   8821 allocs/op
BenchmarkReplay/steps=100-8    1460  405193 ns/op  508395 B/op   8821 allocs/op
BenchmarkReplay/steps=100-8    1466  411544 ns/op  508318 B/op   8821 allocs/op
BenchmarkReplay/steps=100-8    1381  442907 ns/op  508390 B/op   8821 allocs/op
BenchmarkReplay/steps=100-8    1372  451841 ns/op  508448 B/op   8821 allocs/op
BenchmarkReplay/steps=1000-8    133 4195455 ns/op 5100051 B/op  88805 allocs/op
BenchmarkReplay/steps=1000-8    139 4212044 ns/op 5099845 B/op  88805 allocs/op
BenchmarkReplay/steps=1000-8    140 4149253 ns/op 5099743 B/op  88804 allocs/op
BenchmarkReplay/steps=1000-8    145 4178972 ns/op 5098959 B/op  88801 allocs/op
BenchmarkReplay/steps=1000-8    142 4295305 ns/op 5099527 B/op  88802 allocs/op

goos: darwin
goarch: arm64
pkg: github.com/HesandaLiyanage/anchor/internal/adapters/postgres
cpu: Apple M2
BenchmarkFencedAppend-8        1051  597185 ns/op     903 B/op     25 allocs/op
BenchmarkFencedAppend-8         987  616364 ns/op     904 B/op     25 allocs/op
BenchmarkFencedAppend-8        1130  557935 ns/op     904 B/op     25 allocs/op
BenchmarkFencedAppend-8        1136  607731 ns/op     910 B/op     25 allocs/op
BenchmarkFencedAppend-8        1218  563065 ns/op     905 B/op     25 allocs/op
BenchmarkClaimRuns-8           2016  332016 ns/op    2132 B/op     39 allocs/op
BenchmarkClaimRuns-8           2539  435362 ns/op    2131 B/op     39 allocs/op
BenchmarkClaimRuns-8           2408  394930 ns/op    2132 B/op     39 allocs/op
BenchmarkClaimRuns-8           2455  365873 ns/op    2129 B/op     39 allocs/op
BenchmarkClaimRuns-8           2644  386839 ns/op    2131 B/op     39 allocs/op
```
