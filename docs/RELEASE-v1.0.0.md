# RecallGrid 1.0.0

Local release candidate for manual publication. This is the first database and artifact format.

## Included

- Eight synthetic domains, 2,048 documents and 96 separately authored queries.
- Offline TF-IDF, TruncatedSVD, MiniBatchKMeans and PCA training with portable artifacts.
- Go retrieval, transactional SQLite mutations, local REST API, five browser workspaces and JSON result export.
- [Performance evidence](../benchmarks/README.md), [screenshots](screenshots/) and [reproducible demo](../pipeline/demo.py).

Build from the repository root with `go build -o recallgrid .` and run `./recallgrid`. See [startup instructions](../README.md) for prerequisites. Use the shipped data files together. Database files are local working state and excluded from source control.

## Verification scope

Local checks cover Go formatting, module checks, vet, tests, race detection, executable build, Python dependency checks, pytest, Ruff and a real browser session. The process-level demo uses an isolated database. The CI definition is included for future hosted use. Hosted execution remains unverified.

## Limits

Designed for one local owner, bounded collections and infrequent writes. No remote authentication, distributed coordination or online training. The encoder uses ASCII terms from the synthetic corpus. Benchmarks are short local measurements. Peak benchmark RSS was not recorded. A graph index and human-labeled evaluation remain future work.
