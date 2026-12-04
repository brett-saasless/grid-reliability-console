package workspace

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"gridrc/internal/model"
	"gridrc/internal/recompute"
)

// store is one workspace's SQLite file. Every slice field of model.State is
// stored as a collection, one row per element, and save writes only the rows
// whose content changed since the last save or load.
type store struct {
	db     *sql.DB
	path   string
	hashes map[string]string // collection/id → content hash
}

const schemaSQL = `
CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS rows (collection TEXT NOT NULL, id TEXT NOT NULL, ord INTEGER NOT NULL, body TEXT NOT NULL, PRIMARY KEY (collection, id));
CREATE TABLE IF NOT EXISTS traces (id TEXT PRIMARY KEY, body BLOB NOT NULL);
`

func openStore(path string) (*store, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)")
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := db.ExecContext(ctx, schemaSQL); err != nil {
		db.Close()
		return nil, fmt.Errorf("schema %s: %w", path, err)
	}
	return &store{db: db, path: path, hashes: map[string]string{}}, nil
}

func (st *store) close() error { return st.db.Close() }

type row struct {
	collection, id string
	ord            int
	body           []byte
}

// rowID returns the identity of one collection element: its ID field, or
// for versions and audit entries, which have none, Version or Seq.
func rowID(v reflect.Value) string {
	e := v.Elem()
	if f := e.FieldByName("ID"); f.IsValid() {
		return f.String()
	}
	if f := e.FieldByName("Version"); f.IsValid() {
		return strconv.Itoa(int(f.Int()))
	}
	if f := e.FieldByName("Seq"); f.IsValid() {
		return strconv.Itoa(int(f.Int()))
	}
	panic("row without identity: " + e.Type().Name())
}

// collections flattens every slice field of s into rows, keyed by the
// field's JSON name, with each element's position kept in ord.
func collections(s *model.State) ([]row, error) {
	var out []row
	v := reflect.ValueOf(s).Elem()
	t := v.Type()
	for i := range t.NumField() {
		f := t.Field(i)
		if f.Type.Kind() != reflect.Slice {
			continue
		}
		name := strings.Split(f.Tag.Get("json"), ",")[0]
		sl := v.Field(i)
		for j := range sl.Len() {
			b, err := json.Marshal(sl.Index(j).Interface())
			if err != nil {
				return nil, fmt.Errorf("encode %s: %w", name, err)
			}
			out = append(out, row{collection: name, id: rowID(sl.Index(j)), ord: j, body: b})
		}
	}
	return out, nil
}

// save writes changed rows, deletes removed ones, and writes new traces, in one transaction.
func (st *store) save(ctx context.Context, s *model.State, newTraces map[string]*model.Trace) error {
	rows, err := collections(s)
	if err != nil {
		return err
	}
	tx, err := st.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()
	meta, err := json.Marshal(s.Meta)
	if err != nil {
		return fmt.Errorf("encode meta: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO meta(key,value) VALUES('meta',?),('schemaVersion',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`,
		string(meta), strconv.Itoa(s.SchemaVersion)); err != nil {
		return fmt.Errorf("write meta: %w", err)
	}
	seen := map[string]bool{}
	next := map[string]string{}
	for _, r := range rows {
		key := r.collection + "/" + r.id
		seen[key] = true
		h := recompute.Hash([]any{r.ord, string(r.body)})
		next[key] = h
		if st.hashes[key] == h {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO rows(collection,id,ord,body) VALUES(?,?,?,?) ON CONFLICT(collection,id) DO UPDATE SET ord=excluded.ord, body=excluded.body`,
			r.collection, r.id, r.ord, string(r.body)); err != nil {
			return fmt.Errorf("write %s: %w", key, err)
		}
	}
	for key := range st.hashes {
		if seen[key] {
			continue
		}
		c, id, _ := strings.Cut(key, "/")
		if _, err := tx.ExecContext(ctx, `DELETE FROM rows WHERE collection=? AND id=?`, c, id); err != nil {
			return fmt.Errorf("delete %s: %w", key, err)
		}
	}
	for id, tr := range newTraces {
		b, err := gz(tr)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO traces(id,body) VALUES(?,?) ON CONFLICT(id) DO UPDATE SET body=excluded.body`, id, b); err != nil {
			return fmt.Errorf("write trace %s: %w", id, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	st.hashes = next
	return nil
}

func gz(tr *model.Trace) ([]byte, error) {
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if err := json.NewEncoder(w).Encode(tr); err != nil {
		return nil, fmt.Errorf("encode trace: %w", err)
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("gzip trace: %w", err)
	}
	return buf.Bytes(), nil
}

// load reads the full state and all traces.
func (st *store) load(ctx context.Context) (*model.State, map[string]*model.Trace, error) {
	s := &model.State{}
	var metaJSON, sv string
	if err := st.db.QueryRowContext(ctx, `SELECT value FROM meta WHERE key='meta'`).Scan(&metaJSON); err != nil {
		return nil, nil, fmt.Errorf("read meta: %w", err)
	}
	if err := json.Unmarshal([]byte(metaJSON), &s.Meta); err != nil {
		return nil, nil, fmt.Errorf("decode meta: %w", err)
	}
	if err := st.db.QueryRowContext(ctx, `SELECT value FROM meta WHERE key='schemaVersion'`).Scan(&sv); err != nil {
		return nil, nil, fmt.Errorf("read schema version: %w", err)
	}
	schemaVersion, err := strconv.Atoi(sv)
	if err != nil {
		return nil, nil, fmt.Errorf("parse schema version %q: %w", sv, err)
	}
	s.SchemaVersion = schemaVersion
	rs, err := st.db.QueryContext(ctx, `SELECT collection, id, ord, body FROM rows ORDER BY collection, ord`)
	if err != nil {
		return nil, nil, fmt.Errorf("read rows: %w", err)
	}
	defer rs.Close()
	byColl := map[string][]json.RawMessage{}
	for rs.Next() {
		var c, id, body string
		var ord int
		if err := rs.Scan(&c, &id, &ord, &body); err != nil {
			return nil, nil, fmt.Errorf("scan row: %w", err)
		}
		byColl[c] = append(byColl[c], json.RawMessage(body))
		st.hashes[c+"/"+id] = recompute.Hash([]any{ord, body})
	}
	if err := rs.Err(); err != nil {
		return nil, nil, fmt.Errorf("rows: %w", err)
	}
	assembled := map[string]any{"schemaVersion": s.SchemaVersion, "meta": s.Meta}
	for c, items := range byColl {
		assembled[c] = items
	}
	b, err := json.Marshal(assembled)
	if err != nil {
		return nil, nil, fmt.Errorf("assemble: %w", err)
	}
	if err := json.Unmarshal(b, s); err != nil {
		return nil, nil, fmt.Errorf("decode state: %w", err)
	}
	traces := map[string]*model.Trace{}
	tr, err := st.db.QueryContext(ctx, `SELECT id, body FROM traces`)
	if err != nil {
		return nil, nil, fmt.Errorf("read traces: %w", err)
	}
	defer tr.Close()
	for tr.Next() {
		var id string
		var body []byte
		if err := tr.Scan(&id, &body); err != nil {
			return nil, nil, fmt.Errorf("scan trace: %w", err)
		}
		zr, err := gzip.NewReader(bytes.NewReader(body))
		if err != nil {
			return nil, nil, fmt.Errorf("trace %s: %w", id, err)
		}
		raw, err := io.ReadAll(zr)
		if err != nil {
			return nil, nil, fmt.Errorf("trace %s: %w", id, err)
		}
		var t model.Trace
		if err := json.Unmarshal(raw, &t); err != nil {
			return nil, nil, fmt.Errorf("trace %s: %w", id, err)
		}
		traces[id] = &t
	}
	return s, traces, tr.Err()
}

// writeFresh atomically replaces the database file at path with state s: it
// writes a complete database beside it, then renames it into place. Callers
// close any open store on path first.
func writeFresh(ctx context.Context, path string, s *model.State, traces map[string]*model.Trace) error {
	tmp := path + ".tmp"
	_ = os.Remove(tmp) // a leftover from an interrupted write; absent is fine
	st, err := openStore(tmp)
	if err != nil {
		return err
	}
	if err := st.save(ctx, s, traces); err != nil {
		return errors.Join(err, st.close())
	}
	if _, err := st.db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		return errors.Join(fmt.Errorf("checkpoint: %w", err), st.close())
	}
	if err := st.close(); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	// The checkpoint folded the WAL into tmp, so stale WAL and shared-memory
	// files must not sit beside the renamed database. Missing ones are fine.
	_ = os.Remove(path + "-wal")
	_ = os.Remove(path + "-shm")
	_ = os.Remove(tmp + "-wal")
	_ = os.Remove(tmp + "-shm")
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}
	return nil
}
