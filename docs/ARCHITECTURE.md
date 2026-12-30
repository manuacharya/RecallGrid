# Architecture and API

## Data flow

`pipeline/topics.txt` defines eight synthetic domains, each with four topics. `pipeline/train.py` combines four symptoms, four actions and four writing formats per topic. It varies context, secondary actions, observations and follow-up instructions with seed 411. Each of the 2,048 documents has a unique title and body. Records still share templates. The separate judgments list IDs for each query. Only titles and bodies enter the encoder and BM25.

The training command writes four gzip-compressed JSON artifacts with SHA-256 checksums of the uncompressed bytes. `model` holds vocabulary indices, IDF, a term-by-dimension projection, preprocessing settings, centroids, PCA mean and axes. `documents` bootstraps SQLite. `queries` defines evaluation inputs. `parity` holds Python encodings for tests. The Go loader checks checksums, model layout, dimensions and supported preprocessing. Keep these files together. Checksums detect accidental changes and do not authenticate a third-party model.

`engine.go` implements encoding, a bounded heap, IVF, BM25 postings and rank fusion. `store.go` owns SQLite. `evaluation.go` measures search and relevance. `main.go` serves HTTP and the embedded `web/` bundle. All handlers run in one process. A single service should own a database file.

## Durable state

| Table | Stored information |
|---|---|
| config | Model fingerprint, encoder version, dimensions, list count |
| docs | Unique ID, complete document JSON including metadata, packed vector, encoder version |
| builds | Last 100 builds with UTC time, operation, document count and construction duration |
| runs | Last 20 evaluation and benchmark payloads with timestamps |

Vectors are contiguous little-endian IEEE 754 float32 values in SQLite BLOBs, 256 bytes each for the shipped model. SQLite uses WAL and full synchronization. The identity of the encoder binds a database to the projection and centroids. SQLite is authoritative after initialization, including when the collection becomes empty.

Writers serialize. A batch validates and applies changes inside one transaction. Before commit, the service rereads rows in lexical ID order, checks dimensions, finiteness and bytes against a fresh encoding, and builds the next snapshot. Failure rolls back the entire transaction. Successful commit precedes atomic publication of the new pointer. A reader uses one immutable snapshot throughout a search. Existing readers can finish on the previous version. A crash after commit is recovered from SQLite at next startup. The snapshot strategy trades bounded extra memory and linear rebuild work for simple synchronization.

Rows with no vocabulary coverage retain a zero vector and list ID −1. BM25 still indexes them. The build control reconstructs assignments and postings using the deployed artifacts. Changing vocabulary or cluster geometry requires offline training, a fresh database and reimporting any additional records.

## Local HTTP contract

The service binds to `127.0.0.1:8787` by default. It checks the peer, Host, Origin and browser cross-site indicator. Keep it on loopback. There is no user authentication. JSON is used unless explicitly importing CSV.

| Method | Path | Purpose |
|---|---|---|
| GET | /api/health | Version and liveness |
| GET | /api/index | Sizes, limits, metadata choices, history |
| GET | /api/points | PCA positions, list assignments and centroids |
| POST | /api/search | Ranked hits, scores, component ranks, elapsed ms, candidates, unknown flag and query position |
| GET | /api/documents | 30 records at a time with offset, q, category, source and tag |
| GET | /api/documents/{id} | Full document, vector, encoder and cluster |
| POST | /api/documents | Create one document |
| PUT | /api/documents/{id} | Replace a document, retaining its ID |
| DELETE | /api/documents/{id} | Remove a document |
| POST | /api/import | JSON array or text/csv batch |
| POST | /api/rebuild | Reconstruct the live snapshot |
| POST | /api/evaluate | Rerun the original labeled text workload at K=10 |
| GET | /api/benchmarks | Recorded benchmark and persisted run history |

```sh
curl -s http://127.0.0.1:8787/api/search \
  -H 'Content-Type: application/json' \
  -d '{"query":"slow SQL query","mode":"ivf","metric":"cosine","k":5,"nprobe":8,"category":"Database administration"}'
```

Modes are `exact` (default), `ivf`, `keyword` and `hybrid`. Metrics are `cosine` (default), `dot` and `euclidean`. Omit metadata filters or pass exact case-sensitive values for `category`, `source` and `tag`. Combined filters use AND. Search time excludes transport and serialization. For hybrid searches with an encodable query the candidate count reports the exact vector scan. Keyword-only counts report distinct term matches.

### Import examples

```json
[{"id":"note-1","title":"Query delay","text":"Inspect the SQL plan.","category":"Database administration","source":"Notebook","tags":["sql","plan"]}]
```

```csv
id,title,text,category,source,tags
note-2,Delayed replica,Check the connection pool.,Database administration,Notebook,sql|replica
```

Use UTF-8. IDs allow 1–64 ASCII alphanumeric characters, underscores or hyphens. Required title, text, category and source have byte caps of 160, 8192, 80 and 80. Text needs an ASCII letter or digit. Provide up to 12 tags of 1–40 bytes each. CSV requires the exact header and pipe-separated tags. Use an empty final field for no tags. Duplicate IDs reject the batch with 409. Validation failures return 400, missing records 404, oversized requests 413, and saturated API capacity 429.

### Bounds

| Flag | Default | Allowed |
|---|---:|---|
| -max-query | 512 bytes | 1–4096 |
| -max-k | 50 | 1–200 |
| -max-probe | Capped at deployed list count | Positive, clipped to available lists |
| -max-docs | 6000 | 1–10000, large enough for the loaded corpus |
| -workers | 4 | 1–16 concurrent API calls |

Additional caps are 2 MiB and 500 rows per import, 12 MiB of stored document JSON, and 500,000 indexed tokens per collection. The executable uses up to two Go processors. Only one evaluation runs at a time. Numerical benchmarks run in a separate command using a temporary database. Browser evaluation uses the frozen seed collection for comparable labels.

![Document Vault](screenshots/vault.png)
