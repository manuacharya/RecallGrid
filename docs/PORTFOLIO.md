# Portfolio notes

## Project summary

RecallGrid is a local retrieval laboratory. Its central experiment asks how many candidates an inverted file index can skip before it loses neighbors, then independently measures whether the neighbors match the intended topic.

## Evidence-based résumé bullets

- Implemented exact heap-based top-K, IVF, BM25 and reciprocal rank fusion in Go with SQLite-backed index reconstruction and race-tested concurrent queries.
- Trained a sparse TF-IDF and 64-dimensional LSA encoder on 2,048 synthetic documents and verified Python-to-Go encoding within 0.00002 per coordinate.
- Measured 0.821 ms median latency at 75.3% recall@10 with eight IVF probes versus 3.661 ms for exact search on 25,000 synthetic vectors in a single-worker run.
- Compared three text retrieval methods across 96 held-out queries and built five interactive views for inspecting rankings, vectors, mutations and errors.

Evidence includes the [recorded run](../benchmarks/results.json), [measurement boundaries](../benchmarks/README.md), [tests](../engine_test.go) and [browser gallery](screenshots/).

## Interview discussion

- Explain why a bounded heap is useful when K is much smaller than the eligible collection. How do ID ties affect full-probe equivalence?
- Derive the relationship between dot product and Euclidean distance on the unit sphere. What happens for unknown words?
- Discuss centroid pruning, selective filters, memory locality and why probing every list can cost more than scanning.
- Trace a duplicate in the last row of an import through rollback. What can a concurrent query observe?
- Explain how perfect ANN recall can coexist with a complete relevance miss, then use an out-of-vocabulary example.
- Propose a migration to a newly trained encoder and a separate human-labeled test set. Which measurements would justify the change?
