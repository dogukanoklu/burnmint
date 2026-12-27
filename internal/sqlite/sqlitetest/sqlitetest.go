// Package sqlitetest writes small SQLite databases for tests, so that they can
// cover content that no fixture has.
package sqlitetest

import (
	"encoding/binary"
	"math"
	"os"
	"testing"
)

// Table is a table to write. Values are nil, int, int64, float64, string, or
// []byte. The row IDs count from 1.
type Table struct {
	Name string
	SQL  string // CREATE TABLE statement
	Rows [][]any
}

// pageSize is the largest that SQLite allows. All rows of a table must fit.
const pageSize = 65536

// Write creates a database at path.
func Write(t testing.TB, path string, tables ...Table) {
	t.Helper()
	schema := make([][]any, len(tables))
	file := make([]byte, 0, (len(tables)+1)*pageSize)
	for i, table := range tables {
		schema[i] = []any{"table", table.Name, table.Name, i + 2, table.SQL}
	}
	file = append(file, leaf(t, 100, schema)...)
	for _, table := range tables {
		file = append(file, leaf(t, 0, table.Rows)...)
	}

	copy(file, "SQLite format 3\x00")
	copy(file[16:], []byte{0, 1, 1, 1, 0, 64, 32, 32}) // page size, versions, and payload fractions
	for offset, value := range map[int]uint32{24: 1, 28: uint32(len(tables) + 1), 40: 1, 44: 4, 56: 1, 92: 1, 96: 3_045_000} {
		binary.BigEndian.PutUint32(file[offset:], value)
	}
	if err := os.WriteFile(path, file, 0o600); err != nil {
		t.Fatal(err)
	}
}

// leaf returns a table leaf page whose header starts at offset start.
func leaf(t testing.TB, start int, rows [][]any) []byte {
	t.Helper()
	page := make([]byte, pageSize)
	page[start] = 13
	binary.BigEndian.PutUint16(page[start+3:], uint16(len(rows)))
	end := pageSize
	for i, values := range rows {
		record := encode(t, values)
		cell := append(varint(uint64(len(record))), varint(uint64(i+1))...)
		cell = append(cell, record...)
		pointer := start + 8 + 2*i
		if end -= len(cell); end < pointer+2 || len(record) > pageSize-35 {
			t.Fatal("sqlitetest: rows do not fit on a page")
		}
		copy(page[end:], cell)
		binary.BigEndian.PutUint16(page[pointer:], uint16(end))
	}
	binary.BigEndian.PutUint16(page[start+5:], uint16(end)) // 65536 wraps to 0, as in SQLite
	return page
}

func encode(t testing.TB, values []any) []byte {
	t.Helper()
	var types, content []byte
	for _, v := range values {
		switch v := v.(type) {
		case nil:
			types = append(types, 0)
		case int:
			types, content = append(types, 6), binary.BigEndian.AppendUint64(content, uint64(v))
		case int64:
			types, content = append(types, 6), binary.BigEndian.AppendUint64(content, uint64(v))
		case float64:
			types, content = append(types, 7), binary.BigEndian.AppendUint64(content, math.Float64bits(v))
		case string:
			types, content = append(types, varint(uint64(2*len(v)+13))...), append(content, v...)
		case []byte:
			types, content = append(types, varint(uint64(2*len(v)+12))...), append(content, v...)
		default:
			t.Fatalf("sqlitetest: unsupported value %T", v)
		}
	}
	size := len(types) + 1
	if size > 127 {
		t.Fatal("sqlitetest: too many columns")
	}
	return append(append([]byte{byte(size)}, types...), content...)
}

// varint encodes values below 2^56, which take up to eight bytes.
func varint(v uint64) []byte {
	out := []byte{byte(v & 0x7f)}
	for v >>= 7; v > 0; v >>= 7 {
		out = append([]byte{byte(v&0x7f) | 0x80}, out...)
	}
	return out
}
