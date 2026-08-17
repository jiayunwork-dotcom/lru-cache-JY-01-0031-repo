package snapshot

import (
	"encoding/binary"
	crc32pkg "hash/crc32"
	"os"
	"path/filepath"
	"testing"
)

func TestSaveAndLoad(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.snap")

	original := &Snapshot{
		Cap: 5,
		Entries: []Entry{
			{Key: "c", Value: "3"},
			{Key: "b", Value: "2"},
			{Key: "a", Value: "1"},
		},
	}

	if err := Save(path, original); err != nil {
		t.Fatalf("Save: %v", err)
	}

	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if loaded.Cap != original.Cap {
		t.Errorf("Cap = %d, want %d", loaded.Cap, original.Cap)
	}
	if len(loaded.Entries) != len(original.Entries) {
		t.Fatalf("Entries len = %d, want %d", len(loaded.Entries), len(original.Entries))
	}
	for i, e := range loaded.Entries {
		if e.Key != original.Entries[i].Key || e.Value != original.Entries[i].Value {
			t.Errorf("Entries[%d] = %+v, want %+v", i, e, original.Entries[i])
		}
	}
}

func TestLoadBadMagic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.snap")
	if err := os.WriteFile(path, []byte("BADSxxxxxxxxxxxxxx"), 0644); err != nil {
		t.Fatal(err)
	}
	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error for bad magic")
	}
}

func TestLoadCorruptCRC(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.snap")

	snap := &Snapshot{Cap: 2, Entries: []Entry{{Key: "k", Value: "v"}}}
	if err := Save(path, snap); err != nil {
		t.Fatal(err)
	}

	data, _ := os.ReadFile(path)
	// flip a byte in payload (not CRC)
	data[6] ^= 0xFF
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}

	_, err := Load(path)
	if err == nil {
		t.Fatal("expected CRC error")
	}
}

func TestLoadTruncated(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.snap")

	snap := &Snapshot{Cap: 3, Entries: []Entry{{Key: "hello", Value: "world"}}}
	if err := Save(path, snap); err != nil {
		t.Fatal(err)
	}

	data, _ := os.ReadFile(path)
	// truncate: keep only half
	if err := os.WriteFile(path, data[:len(data)/2], 0644); err != nil {
		t.Fatal(err)
	}

	_, err := Load(path)
	if err == nil {
		t.Fatal("expected truncation error")
	}
}

func TestLoadUnsupportedVersion(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.snap")

	snap := &Snapshot{Cap: 1, Entries: nil}
	if err := Save(path, snap); err != nil {
		t.Fatal(err)
	}

	data, _ := os.ReadFile(path)
	// version byte is at offset 4; set to 99
	data[4] = 99
	// recompute CRC
	payload := data[:len(data)-4]
	crc := crc32IEEE(payload)
	binary.LittleEndian.PutUint32(data[len(data)-4:], crc)
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}

	_, err := Load(path)
	if err == nil {
		t.Fatal("expected unsupported version error")
	}
}

func TestSaveEmptySnapshot(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "empty.snap")

	snap := &Snapshot{Cap: 10, Entries: nil}
	if err := Save(path, snap); err != nil {
		t.Fatalf("Save empty: %v", err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load empty: %v", err)
	}
	if loaded.Cap != 10 {
		t.Errorf("Cap = %d, want 10", loaded.Cap)
	}
	if len(loaded.Entries) != 0 {
		t.Errorf("Entries = %v, want empty", loaded.Entries)
	}
}

func TestSaveLoadLargeEntries(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "large.snap")

	entries := make([]Entry, 100)
	for i := range entries {
		entries[i] = Entry{
			Key:   repeatStr("k", 200+i),
			Value: repeatStr("v", 300+i),
		}
	}
	snap := &Snapshot{Cap: 200, Entries: entries}
	if err := Save(path, snap); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(loaded.Entries) != 100 {
		t.Fatalf("Entries len = %d, want 100", len(loaded.Entries))
	}
	for i, e := range loaded.Entries {
		if e.Key != entries[i].Key || e.Value != entries[i].Value {
			t.Errorf("mismatch at %d", i)
			break
		}
	}
}

func TestSaveAtomicity(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "atomic.snap")

	snap := &Snapshot{Cap: 5, Entries: []Entry{{Key: "a", Value: "1"}}}
	if err := Save(path, snap); err != nil {
		t.Fatal(err)
	}

	// tmp file should not remain
	tmp := path + ".tmp"
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Errorf(".tmp file should not exist after successful save")
	}
}

func crc32IEEE(data []byte) uint32 {
	return crc32pkg.ChecksumIEEE(data)
}

func repeatStr(s string, n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = s[0]
	}
	return string(b)
}
