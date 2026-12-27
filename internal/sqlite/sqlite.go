// Package sqlite reads tables of SQLite 3 database files. It covers only what
// log adapters need: full scans of ordinary tables, including changes that are
// still in the write-ahead log. It never writes and takes no locks.
//
// The file format is documented at https://www.sqlite.org/fileformat2.html.
package sqlite

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
)

// ErrNoTable reports that a database lacks the requested table.
var ErrNoTable = errors.New("no such table")

// ErrChanged reports that a program changed a database while it was read, so
// that the rows may be a mix of old and new ones.
var ErrChanged = errors.New("database changed while it was read")

var errCorrupt = errors.New("malformed database")

const (
	magic       = "SQLite format 3\x00"
	headerSize  = 100
	schemaTable = "sqlite_schema"
	maxDepth    = 40 // levels of a table tree; real ones have about five

	logHeader, frameHeader = 32, 24 // sizes in a write-ahead log
)

// DB is an open database. It is not safe for concurrent use.
type DB struct {
	file     *os.File
	pageSize int64
	usable   int64 // bytes of a page without its reserved tail
	pages    int64 // upper bound of valid page numbers
	wal      map[int64][]byte
	walEnd   int64 // offset behind the last valid frame of the log
	version  version
}

// version identifies the state of a database. SQLite appends every change to
// the log before it copies any to the file, and starts a used-up log over with
// a new header. Without a log, it updates the header of the file instead.
type version struct {
	file [headerSize]byte
	log  [logHeader]byte
	// next is the frame where the log continues. It must be compared as a whole,
	// because SQLite writes its header before its page.
	next string
}

// Open opens the database at path. An empty file is a database without tables,
// as in SQLite.
func Open(path string) (*DB, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	db := &DB{file: f}
	if err := db.init(path); err != nil {
		f.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	return db, nil
}

// Close closes the file.
func (db *DB) Close() error { return db.file.Close() }

func (db *DB) init(path string) error {
	header := make([]byte, headerSize)
	n, err := db.file.ReadAt(header, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	if n == 0 {
		return nil
	}
	if string(header[:len(magic)]) != magic {
		return errors.New("not a SQLite database")
	}
	db.pageSize = int64(binary.BigEndian.Uint16(header[16:]))
	if db.pageSize == 1 {
		db.pageSize = 65536
	}
	db.usable = db.pageSize - int64(header[20])
	if db.pageSize < 512 || db.pageSize&(db.pageSize-1) != 0 || db.usable < 480 {
		return errCorrupt
	}
	if encoding := binary.BigEndian.Uint32(header[56:]); encoding > 1 {
		return errors.New("text encoding is not UTF-8")
	}
	log, err := os.ReadFile(path + "-wal")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	// The size must be read after the log. In the other order, a checkpoint in
	// between could move pages from the log to an end of the file that this
	// reader does not know.
	info, err := db.file.Stat()
	if err != nil {
		return err
	}
	db.pages = info.Size() / db.pageSize
	db.readWAL(log)

	copy(db.version.file[:], header)
	copy(db.version.log[:], log)
	next := make([]byte, frameHeader+db.pageSize)
	copy(next, log[min(db.walEnd, int64(len(log))):])
	db.version.next = string(next)
	return nil
}

// Unchanged returns ErrChanged if the database may have changed since it was
// opened. Pages are read when they are needed, and SQLite can replace them at
// any time, so rows are reliable only if this check succeeds after the scans.
func (db *DB) Unchanged() error {
	if db.pageSize == 0 {
		return nil // an empty file
	}
	var now version
	next := make([]byte, frameHeader+db.pageSize)
	if err := readAt(db.file, now.file[:], 0); err != nil {
		return err
	}
	log, err := os.Open(db.file.Name() + "-wal")
	if err == nil {
		defer log.Close()
		err = errors.Join(readAt(log, now.log[:], 0), readAt(log, next, db.walEnd))
	}
	now.next = string(next)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if now != db.version {
		return ErrChanged
	}
	return nil
}

// readAt fills data from offset on, as far as the file goes.
func readAt(f *os.File, data []byte, offset int64) error {
	if _, err := f.ReadAt(data, offset); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

// readWAL collects the pages of all committed transactions in a write-ahead
// log. Like SQLite, it stops at the first frame that is stale or incomplete.
func (db *DB) readWAL(log []byte) {
	if len(log) < logHeader || int64(binary.BigEndian.Uint32(log[8:])) != db.pageSize {
		return
	}
	var order binary.ByteOrder
	switch binary.BigEndian.Uint32(log) {
	case 0x377f0682:
		order = binary.LittleEndian
	case 0x377f0683:
		order = binary.BigEndian
	default:
		return
	}
	var s0, s1 uint32
	checksum := func(data []byte) {
		for ; len(data) >= 8; data = data[8:] {
			s0 += order.Uint32(data) + s1
			s1 += order.Uint32(data[4:]) + s0
		}
	}
	matches := func(stored []byte) bool {
		return binary.BigEndian.Uint32(stored) == s0 && binary.BigEndian.Uint32(stored[4:]) == s1
	}
	checksum(log[:24])
	if !matches(log[24:]) {
		return
	}
	db.walEnd = logHeader
	salt := string(log[16:24])
	db.wal = make(map[int64][]byte)
	pending := make(map[int64][]byte)
	for rest := log[logHeader:]; int64(len(rest)) >= frameHeader+db.pageSize; rest = rest[frameHeader+db.pageSize:] {
		head, page := rest[:frameHeader], rest[frameHeader:frameHeader+db.pageSize]
		checksum(head[:8])
		checksum(page)
		if string(head[8:16]) != salt || !matches(head[16:]) {
			return
		}
		db.walEnd += frameHeader + db.pageSize
		pending[int64(binary.BigEndian.Uint32(head))] = page
		if size := binary.BigEndian.Uint32(head[4:]); size > 0 { // a commit
			for number, data := range pending {
				db.wal[number] = data
			}
			clear(pending)
			db.pages = int64(size)
		}
	}
}

func (db *DB) page(number int64) ([]byte, error) {
	if number < 1 || number > db.pages {
		return nil, errCorrupt
	}
	if data, ok := db.wal[number]; ok {
		return data, nil
	}
	data := make([]byte, db.pageSize)
	if _, err := db.file.ReadAt(data, (number-1)*db.pageSize); err != nil {
		return nil, fmt.Errorf("read page %d: %w", number, err)
	}
	return data, nil
}

// Scan calls visit for every row of table in the order of its row IDs. Values
// follow the order of columns and are nil, int64, float64, string, or []byte.
// SQLite does not enforce the declared type of a column, and it stores whole
// numbers of REAL columns as integers. A column that the table lacks is nil.
// Scan stops at the first error.
func (db *DB) Scan(table string, columns []string, visit func(row []any) error) error {
	root, names, err := db.find(table)
	if err != nil {
		return err
	}
	positions := make([]int, len(columns))
	for i, c := range columns {
		positions[i] = names.index(c)
	}
	return db.scan(root, positions, names.rowID, visit)
}

// find returns the root page and the columns of a table.
func (db *DB) find(table string) (int64, tableColumns, error) {
	if db.pageSize == 0 { // an empty file
		return 0, tableColumns{}, fmt.Errorf("%w: %s", ErrNoTable, table)
	}
	var root int64
	var sql string
	err := db.scan(1, []int{0, 1, 3, 4}, -1, func(row []any) error {
		kind, _ := row[0].(string)
		name, _ := row[1].(string)
		if kind == "table" && equalName(name, table) {
			root, _ = row[2].(int64)
			sql, _ = row[3].(string)
		}
		return nil
	})
	if err != nil {
		return 0, tableColumns{}, fmt.Errorf("read %s: %w", schemaTable, err)
	}
	if root == 0 {
		return 0, tableColumns{}, fmt.Errorf("%w: %s", ErrNoTable, table)
	}
	return root, parseColumns(sql), nil
}

// scan visits the rows of the tree at root. RowID is the position of a column
// that is an alias of the row ID, or -1.
func (db *DB) scan(root int64, positions []int, rowID int, visit func([]any) error) error {
	budget := db.pages // every page belongs to a tree only once
	var walk func(number int64, depth int) error
	walk = func(number int64, depth int) error {
		if budget--; budget < 0 || depth > maxDepth {
			return errCorrupt
		}
		page, err := db.page(number)
		if err != nil {
			return err
		}
		start := 0
		if number == 1 {
			start = headerSize
		}
		kind, count := page[start], int(binary.BigEndian.Uint16(page[start+3:]))
		pointers := start + 8
		switch kind {
		case 5:
			pointers += 4
		case 13:
		case 2, 10:
			return errors.New("tables without row IDs are not supported")
		default:
			return errCorrupt
		}
		if pointers+2*count > len(page) {
			return errCorrupt
		}
		for i := range count {
			offset := int(binary.BigEndian.Uint16(page[pointers+2*i:]))
			if offset+4 > len(page) {
				return errCorrupt
			}
			cell := page[offset:]
			switch kind {
			case 5: // interior page
				if err := walk(int64(binary.BigEndian.Uint32(cell)), depth+1); err != nil {
					return err
				}
			case 13: // leaf page
				row, err := db.row(cell, positions, rowID)
				if err != nil {
					return err
				}
				if err := visit(row); err != nil {
					return err
				}
			}
		}
		if kind == 5 {
			return walk(int64(binary.BigEndian.Uint32(page[start+8:])), depth+1)
		}
		return nil
	}
	return walk(root, 0)
}

// row decodes the requested columns of a leaf cell.
func (db *DB) row(cell []byte, positions []int, rowID int) ([]any, error) {
	size, n := varint(cell)
	id, m := varint(cell[n:])
	if n == 0 || m == 0 || size < 1 || size > (db.pages+1)*db.pageSize {
		return nil, errCorrupt
	}
	p := payload{db: db, size: size}
	local := size
	if largest := db.usable - 35; size > largest {
		smallest := (db.usable-12)*32/255 - 23
		if local = smallest + (size-smallest)%(db.usable-4); local > largest {
			local = smallest
		}
	}
	cell = cell[n+m:]
	if int64(len(cell)) < local || local < size && int64(len(cell)) < local+4 {
		return nil, errCorrupt
	}
	p.data = cell[:local:local]
	if local < size {
		p.next = int64(binary.BigEndian.Uint32(cell[local:]))
	}

	// The record starts with its header: the header size and a type per column.
	head, err := p.read(0, min(size, 9))
	if err != nil {
		return nil, err
	}
	length, n := varint(head)
	if n == 0 || length < int64(n) || length > size {
		return nil, errCorrupt
	}
	if head, err = p.read(0, length); err != nil {
		return nil, err
	}
	types := head[n:]
	row := make([]any, len(positions))
	for column, offset := 0, length; len(types) > 0; column++ {
		kind, n := varint(types)
		width := typeWidth(kind)
		if n == 0 || width < 0 || width > size-offset {
			return nil, errCorrupt
		}
		types = types[n:]
		for i, position := range positions {
			if position != column {
				continue
			}
			data, err := p.read(offset, width)
			if err != nil {
				return nil, err
			}
			row[i] = decode(kind, data)
			if row[i] == nil && column == rowID {
				row[i] = id
			}
		}
		offset += width
	}
	return row, nil
}

// payload is the content of a cell. Large content continues on overflow
// pages, which are read only if needed.
type payload struct {
	db   *DB
	data []byte
	size int64
	next int64 // next overflow page
}

func (p *payload) read(offset, width int64) ([]byte, error) {
	if offset < 0 || width < 0 || offset+width > p.size {
		return nil, errCorrupt
	}
	for int64(len(p.data)) < offset+width {
		page, err := p.db.page(p.next)
		if err != nil {
			return nil, err
		}
		p.next = int64(binary.BigEndian.Uint32(page))
		p.data = append(p.data, page[4:min(p.db.usable, 4+p.size-int64(len(p.data)))]...)
	}
	return p.data[offset : offset+width], nil
}

// typeWidth returns the size of a value by its serial type, or -1 if the type
// is invalid.
func typeWidth(kind int64) int64 {
	switch {
	case kind >= 12:
		return (kind - 12) / 2
	case kind < 0 || kind > 9:
		return -1
	default:
		return []int64{0, 1, 2, 3, 4, 6, 8, 8, 0, 0}[kind]
	}
}

func decode(kind int64, data []byte) any {
	switch {
	case kind == 0:
		return nil
	case kind == 7:
		return math.Float64frombits(binary.BigEndian.Uint64(data))
	case kind == 8 || kind == 9:
		return kind - 8
	case kind >= 12 && kind%2 == 0:
		return append([]byte{}, data...)
	case kind >= 13:
		return string(data)
	}
	value := int64(int8(data[0]))
	for _, b := range data[1:] {
		value = value<<8 | int64(b)
	}
	return value
}

// varint decodes a big-endian integer of up to nine bytes. The length is 0 if
// data ends too early.
func varint(data []byte) (value int64, length int) {
	for i, b := range data[:min(9, len(data))] {
		if i == 8 {
			return value<<8 | int64(b), 9
		}
		value = value<<7 | int64(b&0x7f)
		if b < 0x80 {
			return value, i + 1
		}
	}
	return 0, 0
}
