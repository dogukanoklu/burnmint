package sqlite

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/dogukanoklu/burnmint/internal/sqlite/sqlitetest"
)

// testdata/types.db was written by SQLite with a page size of 512, so that its
// 300 rows span several levels, and values of 3000 bytes need overflow pages.
const fixture = "testdata/types.db"

func open(t *testing.T, path string) *DB {
	t.Helper()
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestScan(t *testing.T) {
	db := open(t, fixture)
	var rows [][]any
	err := db.Scan("Items", []string{"name", "id", "data", "score", "added", "absent"}, func(row []any) error {
		rows = append(rows, row)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 300 {
		t.Fatalf("%d rows, want 300", len(rows))
	}
	for i, row := range rows {
		id := int64(i + 1)
		want := []any{"näme", id, bytes.Repeat([]byte{byte(id)}, int(id)*10), float64(id) + 0.5, nil, nil}
		if id > 298 { // written after the column was added
			want[4] = -id * 1_000_000_000_000
		}
		if !reflect.DeepEqual(row, want) {
			t.Fatalf("row %d = %.80v, want %.80v", id, row, want)
		}
	}
}

func TestScanStops(t *testing.T) {
	db := open(t, fixture)
	stop, visits := errors.New("stop"), 0
	err := db.Scan("items", []string{"id"}, func([]any) error { visits++; return stop })
	if !errors.Is(err, stop) || visits != 1 {
		t.Errorf("Scan = %v after %d visits, want the error of the first", err, visits)
	}
	if err := db.Scan("nope", nil, nil); !errors.Is(err, ErrNoTable) {
		t.Errorf("Scan of a missing table = %v, want ErrNoTable", err)
	}
}

// testdata/wal.db has 1 row, and 3 more in its write-ahead log: 2 in complete
// transactions and 1 in the last frame.
func TestWriteAheadLog(t *testing.T) {
	database, err := os.ReadFile("testdata/wal.db")
	if err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile("testdata/wal.db-wal")
	if err != nil {
		t.Fatal(err)
	}
	count := func(log []byte) (n int) {
		path := filepath.Join(t.TempDir(), "x.db")
		for name, data := range map[string][]byte{path: database, path + "-wal": log} {
			if err := os.WriteFile(name, data, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		db := open(t, path)
		defer db.Close()
		if err := db.Scan("t", []string{"x"}, func([]any) error { n++; return nil }); err != nil {
			t.Fatal(err)
		}
		return n
	}
	damaged := bytes.Clone(log)
	damaged[len(damaged)-1]++
	for name, tt := range map[string]struct {
		log  []byte
		want int
	}{"complete": {log, 4}, "truncated": {log[:len(log)-1], 3}, "damaged": {damaged, 3}, "empty": {nil, 1}} {
		if got := count(tt.log); got != tt.want {
			t.Errorf("%s log: %d rows, want %d", name, got, tt.want)
		}
	}
}

// Damaged files must yield errors or odd values, but never a panic or an
// endless loop.
func TestCorruptFiles(t *testing.T) {
	original, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "x.db")
	for i := 0; i < len(original); i += 1 + i/15 {
		data := bytes.Clone(original)
		data[i] ^= 0xff
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		db, err := Open(path)
		if err != nil {
			continue
		}
		_ = db.Scan("items", []string{"id", "name", "data"}, func([]any) error { return nil })
		db.Close()
	}
	if _, err := Open("sqlite.go"); err == nil || !strings.Contains(err.Error(), "not a SQLite database") {
		t.Errorf("Open of another file = %v", err)
	}
}

func scan(t *testing.T, db *DB, table string, columns ...string) [][]any {
	t.Helper()
	var rows [][]any
	if err := db.Scan(table, columns, func(row []any) error { rows = append(rows, row); return nil }); err != nil {
		t.Fatalf("scan %s: %v", table, err)
	}
	return rows
}

// testdata/edge.db was written by SQLite as well.
func TestEdgeCases(t *testing.T) {
	db := open(t, "testdata/edge.db")
	if rows := scan(t, db, "empty", "idx", "x"); len(rows) != 0 {
		t.Errorf("empty table: %v", rows)
	}
	// SQLite does not store row IDs in the row, whatever way they are declared.
	for _, table := range []string{"keyed", "separate", "commented", "plain"} {
		if got, want := scan(t, db, table, "idx", "x"), [][]any{{int64(7), "seven"}}; !reflect.DeepEqual(got, want) {
			t.Errorf("%s = %v, want %v", table, got, want)
		}
	}
	if err := db.Scan("unordered", nil, func([]any) error { return nil }); err == nil || !strings.Contains(err.Error(), "without row IDs") {
		t.Errorf("table without row IDs: error %v", err)
	}
	var numbers [][]any
	for _, shift := range []int{0, 7, 15, 23, 31, 47, 63} {
		largest := int64(1<<shift - 1)
		numbers = append(numbers, []any{largest}, []any{-largest - 1})
	}
	if got := scan(t, db, "numbers", "n"); !reflect.DeepEqual(got, numbers) {
		t.Errorf("numbers = %v, want %v", got, numbers)
	}
	loose := [][]any{{"text", int64(5), []byte{0xff, 0}, 1.5}}
	if got := scan(t, db, "loose", "n", "r", "t", "b"); !reflect.DeepEqual(got, loose) {
		t.Errorf("values of other types = %v, want %v", got, loose)
	}
}

// The databases of other tests must be readable, also with the largest pages.
func TestWrittenByTests(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.db")
	rows := [][]any{{1, "one", nil}, {-2, strings.Repeat("ü", 9000), 0.5}, {int64(1) << 62, []byte{}, "z"}}
	sqlitetest.Write(t, path, sqlitetest.Table{Name: "none", SQL: "CREATE TABLE none (a)"},
		sqlitetest.Table{Name: "t", SQL: "CREATE TABLE t (a, b, c)", Rows: rows})
	db := open(t, path)
	want := [][]any{{int64(1), "one", nil}, {int64(-2), strings.Repeat("ü", 9000), 0.5}, {int64(1) << 62, []byte{}, "z"}}
	if got := scan(t, db, "t", "a", "b", "c"); !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %.100v, want %.100v", got, want)
	}
	if got := scan(t, db, "none", "a"); len(got) != 0 {
		t.Errorf("empty table: %v", got)
	}
}

func TestIncompleteFiles(t *testing.T) {
	original, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "x.db")
	read := func(size int) error {
		if err := os.WriteFile(path, original[:size], 0o600); err != nil {
			t.Fatal(err)
		}
		db, err := Open(path)
		if err != nil {
			return err
		}
		defer db.Close()
		return db.Scan("items", []string{"data"}, func([]any) error { return nil })
	}
	if err := read(0); !errors.Is(err, ErrNoTable) { // a new database
		t.Errorf("empty file: error %v, want ErrNoTable", err)
	}
	for _, size := range []int{1, 15, 16, 99, 100, 511, 512, 513, len(original) / 2, len(original) - 512, len(original) - 1} {
		if err := read(size); err == nil || errors.Is(err, ErrNoTable) {
			t.Errorf("file cut to %d bytes: error %v, want one about its content", size, err)
		}
	}
	if err := read(len(original)); err != nil {
		t.Error(err)
	}
	if _, err := Open(filepath.Join(t.TempDir(), "absent.db")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing file: %v", err)
	}
}

func TestUnchanged(t *testing.T) {
	database, err := os.ReadFile("testdata/wal.db")
	if err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile("testdata/wal.db-wal")
	if err != nil {
		t.Fatal(err)
	}
	const frame = frameHeader + 512
	partial := log[:len(log)-frame]
	started := bytes.Clone(log) // the page follows in a second write
	clear(started[len(started)-512:])
	restarted := bytes.Clone(log)
	restarted[16]++ // the salt of a log that starts over
	header := bytes.Clone(database)
	header[27]++ // the change counter
	for name, tt := range map[string]struct {
		before, after []byte // log; nil if there is none
		file          []byte // new content
		want          error
	}{
		"nothing":         {before: log, after: log, file: database},
		"no log":          {file: database},
		"frame added":     {before: partial, after: log, file: database, want: ErrChanged},
		"frame completed": {before: started, after: log, file: database, want: ErrChanged},
		"log started":     {after: log, file: database, want: ErrChanged},
		"log restarted":   {before: log, after: restarted, file: database, want: ErrChanged},
		"log removed":     {before: log, file: database, want: ErrChanged},
		"without logging": {file: header, want: ErrChanged},
	} {
		path := filepath.Join(t.TempDir(), "x.db")
		write := func(file, log []byte) {
			if err := os.WriteFile(path, file, 0o600); err != nil {
				t.Fatal(err)
			}
			if log == nil {
				os.Remove(path + "-wal")
			} else if err := os.WriteFile(path+"-wal", log, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		write(database, tt.before)
		db := open(t, path)
		scan(t, db, "t", "x")
		write(tt.file, tt.after)
		if err := db.Unchanged(); !errors.Is(err, tt.want) {
			t.Errorf("%s: %v, want %v", name, err, tt.want)
		}
		db.Close()
	}
}

// While a program appends to the log, readers must see a complete state.
func TestConcurrentReads(t *testing.T) {
	database, err := os.ReadFile("testdata/wal.db")
	if err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile("testdata/wal.db-wal")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "x.db")
	if err := os.WriteFile(path, database, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path + "-wal")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	done := make(chan struct{})
	var readers sync.WaitGroup
	for range 4 {
		readers.Go(func() {
			for last := 1; ; {
				db, err := Open(path)
				if err != nil {
					t.Error(err)
					return
				}
				rows := 0
				err = db.Scan("t", []string{"x"}, func(row []any) error {
					if row[0] != int64(rows) {
						t.Errorf("row %d = %v", rows, row[0])
					}
					rows++
					return nil
				})
				db.Close()
				if err != nil || rows < last {
					t.Errorf("%d rows after %d, error %v", rows, last, err)
					return
				}
				last = rows
				select {
				case <-done:
					if rows == 4 {
						return
					}
				default:
				}
			}
		})
	}
	for i := 0; i < len(log); i += 7 {
		if _, err := f.Write(log[i:min(i+7, len(log))]); err != nil {
			t.Error(err)
			break
		}
	}
	close(done)
	readers.Wait()
}

func FuzzScan(f *testing.F) {
	for _, name := range []string{"testdata/edge.db", "testdata/wal.db"} {
		data, err := os.ReadFile(name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	path := filepath.Join(f.TempDir(), "x.db")
	f.Fuzz(func(t *testing.T, data []byte) {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		db, err := Open(path)
		if err != nil {
			return
		}
		defer db.Close()
		for _, table := range []string{"t", "keyed", "numbers", "loose"} {
			_ = db.Scan(table, []string{"idx", "n", "x", "b"}, func([]any) error { return nil })
		}
	})
}

func TestParseColumns(t *testing.T) {
	sql := "CREATE TABLE `x` (`idx` integer PRIMARY KEY AUTOINCREMENT, \"a,b\" text DEFAULT 'x,)', [c d] decimal(10,2)," +
		" \"check\" int, UNIQUE (`idx`, \"a,b\"), CONSTRAINT k CHECK (idx > 0))"
	got := parseColumns(sql)
	if want := []string{"idx", "a,b", "c d", "check"}; !reflect.DeepEqual(got.names, want) || got.rowID != 0 {
		t.Errorf("parseColumns = %q, row ID %d; want %q, 0", got.names, got.rowID, want)
	}

	for sql, want := range map[string]int{
		"CREATE TABLE t (a, b INTEGER NOT NULL PRIMARY KEY)":                          1,
		"CREATE TABLE t (a, b integer, CONSTRAINT k PRIMARY KEY (\"b\" DESC))":        1,
		"CREATE TABLE t (a integer, b integer, PRIMARY KEY(a, b))":                    -1,
		"CREATE TABLE t (a int PRIMARY KEY)":                                          -1,
		"CREATE TABLE t (a text, -- b integer PRIMARY KEY,\n c integer primary\nkey)": 1,
		"CREATE TABLE t (a DEFAULT '--', b integer PRIMARY KEY)":                      1,
		"CREATE TABLE t (a": -1,
		"":                  -1,
	} {
		if got := parseColumns(sql); got.rowID != want {
			t.Errorf("row ID of %q = column %d of %q, want %d", sql, got.rowID, got.names, want)
		}
	}
}
