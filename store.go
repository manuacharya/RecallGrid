package main

import (
	"bytes"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type Limits struct{ K, Probe, Query, Docs, Workers int }
type Store struct {
	db      *sql.DB
	model   *Model
	current atomic.Pointer[Index]
	writer  sync.Mutex
	limits  Limits
	jobs    chan struct{}
}

var duplicate = errors.New("document ID already exists")
var missing = errors.New("document not found")

func pack(v []float32) []byte {
	b := make([]byte, len(v)*4)
	for i, x := range v {
		binary.LittleEndian.PutUint32(b[i*4:], math.Float32bits(x))
	}
	return b
}
func openStore(path string, m *Model, l Limits, seed []Doc) (*Store, error) {
	db, err := sql.Open("sqlite3", path+"?_busy_timeout=3000&_journal_mode=WAL&_synchronous=FULL")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db, model: m, limits: l, jobs: make(chan struct{}, 1)}
	if err = s.init(seed); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}
func (s *Store) init(seed []Doc) error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS config(singleton INTEGER PRIMARY KEY CHECK(singleton=1),encoder TEXT, fingerprint TEXT, dimensions INTEGER, clusters INTEGER);
 CREATE TABLE IF NOT EXISTS docs(id TEXT PRIMARY KEY, body TEXT NOT NULL, vector BLOB NOT NULL, encoder TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS builds(id INTEGER PRIMARY KEY, at TEXT, operation TEXT, count INTEGER, ms REAL);
 CREATE TABLE IF NOT EXISTS runs(id INTEGER PRIMARY KEY, at TEXT, kind TEXT, result TEXT);`)
	if err != nil {
		return err
	}
	var fp, version string
	var dim, clusters int
	err = s.db.QueryRow("SELECT encoder,fingerprint,dimensions,clusters FROM config").Scan(&version, &fp, &dim, &clusters)
	m := s.model
	if errors.Is(err, sql.ErrNoRows) {
		return s.apply("seed", seed, "")
	}
	if err != nil {
		return err
	}
	if fp != m.fingerprint || version != m.Version || dim != len(m.Mean) || clusters != len(m.Centroids) {
		return errors.New("encoder mismatch: use a separate database for each model")
	}
	return s.apply("restart", nil, "")
}
func (s *Store) read(tx *sql.Tx) (*Index, error) {
	rows, err := tx.Query("SELECT id,body,vector,encoder FROM docs ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var docs []Doc
	var vectors [][]float32
	total, terms := 0, 0
	for rows.Next() {
		var id, enc string
		var body, blob []byte
		if err := rows.Scan(&id, &body, &blob, &enc); err != nil {
			return nil, err
		}
		total += len(body)
		if len(docs) >= s.limits.Docs || total > 12<<20 {
			return nil, errors.New("dataset exceeds document or 12 MiB metadata and content limit")
		}
		var doc Doc
		if json.Unmarshal(body, &doc) != nil || doc.ID != id || doc.validate() != nil || enc != s.model.Version || len(blob) != 4*len(s.model.Mean) {
			return nil, fmt.Errorf("invalid stored document %s", id)
		}
		terms += len(tokenize(doc.content()))
		if terms > 500000 {
			return nil, errors.New("collection exceeds 500,000 searchable tokens")
		}
		v := make([]float32, len(blob)/4)
		for i := range v {
			v[i] = math.Float32frombits(binary.LittleEndian.Uint32(blob[i*4:]))
		}
		if !validVector(v, len(s.model.Mean)) || !bytes.Equal(blob, pack(s.model.encode(doc.content()))) {
			return nil, fmt.Errorf("invalid vector for %s", id)
		}
		docs = append(docs, doc)
		vectors = append(vectors, v)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return build(s.model, docs, vectors), nil
}
func (s *Store) apply(op string, docs []Doc, id string) error {
	s.writer.Lock()
	defer s.writer.Unlock()
	start := time.Now()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	m := s.model
	if op == "seed" {
		if _, err = tx.Exec("INSERT INTO config VALUES(1,?,?,?,?)", m.Version, m.fingerprint, len(m.Mean), len(m.Centroids)); err != nil {
			return err
		}
	}
	if op == "delete" || op == "update" {
		res, err := tx.Exec("DELETE FROM docs WHERE id=?", id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return missing
		}
	}
	for i, d := range docs {
		if err := d.validate(); err != nil {
			return fmt.Errorf("document %d: %w", i+1, err)
		}
		body, _ := json.Marshal(d)
		res, err := tx.Exec("INSERT INTO docs VALUES(?,?,?,?) ON CONFLICT(id) DO NOTHING", d.ID, string(body), pack(m.encode(d.content())), m.Version)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fmt.Errorf("%s: %w", d.ID, duplicate)
		}
	}
	idx, err := s.read(tx)
	if err != nil {
		return err
	}
	_, err = tx.Exec("INSERT INTO builds(at,operation,count,ms) VALUES(?,?,?,?)", stamp(), op, len(idx.docs), ms(start))
	if err != nil {
		return err
	}
	if _, err = tx.Exec("DELETE FROM builds WHERE id <= (SELECT max(id)-100 FROM builds)"); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	s.current.Store(idx)
	return nil
}
func stamp() string { return time.Now().UTC().Format(time.RFC3339) }
func (s *Store) save(kind string, data any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	_, err = s.db.Exec("INSERT INTO runs(at,kind,result) VALUES(?,?,?); DELETE FROM runs WHERE id <= (SELECT max(id)-20 FROM runs)", stamp(), kind, string(raw))
	return err
}

type Record struct {
	At     string          `json:"at"`
	Kind   string          `json:"kind"`
	Result json.RawMessage `json:"result"`
}

func (s *Store) history() ([]Record, error) {
	rows, err := s.db.Query("SELECT at,kind,result FROM runs ORDER BY id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Record{}
	for rows.Next() {
		var r Record
		var raw string
		if err := rows.Scan(&r.At, &r.Kind, &raw); err != nil {
			return nil, err
		}
		r.Result = json.RawMessage(raw)
		out = append(out, r)
	}
	return out, rows.Err()
}
