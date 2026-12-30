# <img src="web/mark.svg" width="40" alt=""> RecallGrid

**Find Meaning, Not Just Matches.**  ·  Local vector search laboratory  ·  v1.0.0

How much work can a search engine skip before it misses useful results? RecallGrid lets you see the candidate lists, rankings and measured trade-offs behind a query. It implements exact top-K, inverted file search (IVF), BM25 and reciprocal rank fusion in Go. Python trains the encoder offline. The running application needs neither a Python service nor an external embedding API.

![Search Studio with a hybrid ranking, component ranks and PCA preview](docs/screenshots/studio.png)

## Start locally

Use Go 1.23 or later with CGO enabled and a C compiler. Run these commands from the repository root. The first build may fetch the Go SQLite driver.

```sh
go build -o recallgrid .
./recallgrid
```

Open [127.0.0.1:8787](http://127.0.0.1:8787). The first start seeds `recallgrid.db` from the checked-in corpus. Subsequent starts use SQLite, including any deletions. Stop with Ctrl+C. For a separate experiment, run `./recallgrid -db experiment.db -port 8788`. Keep the `data/` and `benchmarks/` directories beside the working directory's executable. The browser assets are embedded during the build.

## Try the experiment

1. In **Search Studio**, search for *Slow database queries after migration*. Switch between keyword, exact vector and hybrid rankings. Use Compare to see why the top result changes. Click a title to inspect its source, tags, list and vector.
2. In **Index Laboratory**, move nprobe from 1 to 4 to 8. With the original collection, this query recovered 2, 9 and 10 of the exact top 10 while scoring 20, 89 and 229 vectors. Full probing scores all 2,048. Change the query to see how much these numbers vary.
3. In **Vector Observatory**, hover over a point, toggle centroid squares, isolate an IVF list or click a document. The two PCA axes only control the display.
4. In **Document Vault**, add a record with ID `demo`, title *VPN tunnel*, text *junipertest remote access*, category *IT support* and source *Manual*. Search for `junipertest` in keyword mode. Restart the app and check again. Delete the record and verify it stays gone after another restart.
5. In **Retrieval Evaluation**, switch between text and numerical results. Inspect hybrid misses, rerun the frozen text evaluation and download JSON.

For a self-cleaning API demonstration that also restarts the executable twice, run `python3 -m pipeline.demo` after building. It uses the standard library and a temporary database.

![Keyword and exact vector rankings](docs/screenshots/comparison.png)

## How the engine works

```text
Synthetic documents → sparse TF-IDF → TruncatedSVD → L2 normalization
                                           ↓
                         MiniBatchKMeans centroids + PCA display axes
                                           ↓
Portable model → Go encoder → SQLite records and float32 vectors
                                  ↓
             immutable snapshot of vectors, IVF lists and BM25 postings
                                  ↓
                 bounded HTTP API → five browser workspaces
```

- **2,048 documents** span eight domains and 32 topics. The encoder weights words by frequency and rarity, projects 537 terms onto 64 latent axes, then scales vectors to unit length. This form of latent semantic analysis learns from co-occurrence in this corpus. Its vocabulary is fixed.
- **Exact search** scores every eligible vector. Cosine similarity equals the dot product for these unit vectors. A bounded heap selects the best K with stable ID tie-breaking.
- **IVF** groups vectors around 64 learned centers. nprobe sets how many nearby lists to examine. Filtering can leave few candidates in those lists. Increasing nprobe can recover neighbors at extra cost.
- **BM25** uses term frequency, rarity and length normalization. **Hybrid** rewards high ranks in either exact vector or keyword retrieval using reciprocal rank fusion. The studio exposes component ranks.
- **Persistence** uses SQLite transactions and an atomic in-memory snapshot swap. Rebuilding reconstructs lists and postings with the existing model. Retraining changes the model and requires a separate database.

![Interactive document projection and centroid overlay](docs/screenshots/observatory.png)

## What the measurements show

The numerical workload has 25,000 normalized 64-dimensional vectors and 100 independent queries. These single-worker results measure the Go search kernel.

| Search | Mean candidates | Recall@10 vs exact | Median | P95 | Queries/s |
|---|---:|---:|---:|---:|---:|
| Exact | 25,000 | 100% | 3.661 ms | 4.601 ms | 282 |
| IVF 4 | 1,727 | 63.8% | 0.516 ms | 0.993 ms | 1,757 |
| IVF 8 | 3,455 | 75.3% | 0.821 ms | 1.573 ms | 1,103 |
| IVF 32 | 13,377 | 94.8% | 4.493 ms | 6.816 ms | 215 |
| IVF 64 | 25,000 | 100% | 11.288 ms | 15.801 ms | 90 |

Exact search beat the high-probe configurations here. The [benchmark report](benchmarks/README.md) covers both worker counts, index build costs and timing boundaries. [Raw observations and per-query scores](benchmarks/results.json) are included.

**Text retrieval** uses 96 held-out queries. IVF at eight probes matched 93.5% of exact neighbors on average under the [empty-result convention](docs/RETRIEVAL_EVALUATION.md). Against synthetic topic labels, precision@10 was 61.9% for keyword, 62.9% for exact vector and 62.7% for hybrid. Each measures a different property from ANN agreement. These labels are a proxy for usefulness, with no human relevance study.

![Recall and latency sweep for one live text search](docs/screenshots/sweep.png)

## Reproduce and verify

Python 3.12 is used for retraining, tests and numerical workload generation. Normal startup uses the included artifacts.

```sh
python3.12 -m venv .venv
. .venv/bin/activate
python -m pip install -r requirements.txt
export OPENBLAS_NUM_THREADS=2 OMP_NUM_THREADS=2 MKL_NUM_THREADS=2 GOMAXPROCS=2
python -m pip check
python -m pytest -q
ruff check pipeline
ruff format --check pipeline
test -z "$(gofmt -l *.go)"
go mod verify
go vet ./...
go test ./...
go test -race ./...
go build -o recallgrid .
```

To regenerate the model in a separate working copy, run `python -m pipeline.train --dimensions 64 --clusters 64`. This replaces the model, corpus, judgments and parity fixtures. Numerical library differences can change model fingerprints. Start with an unused `-db` filename and regenerate benchmarks for the new model. Existing databases remain tied to their original encoder.

## Further reading

- [Architecture, API, import formats and operational limits](docs/ARCHITECTURE.md)
- [Vector search and ranking math](docs/VECTOR_SEARCH_METHODOLOGY.md)
- [Relevance judgments, evaluation and failure cases](docs/RETRIEVAL_EVALUATION.md)
- [Benchmark reproduction](benchmarks/README.md) · [Gallery](docs/screenshots/) · [Portfolio notes](docs/PORTFOLIO.md)
- [Release notes](docs/RELEASE-v1.0.0.md) · [Changelog](CHANGELOG.md)

This is a bounded, single-process research application. Its ASCII tokenizer, synthetic templates, small vocabulary and snapshot rebuilds constrain generalization and write throughput. Novel terms remain searchable through BM25. Future experiments could add human judgments, larger diverse corpora, incremental posting updates and a measured graph-based index.
