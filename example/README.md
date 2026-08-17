# lru-cache examples

Offline usage examples (no network required).

Build first:

```bash
export GOTOOLCHAIN=local CGO_ENABLED=0
go build -o /tmp/lru-cache .
```

Run a sequence of operations:

```bash
/tmp/lru-cache run -cap 3 -ops "put:a:1,get:a,put:b:2,put:c:3,put:d:4,get:b"
```

Expected output (capacity 3; `a` is evicted when `d` is inserted, then `b` is
touched so it moves to the front):

```text
keys: b,d,c
stats: hits=2 misses=0 evictions=1 hit_rate=1.00
```

Bad input exits non-zero without panicking:

```bash
/tmp/lru-cache run -cap 0 -ops "put:a:1"   # exits 1: capacity must be > 0
/tmp/lru-cache run -cap 2 -ops "put:a"     # exits 1: put requires key:value
```
