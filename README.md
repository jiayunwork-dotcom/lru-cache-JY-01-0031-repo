# lru-cache

A persistent LRU (Least-Recently-Used) cache implemented in pure Go. The cache
supports in-memory operation as well as durable persistence via binary snapshots
and a write-ahead log (WAL). On recovery, the store replays the last checkpoint
plus any committed WAL records, providing crash-consistent state.

Key features:

- Fixed-capacity LRU with O(1) get/put/delete
- Binary snapshot format with magic header, version, and CRC32 integrity
- Append-only WAL with per-record CRC framing (committed-prefix semantics)
- Crash recovery: truncated/corrupt WAL tail is safely discarded
- Hit/miss/eviction statistics

## Build & Test

```bash
export GOTOOLCHAIN=local CGO_ENABLED=0
go build ./...
go test ./...
```

## Usage

### In-memory mode

```bash
lru-cache run -cap 3 -ops "put:a:1,get:a,put:b:2,put:c:3,put:d:4,get:b"
```

### Persistent mode

```bash
# First session: insert data and checkpoint
lru-cache serve -cap 5 -dir ./data -ops "put:x:10,put:y:20" -checkpoint

# Second session: data recovered from snapshot
lru-cache serve -cap 5 -dir ./data -ops "get:x,get:y"
```

Operations (comma-separated):

- `put:key:value` — insert or update
- `get:key` — read (records hit/miss)
- `delete:key` — remove

## Directory Structure

```
internal/list       Intrusive-free doubly linked list (MRU front, LRU back)
internal/policy     Access statistics (hits, misses, evictions, hit rate)
internal/cache      Core in-memory LRU cache (New, Get, Put, Delete, Keys)
internal/snapshot   Binary checkpoint persistence (Save, Load, CRC verification)
internal/wal        Write-ahead log (Open, Append, Replay, Truncate)
internal/store      Persistent store integrating cache + snapshot + WAL
```
