package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"sync"
	"time"
)

type Judgment struct {
	Query    string
	Relevant []string
}
type Scores struct {
	Precision float64 `json:"precision"`
	Recall    float64 `json:"recall"`
	MRR       float64 `json:"mrr"`
	NDCG      float64 `json:"ndcg"`
}

func (s *Scores) add(x Scores, n float64) {
	s.Precision += x.Precision / n
	s.Recall += x.Recall / n
	s.MRR += x.MRR / n
	s.NDCG += x.NDCG / n
}
func relevance(hits []Hit, ids []string, k int) Scores {
	relevant := map[string]bool{}
	for _, id := range ids {
		relevant[id] = true
	}
	var s Scores
	ideal := 0.
	for i := 0; i < k; i++ {
		gain := 1 / math.Log2(float64(i+2))
		if i < len(relevant) {
			ideal += gain
		}
		if i < len(hits) && relevant[hits[i].ID] {
			s.Precision += 1 / float64(k)
			s.Recall += 1 / float64(len(relevant))
			if s.MRR == 0 {
				s.MRR = 1 / float64(i+1)
			}
			s.NDCG += gain
		}
	}
	if ideal > 0 {
		s.NDCG /= ideal
	}
	return s
}
func overlap(a, b ranking) float64 {
	if len(a) == 0 {
		if len(b) == 0 {
			return 1
		}
		return 0
	}
	count := 0
	for _, x := range a {
		for _, y := range b {
			if x.id == y.id {
				count++
				break
			}
		}
	}
	return float64(count) / float64(len(a))
}

type Measurement struct {
	Probe      int     `json:"probe"`
	Workers    int     `json:"workers"`
	Median     float64 `json:"median"`
	P95        float64 `json:"p95"`
	QPS        float64 `json:"qps"`
	Recall     float64 `json:"recall"`
	Candidates float64 `json:"candidates"`
}

func measure(probe, workers int, times, recalls []float64, candidates []int, elapsed float64) Measurement {
	sort.Float64s(times)
	n := len(times)
	m := Measurement{Probe: probe, Workers: workers, Median: (times[(n-1)/2] + times[n/2]) / 2, P95: times[int(math.Ceil(.95*float64(n)))-1], QPS: float64(n) * 1000 / elapsed}
	for i, r := range recalls {
		m.Recall += r
		m.Candidates += float64(candidates[i])
	}
	m.Recall /= float64(n)
	m.Candidates /= float64(n)
	return m
}

type Detail struct {
	Query  string            `json:"query"`
	Modes  map[string]Scores `json:"modes"`
	Recall map[int]float64   `json:"recall"`
}
type Evaluation struct {
	K     int               `json:"k"`
	Count int               `json:"count"`
	Modes map[string]Scores `json:"modes"`
	Cases []Detail          `json:"cases"`
	Curve []Measurement     `json:"curve"`
}

func probes(n int) []int {
	p := []int{0}
	for i := 1; i < n; i *= 2 {
		p = append(p, i)
	}
	return append(p, n)
}
func evaluate(idx *Index, qs []Judgment, k int) Evaluation {
	e := Evaluation{K: k, Count: len(idx.docs), Modes: map[string]Scores{}}
	n := len(qs)
	truth := make([]ranking, n)
	for i, j := range qs {
		d := Detail{j.Query, map[string]Scores{}, map[int]float64{}}
		for _, mode := range []string{"keyword", "exact", "hybrid"} {
			r := idx.run(Query{Query: j.Query, Mode: mode, K: k})
			a := relevance(r.Hits, j.Relevant, k)
			d.Modes[mode] = a
			avg := e.Modes[mode]
			avg.add(a, float64(n))
			e.Modes[mode] = avg
			if mode == "exact" {
				truth[i] = ids(idx, r)
			}
		}
		e.Cases = append(e.Cases, d)
	}
	for _, p := range probes(len(idx.lists)) {
		times, rec, cand := make([]float64, n), make([]float64, n), make([]int, n)
		elapsed := 0.
		for i, j := range qs {
			mode := "ivf"
			if p == 0 {
				mode = "exact"
			}
			r := idx.run(Query{Query: j.Query, Mode: mode, K: k, Probe: p})
			times[i] = r.Elapsed
			elapsed += r.Elapsed
			cand[i] = r.Candidates
			rec[i] = overlap(truth[i], ids(idx, r))
			e.Cases[i].Recall[p] = rec[i]
		}
		e.Curve = append(e.Curve, measure(p, 1, times, rec, cand, elapsed))
	}
	return e
}
func ids(idx *Index, r Result) ranking {
	var out ranking
	for _, hit := range r.Hits {
		i := sort.Search(len(idx.docs), func(i int) bool { return idx.docs[i].ID >= hit.ID })
		out = append(out, item{i, hit.Score})
	}
	return out
}

type Numerical struct {
	Count      int           `json:"count"`
	Queries    int           `json:"queries"`
	Dimensions int           `json:"dimensions"`
	K          int           `json:"k"`
	Build      float64       `json:"buildMs"`
	Rebuild    float64       `json:"rebuildMs"`
	Bytes      int           `json:"payloadBytes"`
	Curve      []Measurement `json:"curve"`
}

func numerical(path string) (Numerical, error) {
	const n, q, d, c, k = 25000, 100, 64, 64, 10
	var out Numerical
	f, err := os.Open(path)
	if err != nil {
		return out, err
	}
	defer f.Close()
	buf := make([]float32, (n+q+c)*d)
	if err = binary.Read(f, binary.LittleEndian, buf); err != nil {
		return out, err
	}
	arr := make([][]float32, n+q+c)
	for i := range arr {
		arr[i] = buf[i*d : (i+1)*d]
		if !validVector(arr[i], d) {
			return out, fmt.Errorf("invalid workload row %d", i)
		}
	}
	start := time.Now()
	idx := buildIVF(arr[:n], arr[n+q:])
	buildTime := ms(start)
	start = time.Now()
	idx = buildIVF(idx.vectors, idx.centers)
	out = Numerical{n, q, d, k, buildTime, ms(start), 4*(n+c)*d + 2*n*binary.Size(int64(0)), nil}
	truth := make([]ranking, q)
	for _, workers := range []int{1, 2} {
		for _, p := range probes(c) {
			times, rec, cand := make([]float64, q), make([]float64, q), make([]int, q)
			results := make([]ranking, q)
			var wg sync.WaitGroup
			start = time.Now()
			for w := 0; w < workers; w++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for i := w; i < q; i += workers {
						begin := time.Now()
						results[i], cand[i] = idx.search(arr[n+i], k, p, "cosine", nil)
						times[i] = ms(begin)
					}
				}()
			}
			wg.Wait()
			elapsed := ms(start)
			if workers == 1 && p == 0 {
				truth = results
			}
			for i := range rec {
				rec[i] = overlap(truth[i], results[i])
			}
			out.Curve = append(out.Curve, measure(p, workers, times, rec, cand, elapsed))
		}
	}
	return out, nil
}

type Report struct {
	At          string     `json:"at"`
	Fingerprint string     `json:"fingerprint"`
	Text        Evaluation `json:"text"`
	Numeric     Numerical  `json:"numeric"`
	Restart     float64    `json:"restartMs"`
	Verified    bool       `json:"verified"`
}

func baseline(m *Model, seed []Doc) *Index {
	docs := append([]Doc{}, seed...)
	sort.Slice(docs, func(i, j int) bool { return docs[i].ID < docs[j].ID })
	vectors := make([][]float32, len(docs))
	for i, d := range docs {
		vectors[i] = m.encode(d.content())
	}
	return build(m, docs, vectors)
}
func benchmark(path string, m *Model, l Limits, seed []Doc, qs []Judgment) error {
	dir, err := os.MkdirTemp("", "recallgrid-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	db := dir + "/bench.db"
	s, err := openStore(db, m, l, seed)
	if err != nil {
		return err
	}
	q := Query{Query: qs[0].Query, K: 10, Mode: "ivf", Probe: 4}
	before := s.current.Load().run(q)
	if err = s.db.Close(); err != nil {
		return err
	}
	t := time.Now()
	s, err = openStore(db, m, l, nil)
	if err != nil {
		return err
	}
	defer s.db.Close()
	r := Report{At: stamp(), Fingerprint: m.fingerprint, Restart: ms(t)}
	idx := s.current.Load()
	after := idx.run(q)
	a, _ := json.Marshal(before.Hits)
	b, _ := json.Marshal(after.Hits)
	if string(a) != string(b) || len(after.Hits) == 0 || len(idx.docs) != len(seed) {
		return fmt.Errorf("restart verification failed")
	}
	r.Verified = true
	r.Text = evaluate(idx, qs, 10)
	r.Numeric, err = numerical(path)
	if err != nil {
		return err
	}
	raw, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile("benchmarks/results.json", append(raw, '\n'), 0644)
}
