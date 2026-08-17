// Package wal implements a write-ahead log for LRU cache mutations.
//
// Each record is framed as:
//
//	[record_len uint32] [crc32 uint32] [op byte] [payload ...]
//
// Op codes:
//
//	0x01 = Put  → [key_len uint16][key][val_len uint16][val]
//	0x02 = Delete → [key_len uint16][key]
//
// The WAL is append-only. On replay, records are read sequentially; any record
// with a bad CRC or incomplete frame stops replay (committed prefix semantics).
// A checkpoint truncates the WAL after the snapshot has persisted successfully.
package wal

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"sync"
)

const (
	OpPut    byte = 0x01
	OpDelete byte = 0x02
)

var (
	// ErrClosed is returned when writing to a closed WAL.
	ErrClosed = errors.New("wal: log is closed")
)

// Record represents a single WAL entry after decoding.
type Record struct {
	Op    byte
	Key   string
	Value string // empty for Delete
}

// Log is an append-only write-ahead log backed by a file.
type Log struct {
	mu   sync.Mutex
	f    *os.File
	path string
	size int64
}

// Open opens or creates a WAL file at path.
func Open(path string) (*Log, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0644)
	if err != nil {
		return nil, fmt.Errorf("wal: open: %w", err)
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("wal: stat: %w", err)
	}
	return &Log{f: f, path: path, size: info.Size()}, nil
}

// Append writes a record to the WAL and syncs to disk.
func (l *Log) Append(rec Record) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return ErrClosed
	}

	payload := encodePayload(rec)
	frame := encodeFrame(payload)

	n, err := l.f.Write(frame)
	if err != nil {
		return fmt.Errorf("wal: write: %w", err)
	}
	l.size += int64(n)

	if err := l.f.Sync(); err != nil {
		return fmt.Errorf("wal: sync: %w", err)
	}
	return nil
}

// Size returns the current WAL file size in bytes.
func (l *Log) Size() int64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.size
}

// Truncate removes all data from the WAL (used after successful checkpoint).
func (l *Log) Truncate() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return ErrClosed
	}
	if err := l.f.Truncate(0); err != nil {
		return fmt.Errorf("wal: truncate: %w", err)
	}
	if _, err := l.f.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("wal: seek: %w", err)
	}
	l.size = 0
	return nil
}

// Close closes the WAL file.
func (l *Log) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return nil
	}
	err := l.f.Close()
	l.f = nil
	return err
}

// Path returns the file path of the WAL.
func (l *Log) Path() string {
	return l.path
}

// Replay reads all valid records from the WAL file at path. It stops at the
// first incomplete or corrupt record (committed prefix semantics). The returned
// records are the ones that can be safely replayed.
func Replay(path string) ([]Record, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("wal: read: %w", err)
	}
	return decodeAll(data), nil
}

// ReplayWithTruncationInfo is like Replay but also reports whether the WAL had
// trailing corrupt or incomplete data (i.e., was truncated mid-write).
func ReplayWithTruncationInfo(path string) (records []Record, wasTruncated bool, err error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("wal: read: %w", err)
	}
	records, consumed := decodeAllWithPos(data)
	wasTruncated = consumed < len(data)
	return records, wasTruncated, nil
}

func encodePayload(rec Record) []byte {
	var buf []byte
	buf = append(buf, rec.Op)
	switch rec.Op {
	case OpPut:
		buf = binary.LittleEndian.AppendUint16(buf, uint16(len(rec.Key)))
		buf = append(buf, rec.Key...)
		buf = binary.LittleEndian.AppendUint16(buf, uint16(len(rec.Value)))
		buf = append(buf, rec.Value...)
	case OpDelete:
		buf = binary.LittleEndian.AppendUint16(buf, uint16(len(rec.Key)))
		buf = append(buf, rec.Key...)
	}
	return buf
}

func encodeFrame(payload []byte) []byte {
	crc := crc32.ChecksumIEEE(payload)
	frame := make([]byte, 0, 4+4+len(payload))
	frame = binary.LittleEndian.AppendUint32(frame, uint32(len(payload)))
	frame = binary.LittleEndian.AppendUint32(frame, crc)
	frame = append(frame, payload...)
	return frame
}

func decodeAll(data []byte) []Record {
	recs, _ := decodeAllWithPos(data)
	return recs
}

func decodeAllWithPos(data []byte) ([]Record, int) {
	var records []Record
	pos := 0
	for {
		if pos+8 > len(data) {
			break
		}
		recLen := int(binary.LittleEndian.Uint32(data[pos : pos+4]))
		storedCRC := binary.LittleEndian.Uint32(data[pos+4 : pos+8])
		if pos+8+recLen > len(data) {
			break
		}
		payload := data[pos+8 : pos+8+recLen]
		if crc32.ChecksumIEEE(payload) != storedCRC {
			break
		}
		rec, ok := decodePayload(payload)
		if !ok {
			break
		}
		records = append(records, rec)
		pos += 8 + recLen
	}
	return records, pos
}

func decodePayload(payload []byte) (Record, bool) {
	if len(payload) < 1 {
		return Record{}, false
	}
	op := payload[0]
	rest := payload[1:]
	switch op {
	case OpPut:
		if len(rest) < 2 {
			return Record{}, false
		}
		kl := int(binary.LittleEndian.Uint16(rest[:2]))
		rest = rest[2:]
		if len(rest) < kl {
			return Record{}, false
		}
		key := string(rest[:kl])
		rest = rest[kl:]
		if len(rest) < 2 {
			return Record{}, false
		}
		vl := int(binary.LittleEndian.Uint16(rest[:2]))
		rest = rest[2:]
		if len(rest) < vl {
			return Record{}, false
		}
		val := string(rest[:vl])
		return Record{Op: OpPut, Key: key, Value: val}, true
	case OpDelete:
		if len(rest) < 2 {
			return Record{}, false
		}
		kl := int(binary.LittleEndian.Uint16(rest[:2]))
		rest = rest[2:]
		if len(rest) < kl {
			return Record{}, false
		}
		key := string(rest[:kl])
		return Record{Op: OpDelete, Key: key}, true
	default:
		return Record{}, false
	}
}
