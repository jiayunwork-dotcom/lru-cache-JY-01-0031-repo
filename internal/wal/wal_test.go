package wal

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAppendAndReplay(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.wal")

	log, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	ops := []Record{
		{Op: OpPut, Key: "a", Value: "1"},
		{Op: OpPut, Key: "b", Value: "2"},
		{Op: OpDelete, Key: "a"},
		{Op: OpPut, Key: "c", Value: "3"},
	}
	for _, r := range ops {
		if err := log.Append(r); err != nil {
			t.Fatalf("Append(%+v): %v", r, err)
		}
	}
	log.Close()

	records, err := Replay(path)
	if err != nil {
		t.Fatalf("Replay: %v", err)
	}
	if len(records) != len(ops) {
		t.Fatalf("got %d records, want %d", len(records), len(ops))
	}
	for i, r := range records {
		if r.Op != ops[i].Op || r.Key != ops[i].Key || r.Value != ops[i].Value {
			t.Errorf("record[%d] = %+v, want %+v", i, r, ops[i])
		}
	}
}

func TestReplayTruncatedRecord(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "trunc.wal")

	log, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	log.Append(Record{Op: OpPut, Key: "good", Value: "ok"})
	log.Append(Record{Op: OpPut, Key: "also-good", Value: "ok2"})
	log.Close()

	// corrupt: chop last 3 bytes (incomplete frame)
	data, _ := os.ReadFile(path)
	if err := os.WriteFile(path, data[:len(data)-3], 0644); err != nil {
		t.Fatal(err)
	}

	records, wasTruncated, err := ReplayWithTruncationInfo(path)
	if err != nil {
		t.Fatalf("Replay: %v", err)
	}
	if !wasTruncated {
		t.Error("expected wasTruncated=true")
	}
	// only the first complete record should survive
	if len(records) != 1 {
		t.Fatalf("got %d records, want 1", len(records))
	}
	if records[0].Key != "good" {
		t.Errorf("record[0].Key = %q, want good", records[0].Key)
	}
}

func TestReplayCorruptCRC(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "corrupt.wal")

	log, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	log.Append(Record{Op: OpPut, Key: "first", Value: "v1"})
	log.Append(Record{Op: OpPut, Key: "second", Value: "v2"})
	log.Close()

	data, _ := os.ReadFile(path)
	// flip a byte in the second record's payload (after header of first)
	// first record size: 4(len) + 4(crc) + 1(op) + 2(kl) + 5(key) + 2(vl) + 2(val) = 20
	corruptPos := 20 + 8 + 2 // into second record payload
	if corruptPos < len(data) {
		data[corruptPos] ^= 0xFF
	}
	os.WriteFile(path, data, 0644)

	records, wasTruncated, err := ReplayWithTruncationInfo(path)
	if err != nil {
		t.Fatal(err)
	}
	if !wasTruncated {
		t.Error("expected wasTruncated=true due to CRC mismatch")
	}
	if len(records) != 1 {
		t.Fatalf("got %d records, want 1 (first valid only)", len(records))
	}
	if records[0].Key != "first" {
		t.Errorf("key = %q, want first", records[0].Key)
	}
}

func TestTruncateWAL(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "trunc.wal")

	log, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	log.Append(Record{Op: OpPut, Key: "x", Value: "1"})
	log.Append(Record{Op: OpPut, Key: "y", Value: "2"})

	if log.Size() == 0 {
		t.Error("size should be > 0 after appends")
	}

	if err := log.Truncate(); err != nil {
		t.Fatalf("Truncate: %v", err)
	}
	if log.Size() != 0 {
		t.Errorf("size after truncate = %d, want 0", log.Size())
	}
	log.Close()

	records, err := Replay(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 0 {
		t.Errorf("after truncate got %d records, want 0", len(records))
	}
}

func TestReplayNonExistent(t *testing.T) {
	records, err := Replay("/nonexistent/path/file.wal")
	if err != nil {
		t.Fatalf("Replay non-existent: %v", err)
	}
	if len(records) != 0 {
		t.Errorf("records = %v, want empty", records)
	}
}

func TestAppendAfterClose(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "closed.wal")

	log, _ := Open(path)
	log.Close()

	err := log.Append(Record{Op: OpPut, Key: "k", Value: "v"})
	if err == nil {
		t.Error("expected error appending to closed WAL")
	}
}

func TestReplayEmptyFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "empty.wal")
	os.WriteFile(path, nil, 0644)

	records, err := Replay(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 0 {
		t.Errorf("records = %v, want empty", records)
	}
}

func TestAppendMultipleAndSize(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "multi.wal")

	log, _ := Open(path)
	defer log.Close()

	for i := 0; i < 50; i++ {
		log.Append(Record{Op: OpPut, Key: "key", Value: "val"})
	}

	info, _ := os.Stat(path)
	if info.Size() != log.Size() {
		t.Errorf("reported size=%d, actual=%d", log.Size(), info.Size())
	}
	if log.Size() == 0 {
		t.Error("size should be > 0")
	}
}
