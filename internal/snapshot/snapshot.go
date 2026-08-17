// Package snapshot implements binary checkpoint persistence for the LRU cache.
//
// File format (little-endian):
//
//	[magic 4B]["LRUS"] [version 1B][0x01] [cap uint32]
//	[entry_count uint32]
//	for each entry (MRU → LRU order):
//	    [key_len uint16] [key ...] [val_len uint16] [val ...]
//	[crc32 4B] (IEEE over everything before this field)
//
// The snapshot captures the full state so that after loading, the cache behaves
// identically to the moment it was saved, including eviction order.
package snapshot

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
)

var (
	magic = [4]byte{'L', 'R', 'U', 'S'}

	// ErrBadMagic indicates the file does not start with the expected header.
	ErrBadMagic = errors.New("snapshot: invalid magic bytes")

	// ErrUnsupportedVersion indicates the file version is not recognized.
	ErrUnsupportedVersion = errors.New("snapshot: unsupported version")

	// ErrCorrupt indicates CRC mismatch or unexpected EOF.
	ErrCorrupt = errors.New("snapshot: data corrupted")

	// ErrTruncated indicates the file ended before expected.
	ErrTruncated = errors.New("snapshot: file truncated")
)

const currentVersion = 1

// Entry is a key-value pair in MRU → LRU order.
type Entry struct {
	Key   string
	Value string
}

// Snapshot holds the cache state suitable for writing or after reading.
type Snapshot struct {
	Cap     int
	Entries []Entry // MRU first
}

// Save writes the snapshot to the given path atomically (write tmp + rename).
func Save(path string, snap *Snapshot) error {
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return fmt.Errorf("snapshot: create tmp: %w", err)
	}
	defer func() {
		f.Close()
		os.Remove(tmp)
	}()

	data, err := encode(snap)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		return fmt.Errorf("snapshot: write: %w", err)
	}
	if err := f.Sync(); err != nil {
		return fmt.Errorf("snapshot: sync: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("snapshot: close: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("snapshot: rename: %w", err)
	}
	return nil
}

// Load reads a snapshot from the given path.
func Load(path string) (*Snapshot, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("snapshot: read: %w", err)
	}
	return decode(data)
}

func encode(snap *Snapshot) ([]byte, error) {
	buf := make([]byte, 0, 512)

	// magic
	buf = append(buf, magic[:]...)
	// version
	buf = append(buf, currentVersion)
	// cap
	buf = binary.LittleEndian.AppendUint32(buf, uint32(snap.Cap))
	// entry count
	buf = binary.LittleEndian.AppendUint32(buf, uint32(len(snap.Entries)))

	for _, e := range snap.Entries {
		if len(e.Key) > 65535 || len(e.Value) > 65535 {
			return nil, fmt.Errorf("snapshot: key or value too long (max 65535 bytes)")
		}
		buf = binary.LittleEndian.AppendUint16(buf, uint16(len(e.Key)))
		buf = append(buf, e.Key...)
		buf = binary.LittleEndian.AppendUint16(buf, uint16(len(e.Value)))
		buf = append(buf, e.Value...)
	}

	// crc32
	crc := crc32.ChecksumIEEE(buf)
	buf = binary.LittleEndian.AppendUint32(buf, crc)

	return buf, nil
}

func decode(data []byte) (*Snapshot, error) {
	if len(data) < 4+1+4+4+4 {
		return nil, ErrTruncated
	}
	r := &byteReader{data: data}

	// magic
	var m [4]byte
	r.readFull(m[:])
	if m != magic {
		return nil, ErrBadMagic
	}

	// version
	ver := r.readByte()
	if ver != currentVersion {
		return nil, fmt.Errorf("%w: got %d", ErrUnsupportedVersion, ver)
	}

	// cap
	cap := r.readUint32()

	// entry count
	count := r.readUint32()

	entries := make([]Entry, 0, count)
	for i := uint32(0); i < count; i++ {
		kl := r.readUint16()
		key := r.readBytes(int(kl))
		vl := r.readUint16()
		val := r.readBytes(int(vl))
		if r.err != nil {
			return nil, ErrTruncated
		}
		entries = append(entries, Entry{Key: string(key), Value: string(val)})
	}

	if r.err != nil {
		return nil, ErrTruncated
	}

	// verify CRC: everything before the last 4 bytes
	if r.pos+4 > len(data) {
		return nil, ErrTruncated
	}
	payload := data[:r.pos]
	storedCRC := binary.LittleEndian.Uint32(data[r.pos : r.pos+4])
	computedCRC := crc32.ChecksumIEEE(payload)
	if storedCRC != computedCRC {
		return nil, ErrCorrupt
	}

	return &Snapshot{
		Cap:     int(cap),
		Entries: entries,
	}, nil
}

// byteReader is a simple non-allocating sequential reader over a byte slice.
type byteReader struct {
	data []byte
	pos  int
	err  error
}

func (r *byteReader) readFull(p []byte) {
	if r.err != nil {
		return
	}
	if r.pos+len(p) > len(r.data) {
		r.err = io.ErrUnexpectedEOF
		return
	}
	copy(p, r.data[r.pos:r.pos+len(p)])
	r.pos += len(p)
}

func (r *byteReader) readByte() byte {
	if r.err != nil {
		return 0
	}
	if r.pos >= len(r.data) {
		r.err = io.ErrUnexpectedEOF
		return 0
	}
	b := r.data[r.pos]
	r.pos++
	return b
}

func (r *byteReader) readUint16() uint16 {
	var buf [2]byte
	r.readFull(buf[:])
	if r.err != nil {
		return 0
	}
	return binary.LittleEndian.Uint16(buf[:])
}

func (r *byteReader) readUint32() uint32 {
	var buf [4]byte
	r.readFull(buf[:])
	if r.err != nil {
		return 0
	}
	return binary.LittleEndian.Uint32(buf[:])
}

func (r *byteReader) readBytes(n int) []byte {
	if r.err != nil {
		return nil
	}
	if r.pos+n > len(r.data) {
		r.err = io.ErrUnexpectedEOF
		return nil
	}
	b := make([]byte, n)
	copy(b, r.data[r.pos:r.pos+n])
	r.pos += n
	return b
}
