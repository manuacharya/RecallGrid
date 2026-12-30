package main

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
)

func check(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func model(t *testing.T) *Model { m, e := loadModel("data/model"); check(t, e); return m }
func TestParity(t *testing.T) {
	m := model(t)
	var fixtures []struct {
		Text   string
		Vector []float32
	}
	_, e := artifact("data/parity", &fixtures)
	check(t, e)
	if len(fixtures) < 5 {
		t.Fatal("missing fixtures")
	}
	for _, f := range fixtures {
		v := m.encode(f.Text)
		if !validVector(f.Vector, len(v)) {
			t.Fatal("invalid reference")
		}
		for i, x := range v {
			if math.Abs(float64(x-f.Vector[i])) > 2e-5 {
				t.Fatalf("%s [%d]: %g vs %g", f.Text, i, x, f.Vector[i])
			}
		}
	}
	if norm(m.encode("🦀 zzzzabcdef")) != 0 {
		t.Fatal("unknown words contribute")
	}
	for _, v := range [][]float32{{1}, {1, float32(math.NaN())}, {0, float32(math.Inf(1))}} {
		if validVector(v, 2) {
			t.Fatal(v)
		}
	}
}
func TestCorrupt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad")
	data, e := os.ReadFile("data/model.json.gz")
	check(t, e)
	check(t, os.WriteFile(path+".json.gz", data[:len(data)-5], 0600))
	if _, e := loadModel(path); e == nil {
		t.Fatal("accepted truncated model")
	}
}
func TestRanking(t *testing.T) {
	v := [][]float32{{1, 0}, {0, 1}, {1, 0}, {-1, 0}, {0, 0}}
	idx := buildIVF(v, [][]float32{{1, 0}, {0, 1}})
	if dot(v[0], v[3]) != -1 || dist2(v[1], v[2]) != 2 {
		t.Fatal("similarity")
	}
	for _, metric := range []string{"cosine", "dot", "euclidean"} {
		exact, n := idx.search(v[0], 10, 0, metric, nil)
		approx, m := idx.search(v[0], 10, 2, metric, nil)
		part, p := idx.search(v[0], 10, 1, metric, nil)
		if n != 4 || m != 4 || p != 2 || part[0].id != 0 || part[1].id != 2 || !slices.Equal(exact, approx) || exact[3].id != 3 {
			t.Fatal(exact, approx, part)
		}
	}
	rng := rand.New(rand.NewSource(81))
	for k := 1; k < 50; k++ {
		var h, all ranking
		for _, i := range rng.Perm(255) {
			x := item{i, float64(i % 13)}
			h.offer(x, k)
			all = append(all, x)
		}
		if !slices.Equal(h.sorted(), all.sorted()[:k]) {
			t.Fatal(k)
		}
	}
}
func TestRetrieval(t *testing.T) {
	m, docs, qs, e := datasets()
	check(t, e)
	idx := baseline(m, docs)
	for _, j := range qs {
		q := Query{Query: j.Query, Mode: "exact", K: 10, Probe: len(idx.lists)}
		for _, f := range []Filter{{}, {Source: "Runbook"}, {Category: "Networking", Tag: "loss"}} {
			q.Filter = f
			q.Mode = "exact"
			ex := idx.run(q)
			q.Mode = "ivf"
			iv := idx.run(q)
			if !reflect.DeepEqual(ex.Hits, iv.Hits) || ex.Candidates != iv.Candidates {
				t.Fatal(j.Query)
			}
			for _, h := range iv.Hits {
				if !f.match(h.Doc) {
					t.Fatal("filter")
				}
			}
		}
	}
	q := Query{Query: "printer", Mode: "keyword", K: 5}
	kw := idx.run(q)
	if len(kw.Hits) != 5 || kw.Hits[0].Score <= 0 || !strings.Contains(strings.ToLower(kw.Hits[0].content()), "printer") {
		t.Fatal(kw)
	}
	q.Mode = "hybrid"
	for _, h := range idx.run(q).Hits {
		score := 0.
		for _, rank := range []int{h.KeywordRank, h.VectorRank} {
			if rank != 0 {
				score += 1 / float64(rank+60)
			}
		}
		if score == 0 || score != h.Score {
			t.Fatal(h)
		}
	}
}
func TestMetrics(t *testing.T) {
	h := []Hit{{Doc: Doc{ID: "a"}}, {Doc: Doc{ID: "b"}}}
	s := relevance(h, []string{"b", "d"}, 2)
	if s.Precision != .5 || s.Recall != .5 || s.MRR != .5 || math.Abs(s.NDCG-.386852807) > 1e-7 {
		t.Fatal(s)
	}
	if overlap(ranking{{1, 0}, {2, 0}}, ranking{{1, 0}}) != .5 || overlap(nil, nil) != 1 {
		t.Fatal("overlap")
	}
}

var defaults = Limits{50, 64, 512, 6000, 4}

func TestPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	m := model(t)
	open := func() *Store { s, err := openStore(path, m, defaults, nil); check(t, err); return s }
	s := open()
	a := Doc{"case", "cloud bill", "unexpected costs", "Test", "Manual", []string{"case"}}
	b := a
	b.ID = "other"
	check(t, s.apply("insert", []Doc{a}, ""))
	if s.apply("insert", []Doc{b, a}, "") == nil || len(s.current.Load().docs) != 1 {
		t.Fatal("rollback")
	}
	q := Query{Query: "cloud", Mode: "keyword", K: 4}
	if len(s.current.Load().run(q).Hits) != 1 {
		t.Fatal("insert")
	}
	old := s.current.Load().vectors[0]
	a.Title = "VPN"
	a.Text = "tunnel disconnect"
	check(t, s.apply("update", []Doc{a}, a.ID))
	check(t, s.db.Close())
	s = open()
	now := s.current.Load()
	if slices.Equal(old, now.vectors[0]) || !slices.Equal(m.encode(a.content()), now.vectors[0]) || len(now.run(q).Hits) > 0 || now.membership[0] < 0 {
		t.Fatal("reconstruction")
	}
	check(t, s.apply("delete", nil, a.ID))
	check(t, s.db.Close())
	s = open()
	if len(s.current.Load().docs) != 0 {
		t.Fatal("deletion")
	}
	check(t, s.apply("insert", []Doc{a}, ""))
	_, e := s.db.Exec("UPDATE docs SET vector=zeroblob(256)")
	check(t, e)
	check(t, s.db.Close())
	if _, err := openStore(path, m, defaults, nil); err == nil {
		t.Fatal("corruption")
	}
	m.fingerprint = "new"
	if _, err := openStore(path, m, defaults, nil); err == nil || !strings.Contains(err.Error(), "mismatch") {
		t.Fatal(err)
	}
}
func TestService(t *testing.T) {
	m, seed, qs, err := datasets()
	check(t, err)
	s, err := openStore(":memory:", m, defaults, seed[:8])
	check(t, err)
	defer s.db.Close()
	a := &API{s, seed[:8], qs[:2], nil}
	server := httptest.NewServer(a.handler())
	defer server.Close()
	request := func(method, path, data string, status int) []byte {
		req, err := http.NewRequest(method, server.URL+"/api/"+path, strings.NewReader(data))
		if err != nil {
			t.Error(err)
			return nil
		}
		if path == "import" {
			req.Header.Set("Content-Type", "text/csv")
		}
		res, err := server.Client().Do(req)
		if err != nil {
			t.Error(err)
			return nil
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		if res.StatusCode != status {
			t.Errorf("%s: %d %.150s", path, res.StatusCode, b)
		}
		return b
	}
	for _, bad := range []string{`{}`, `{"query":"abc","k":0}`, `{"query":"abc","nprobe":65}`, `{"query":"abc","mode":"other"}`, `{"query":"abc","metric":"manhattan"}`, `{"query":"abc","x":1}`, `{"query":"abc"}{}`} {
		request("POST", "search", bad, 400)
	}
	request("POST", "search", strings.Repeat("a", 17000), 413)
	request("POST", "documents", "{}", 400)
	request("POST", "import", "id,title,text,category,source,tags\nnew,VPN,remote tunnel,Network,Manual,vpn|guide", 201)
	request("POST", "import", "id,title,text,category,source,tags\nnew,VPN,remote tunnel,Network,Manual,vpn", 409)
	request("GET", "documents/new", "", 200)
	request("POST", "rebuild", "", 200)
	request("POST", "evaluate", "", 200)
	request("GET", "benchmarks", "", 200)
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 15; j++ {
				var r Result
				if err := json.Unmarshal(request("POST", "search", `{"query":"vpn","mode":"ivf","nprobe":64}`, 200), &r); err != nil || len(r.Hits) != 9 || !sort.SliceIsSorted(r.Hits, func(i, j int) bool { return r.Hits[i].Score > r.Hits[j].Score }) {
					t.Error("partial state")
				}
			}
		}()
	}
	for i := 0; i < 8; i++ {
		request("PUT", "documents/new", `{"id":"new","title":"VPN","text":"network tunnel `+strings.Repeat("client ", i)+`","category":"Networking","source":"Manual"}`, 200)
	}
	wg.Wait()
	request("DELETE", "documents/new", "", 200)
	request("GET", "documents/new", "", 404)
	if bytes.Contains(request("POST", "search", `{"query":"vpn","mode":"hybrid"}`, 200), []byte(`"id":"new"`)) {
		t.Fatal("stale")
	}
}

func TestImports(t *testing.T) {
	for _, b := range []string{`[{}]{}`, `[{},`, `[{"extra":1}]`, `[` + strings.Repeat("{},", 500) + "{}]"} {
		if _, err := parseImport([]byte(b), false); err == nil {
			t.Fatal("invalid JSON accepted")
		}
	}
	rows, e := parseImport([]byte(`[{"id":"a","title":"Title","text":"New test","tags":["one","two"],"category":"Test","source":"Local"}]`), false)
	check(t, e)
	if len(rows) != 1 || rows[0].validate() != nil || len(rows[0].Tags) != 2 {
		t.Fatal(rows)
	}
	if _, err := parseImport([]byte("id,title,text,category,source,tags\na,b"), true); err == nil {
		t.Fatal("short CSV accepted")
	}
}
