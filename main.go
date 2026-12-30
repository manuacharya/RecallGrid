package main

import (
	"bytes"
	"embed"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const Version = "1.0.0"

//go:embed web/*
var files embed.FS

type API struct {
	*Store
	seed   []Doc
	qs     []Judgment
	report *Report
}

func datasets() (m *Model, docs []Doc, qs []Judgment, err error) {
	if m, err = loadModel("data/model"); err != nil {
		return
	}
	if _, err = artifact("data/documents", &docs); err != nil {
		return
	}
	_, err = artifact("data/queries", &qs)
	return
}
func main() {
	runtime.GOMAXPROCS(2)
	var l Limits
	port := flag.Int("port", 8787, "loopback port")
	path := flag.String("db", "recallgrid.db", "SQLite database")
	bench := flag.String("benchmark", "", "run offline benchmark using this workload")
	flag.IntVar(&l.K, "max-k", 50, "maximum results")
	flag.IntVar(&l.Query, "max-query", 512, "maximum query bytes")
	flag.IntVar(&l.Probe, "max-probe", 128, "maximum IVF lists")
	flag.IntVar(&l.Docs, "max-docs", 6000, "maximum documents")
	flag.IntVar(&l.Workers, "workers", 4, "maximum in-flight API calls")
	flag.Parse()
	m, docs, qs, err := datasets()
	if err != nil {
		log.Fatal(err)
	}
	l.Probe = min(l.Probe, len(m.Centroids))
	if l.K < 1 || l.K > 200 || l.Query < 1 || l.Query > 4096 || l.Probe < 1 || l.Docs < 1 || l.Docs > 10000 || l.Workers < 1 || l.Workers > 16 {
		log.Fatal("invalid limits")
	}
	if *bench != "" {
		if err = benchmark(*bench, m, l, docs, qs); err != nil {
			log.Fatal(err)
		}
		return
	}
	s, err := openStore(*path, m, l, docs)
	if err != nil {
		log.Fatal(err)
	}
	defer s.db.Close()
	a := &API{s, docs, qs, nil}
	if raw, err := os.ReadFile("benchmarks/results.json"); err == nil {
		var r Report
		if err = json.Unmarshal(raw, &r); err != nil {
			log.Fatal(err)
		}
		if r.Fingerprint == m.fingerprint {
			a.report = &r
			var n int
			if err = s.db.QueryRow("SELECT count(*) FROM runs WHERE kind='benchmark' AND json_extract(result,'$.at')=?", r.At).Scan(&n); err != nil {
				log.Fatal(err)
			}
			if n == 0 {
				if err = s.save("benchmark", r); err != nil {
					log.Fatal(err)
				}
			}
		}
	}
	server := http.Server{Addr: fmt.Sprintf("127.0.0.1:%d", *port), Handler: a.handler(), ReadTimeout: 10 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384}
	log.Printf("RecallGrid %s at http://%s", Version, server.Addr)
	log.Fatal(server.ListenAndServe())
}

type object = map[string]any

func respond(w http.ResponseWriter, status int, x any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(x)
}
func fail(w http.ResponseWriter, status int, e any) {
	respond(w, status, object{"error": fmt.Sprint(e)})
}
func decode(b []byte, dst any) error {
	if !utf8.Valid(b) {
		return errors.New("expected UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if dec.Decode(new(any)) != io.EOF {
		return errors.New("unexpected trailing data")
	}
	return nil
}
func body(w http.ResponseWriter, r *http.Request, size int) ([]byte, bool) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, int64(size)))
	if err != nil {
		fail(w, 413, "request too large or unreadable")
		return nil, false
	}
	return b, true
}
func (a *API) handler() http.Handler {
	mux := http.NewServeMux()
	static, _ := fs.Sub(files, "web")
	mux.Handle("GET /", http.FileServer(http.FS(static)))
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) { respond(w, 200, object{"version": Version, "ok": true}) })
	mux.HandleFunc("GET /api/index", a.info)
	mux.HandleFunc("GET /api/points", a.points)
	mux.HandleFunc("GET /api/documents", a.documents)
	mux.HandleFunc("GET /api/documents/{id}", a.document)
	for _, route := range []string{"POST /api/documents", "PUT /api/documents/{id}", "DELETE /api/documents/{id}", "POST /api/import", "POST /api/rebuild"} {
		mux.HandleFunc(route, a.write)
	}
	mux.HandleFunc("POST /api/search", a.searchHandler)
	mux.HandleFunc("POST /api/evaluate", a.evaluateHandler)
	mux.HandleFunc("GET /api/benchmarks", func(w http.ResponseWriter, r *http.Request) {
		history, err := a.history()
		if err != nil {
			fail(w, 500, err)
			return
		}
		respond(w, 200, object{"report": a.report, "history": history})
	})
	slots := make(chan struct{}, a.limits.Workers)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := strings.Split(r.Host, ":")[0]
		origin := r.Header.Get("Origin")
		ip, _, _ := net.SplitHostPort(r.RemoteAddr)
		if !net.ParseIP(ip).IsLoopback() || host != "localhost" && host != "127.0.0.1" || origin != "" && origin != "http://"+r.Host || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			fail(w, 403, "local requests only")
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; object-src 'none'; frame-ancestors 'none'")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			default:
				fail(w, 429, "busy, retry shortly")
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}
func (a *API) searchHandler(w http.ResponseWriter, r *http.Request) {
	b, ok := body(w, r, 16384)
	if !ok {
		return
	}
	q := Query{Mode: "exact", Metric: "cosine", K: min(10, a.limits.K), Probe: min(4, a.limits.Probe)}
	if err := decode(b, &q); err != nil {
		fail(w, 400, err)
		return
	}
	if !tokens.MatchString(q.Query) || len(q.Query) > a.limits.Query || q.K < 1 || q.K > a.limits.K || q.Probe < 1 || q.Probe > a.limits.Probe {
		fail(w, 400, "check query text, k and nprobe limits")
		return
	}
	switch q.Metric {
	case "cosine", "dot", "euclidean":
	default:
		fail(w, 400, "unknown metric")
		return
	}
	switch q.Mode {
	case "exact", "ivf", "keyword", "hybrid":
	default:
		fail(w, 400, "unknown mode")
		return
	}
	respond(w, 200, a.current.Load().run(q))
}
func (a *API) document(w http.ResponseWriter, r *http.Request) {
	idx := a.current.Load()
	for i, d := range idx.docs {
		if d.ID == r.PathValue("id") {
			respond(w, 200, object{"doc": d, "cluster": idx.membership[i], "vector": idx.vectors[i], "encoder": a.model.Version})
			return
		}
	}
	fail(w, 404, missing)
}
func (a *API) documents(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query()
	offset := 0
	if p.Has("offset") {
		i, err := strconv.Atoi(p.Get("offset"))
		if err != nil || i < 0 {
			fail(w, 400, "invalid offset")
			return
		}
		offset = i
	}
	f := Filter{p.Get("category"), p.Get("source"), p.Get("tag")}
	term := strings.ToLower(p.Get("q"))
	out := []Doc{}
	n := 0
	for _, d := range a.current.Load().docs {
		if !f.match(d) || term != "" && !strings.Contains(strings.ToLower(d.ID+" "+d.content()), term) {
			continue
		}
		if n >= offset && len(out) < 30 {
			out = append(out, d)
		}
		n++
	}
	respond(w, 200, object{"docs": out, "total": n})
}
func parseImport(b []byte, csvMode bool) ([]Doc, error) {
	var docs []Doc
	if !utf8.Valid(b) {
		return nil, errors.New("expected UTF-8")
	}
	if !csvMode {
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.DisallowUnknownFields()
		if t, err := dec.Token(); err != nil || t != json.Delim('[') {
			return nil, errors.New("expected a JSON array")
		}
		for dec.More() {
			if len(docs) == 500 {
				return nil, errors.New("at most 500 rows")
			}
			var doc Doc
			if err := dec.Decode(&doc); err != nil {
				return nil, fmt.Errorf("document %d: %w", len(docs)+1, err)
			}
			docs = append(docs, doc)
		}
		if t, err := dec.Token(); err != nil || t != json.Delim(']') || dec.Decode(new(any)) != io.EOF {
			return nil, errors.New("expected one complete JSON array")
		}
		return docs, nil
	}
	reader := csv.NewReader(bytes.NewReader(b))
	header, err := reader.Read()
	if err != nil || strings.Join(header, ",") != "id,title,text,category,source,tags" || len(header) != 6 {
		return nil, errors.New("CSV header must be id,title,text,category,source,tags")
	}
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		var tags []string
		if row[5] != "" {
			tags = strings.Split(row[5], "|")
		}
		docs = append(docs, Doc{row[0], row[1], row[2], row[3], row[4], tags})
		if len(docs) > 500 {
			return nil, errors.New("at most 500 rows")
		}
	}
	return docs, nil
}
func (a *API) write(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	op := "insert"
	status := 200
	var docs []Doc
	var err error
	switch {
	case r.Method == "DELETE":
		op = "delete"
	case r.URL.Path == "/api/rebuild":
		op = "rebuild"
	default:
		b, ok := body(w, r, 2<<20)
		if !ok {
			return
		}
		if r.URL.Path == "/api/import" {
			docs, err = parseImport(b, strings.Split(r.Header.Get("Content-Type"), ";")[0] == "text/csv")
			if err == nil && (len(docs) < 1 || len(docs) > 500) {
				err = errors.New("import 1–500 documents")
			}
		} else {
			docs = make([]Doc, 1)
			err = decode(b, &docs[0])
			if r.Method == "PUT" {
				op = "update"
				if err == nil && docs[0].ID != id {
					err = errors.New("URL and document ID must match")
				}
			}
		}
		if op == "insert" {
			status = 201
		}
	}
	if err == nil {
		err = a.apply(op, docs, id)
	}
	if err != nil {
		status = 400
		if errors.Is(err, missing) {
			status = 404
		}
		if errors.Is(err, duplicate) {
			status = 409
		}
		fail(w, status, err)
		return
	}
	respond(w, status, object{"operation": op, "count": len(a.current.Load().docs)})
}
func keys(set map[string]bool) []string {
	out := []string{}
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
func (a *API) info(w http.ResponseWriter, r *http.Request) {
	idx := a.current.Load()
	sizes := make([]int, len(idx.lists))
	n := 0
	for i, list := range idx.lists {
		sizes[i] = len(list)
		n += len(list)
	}
	cats, sources, tags := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, d := range idx.docs {
		cats[d.Category] = true
		sources[d.Source] = true
		for _, t := range d.Tags {
			tags[t] = true
		}
	}
	rows, err := a.db.Query("SELECT at,operation,count,ms FROM builds ORDER BY id DESC LIMIT 8")
	if err != nil {
		fail(w, 500, err)
		return
	}
	defer rows.Close()
	var history []object
	for rows.Next() {
		var at, op string
		var count int
		var ms float64
		if err = rows.Scan(&at, &op, &count, &ms); err != nil {
			fail(w, 500, err)
			return
		}
		history = append(history, object{"at": at, "operation": op, "count": count, "ms": ms})
	}
	respond(w, 200, object{"version": Version, "count": len(idx.docs), "vectors": n, "dimensions": len(a.model.Mean), "encoder": a.model.Version, "vocabulary": len(a.model.Vocab), "categories": keys(cats), "sources": keys(sources), "tags": keys(tags), "sizes": sizes, "limits": a.limits, "history": history})
}
func (a *API) points(w http.ResponseWriter, r *http.Request) {
	idx := a.current.Load()
	points := []object{}
	var centers [][2]float32
	for i, v := range idx.vectors {
		if idx.membership[i] >= 0 {
			d := idx.docs[i]
			points = append(points, object{"id": d.ID, "title": d.Title, "category": d.Category, "cluster": idx.membership[i], "p": a.model.point(v)})
		}
	}
	for _, v := range idx.centers {
		centers = append(centers, a.model.point(v))
	}
	respond(w, 200, object{"points": points, "centers": centers})
}
func (a *API) evaluateHandler(w http.ResponseWriter, r *http.Request) {
	select {
	case a.jobs <- struct{}{}:
		defer func() { <-a.jobs }()
	default:
		fail(w, 409, "evaluation already running")
		return
	}
	e := evaluate(baseline(a.model, a.seed), a.qs, 10)
	if err := a.save("evaluation", e); err != nil {
		fail(w, 500, err)
		return
	}
	respond(w, 200, e)
}
