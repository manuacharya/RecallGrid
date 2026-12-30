package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
)

type Model struct {
	Version, Token, Normalization string
	Vocab                         map[string]int
	IDF, Mean                     []float32
	Projection, Centroids, Axes   [][]float32
	fingerprint                   string
}

func artifact(path string, out any) (string, error) {
	data, err := os.ReadFile(path + ".json.gz")
	if err != nil {
		return "", err
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	defer gz.Close()
	b, err := io.ReadAll(io.LimitReader(gz, 32<<20))
	if err != nil {
		return "", err
	}
	sum := fmt.Sprintf("%x", sha256.Sum256(b))
	expected, err := os.ReadFile(path + ".sha256")
	if err != nil || strings.TrimSpace(string(expected)) != sum {
		return "", fmt.Errorf("checksum mismatch for %s", path)
	}
	return sum, json.Unmarshal(b, out)
}
func loadModel(path string) (*Model, error) {
	m := new(Model)
	sum, err := artifact(path, m)
	if err != nil {
		return nil, err
	}
	m.fingerprint = sum
	bad := errors.New("incompatible encoder artifact")
	n, d := len(m.Vocab), len(m.Mean)
	if m.Version != "lsa-1" || m.Token != tokens.String() || m.Normalization != "raw-tf/smooth-idf/l2/svd/l2" || n == 0 || len(m.IDF) != n || len(m.Projection) != n || d < 2 || d > 128 || len(m.Axes) != 2 || len(m.Centroids) < 1 || len(m.Centroids) > 128 {
		return nil, bad
	}
	seen := make([]bool, n)
	for w, i := range m.Vocab {
		if i < 0 || i >= n || seen[i] || m.IDF[i] < 1 || w == "" {
			return nil, bad
		}
		seen[i] = true
	}
	for _, rows := range [][][]float32{m.Projection, m.Axes, m.Centroids, {m.Mean}} {
		for _, v := range rows {
			if !validVector(v, d) {
				return nil, bad
			}
		}
	}
	return m, nil
}

var tokens = regexp.MustCompile("[A-Za-z0-9]+")

func tokenize(s string) []string {
	words := tokens.FindAllString(s, -1)
	for i, w := range words {
		words[i] = strings.ToLower(w)
	}
	return words
}
func dot(a, b []float32) float32 {
	var s float32
	for i, x := range a {
		s += x * b[i]
	}
	return s
}
func dist2(a, b []float32) float32 {
	var s float32
	for i, x := range a {
		z := x - b[i]
		s += z * z
	}
	return s
}
func validVector(v []float32, d int) bool {
	if len(v) != d {
		return false
	}
	for _, x := range v {
		if !(x >= -1.001 && x <= 1.001) {
			return false
		}
	}
	return true
}
func norm(x []float32) float32 { return float32(math.Sqrt(float64(dot(x, x)))) }
func (m *Model) encode(s string) []float32 {
	v := make([]float32, len(m.Mean))
	// Both L2 normalizations collapse to one after the linear projection.
	for _, w := range tokenize(s) {
		if i, ok := m.Vocab[w]; ok {
			for j, x := range m.Projection[i] {
				v[j] += x * m.IDF[i]
			}
		}
	}
	if n := norm(v); n > 0 {
		for i := range v {
			v[i] /= n
		}
	}
	return v
}
func (m *Model) point(v []float32) [2]float32 {
	var p [2]float32
	for i, a := range m.Axes {
		p[i] = dot(a, v) - dot(a, m.Mean)
	}
	return p
}

type Doc struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Text     string   `json:"text"`
	Category string   `json:"category"`
	Source   string   `json:"source"`
	Tags     []string `json:"tags"`
}

func (d Doc) content() string { return d.Title + " " + d.Text }

var validID = regexp.MustCompile("^[A-Za-z0-9_-]{1,64}$")

func (d Doc) validate() error {
	if !validID.MatchString(d.ID) {
		return errors.New("id requires 1–64 letters, digits, underscores or hyphens")
	}
	for _, f := range []struct {
		name, s string
		limit   int
	}{{"title", d.Title, 160}, {"text", d.Text, 8192}, {"category", d.Category, 80}, {"source", d.Source, 80}} {
		if strings.TrimSpace(f.s) == "" || len(f.s) > f.limit || strings.ContainsRune(f.s, 0) {
			return fmt.Errorf("%s is required (up to %d bytes)", f.name, f.limit)
		}
	}
	if !tokens.MatchString(d.Text) {
		return errors.New("text needs an ASCII word or number")
	}
	if len(d.Tags) > 12 {
		return errors.New("at most 12 tags")
	}
	for _, t := range d.Tags {
		if strings.TrimSpace(t) == "" || len(t) > 40 {
			return errors.New("tags must be 1–40 bytes")
		}
	}
	return nil
}

type Filter struct {
	Category string `json:"category"`
	Source   string `json:"source"`
	Tag      string `json:"tag"`
}

func (f Filter) match(d Doc) bool {
	if f.Category != "" && f.Category != d.Category || f.Source != "" && f.Source != d.Source {
		return false
	}
	if f.Tag == "" {
		return true
	}
	for _, t := range d.Tags {
		if t == f.Tag {
			return true
		}
	}
	return false
}

type Query struct {
	Query  string `json:"query"`
	Mode   string `json:"mode"`
	Metric string `json:"metric"`
	K      int    `json:"k"`
	Probe  int    `json:"nprobe"`
	Filter
}
type Hit struct {
	Doc
	Score       float64 `json:"score"`
	Cluster     int     `json:"cluster"`
	KeywordRank int     `json:"keywordRank,omitempty"`
	VectorRank  int     `json:"vectorRank,omitempty"`
}
type Result struct {
	Hits       []Hit      `json:"hits"`
	Candidates int        `json:"candidates"`
	Elapsed    float64    `json:"ms"`
	Unknown    bool       `json:"unknown"`
	Point      [2]float32 `json:"point"`
}
type item struct {
	id    int
	score float64
}
type ranking []item

func better(a, b item) bool { return a.score > b.score || a.score == b.score && a.id < b.id }

// Bounded worst-first binary heap. IDs are in lexical order.
func (h *ranking) offer(x item, k int) {
	a := *h
	if len(a) < k {
		i := len(a)
		a = append(a, x)
		for i > 0 {
			p := (i - 1) / 2
			if !better(a[p], x) {
				break
			}
			a[i] = a[p]
			i = p
		}
		a[i] = x
		*h = a
		return
	}
	if !better(x, a[0]) {
		return
	}
	i := 0
	for j := 1; j < len(a); j = 2*i + 1 {
		if j+1 < len(a) && better(a[j], a[j+1]) {
			j++
		}
		if !better(x, a[j]) {
			break
		}
		a[i] = a[j]
		i = j
	}
	a[i] = x
}
func (h ranking) sorted() ranking {
	sort.Slice(h, func(i, j int) bool { return better(h[i], h[j]) })
	return h
}

type IVF struct {
	vectors, centers [][]float32
	lists            [][]int
	membership       []int
}

func buildIVF(vectors, centers [][]float32) *IVF {
	idx := &IVF{vectors, centers, make([][]int, len(centers)), make([]int, len(vectors))}
	for i, v := range vectors {
		idx.membership[i] = -1
		if norm(v) == 0 {
			continue
		}
		best, c := float32(math.MaxFloat32), 0
		for j, u := range centers {
			if d := dist2(v, u); d < best {
				best = d
				c = j
			}
		}
		idx.lists[c] = append(idx.lists[c], i)
		idx.membership[i] = c
	}
	return idx
}
func (idx *IVF) search(v []float32, k, probe int, metric string, accept func(int) bool) (ranking, int) {
	h := make(ranking, 0, k)
	n := 0
	visit := func(i int) {
		if idx.membership[i] < 0 || accept != nil && !accept(i) {
			return
		}
		n++
		u := idx.vectors[i]
		score := float64(dot(v, u))
		if metric == "euclidean" {
			score = -math.Sqrt(float64(dist2(v, u)))
		}
		h.offer(item{i, score}, k)
	}
	if probe == 0 {
		for i := range idx.vectors {
			visit(i)
		}
	} else {
		nearest := make(ranking, 0, probe)
		for i, c := range idx.centers {
			nearest.offer(item{i, -float64(dist2(v, c))}, probe)
		}
		for _, c := range nearest {
			for _, i := range idx.lists[c.id] {
				visit(i)
			}
		}
	}
	return h.sorted(), n
}

type Index struct {
	*IVF
	model    *Model
	docs     []Doc
	postings map[string]map[int]int
	lengths  []int
	average  float64
}

func build(m *Model, docs []Doc, v [][]float32) *Index {
	idx := &Index{buildIVF(v, m.Centroids), m, docs, make(map[string]map[int]int), make([]int, len(docs)), 0}
	for i, d := range docs {
		words := tokenize(d.content())
		idx.lengths[i] = len(words)
		idx.average += float64(len(words))
		for _, w := range words {
			if idx.postings[w] == nil {
				idx.postings[w] = map[int]int{}
			}
			idx.postings[w][i]++
		}
	}
	if len(docs) > 0 {
		idx.average /= float64(len(docs))
	}
	return idx
}
func (idx *Index) keyword(q Query, k int) (ranking, int) {
	scores := map[int]float64{}
	seen := map[string]bool{}
	for _, w := range tokenize(q.Query) {
		if seen[w] {
			continue
		}
		seen[w] = true
		p := idx.postings[w]
		idf := math.Log(1 + (float64(len(idx.docs)-len(p))+.5)/(float64(len(p))+.5))
		for i, count := range p {
			if !q.match(idx.docs[i]) {
				continue
			}
			tf := float64(count)
			scores[i] += idf * tf * 2.2 / (tf + 1.2*(.25+.75*float64(idx.lengths[i])/idx.average))
		}
	}
	h := make(ranking, 0, k)
	for i, s := range scores {
		h.offer(item{i, s}, k)
	}
	return h.sorted(), len(scores)
}
func (idx *Index) run(q Query) Result {
	start := time.Now()
	v := idx.model.encode(q.Query)
	r := Result{Hits: []Hit{}, Unknown: norm(v) == 0, Point: idx.model.point(v)}
	var kw, vec, h ranking
	depth := q.K
	if q.Mode == "hybrid" {
		depth = max(100, depth)
	}
	if q.Mode == "keyword" || q.Mode == "hybrid" {
		kw, r.Candidates = idx.keyword(q, depth)
		h = kw
	}
	if q.Mode != "keyword" && !r.Unknown {
		probe := 0
		if q.Mode == "ivf" {
			probe = q.Probe
		}
		var accept func(int) bool
		if q.Filter != (Filter{}) {
			accept = func(i int) bool { return q.match(idx.docs[i]) }
		}
		vec, r.Candidates = idx.search(v, depth, probe, q.Metric, accept)
		h = vec
	}
	ranks := map[int][2]int{}
	for j, list := range []ranking{kw, vec} {
		for i, x := range list {
			a := ranks[x.id]
			a[j] = i + 1
			ranks[x.id] = a
		}
	}
	if q.Mode == "hybrid" {
		h = make(ranking, 0, q.K)
		for id, a := range ranks {
			score := 0.
			for _, rank := range a {
				if rank > 0 {
					score += 1 / float64(60+rank)
				}
			}
			h.offer(item{id, score}, q.K)
		}
		h.sorted()
	}
	for _, x := range h {
		a := ranks[x.id]
		score := x.score
		if q.Metric == "euclidean" && (q.Mode == "ivf" || q.Mode == "exact") {
			score = -score
		}
		r.Hits = append(r.Hits, Hit{idx.docs[x.id], score, idx.membership[x.id], a[0], a[1]})
	}
	r.Elapsed = ms(start)
	return r
}
func ms(start time.Time) float64 { return float64(time.Since(start)) / 1e6 }
