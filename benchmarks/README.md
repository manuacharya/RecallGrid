# Measured search performance

The [recorded run](results.json) contains one deterministic workload per experiment. Timing is machine- and load-dependent. These numbers are observations from one local run. They give no production capacity guarantee.

## Reproduce

From the repository root with the training environment active, run the following commands. The benchmark replaces `benchmarks/results.json`. Restart the application to import the new measurements into its history.

```sh
export OPENBLAS_NUM_THREADS=2 OMP_NUM_THREADS=2 MKL_NUM_THREADS=2 GOMAXPROCS=2
go build -o recallgrid .
mkdir -p .tmp
python -m pipeline.train --numeric .tmp/workload.bin
./recallgrid -benchmark .tmp/workload.bin
rm .tmp/workload.bin
```

## Numerical workload

NumPy seed 411 generates 25,000 corpus vectors and 100 separate queries with 64 float32 coordinates. Half of each sample adds six times one of 80 random unit directions to Gaussian noise. The other half uses Gaussian noise alone. Both are normalized. Offline MiniBatchKMeans fits 64 centers on the corpus alone. The binary file stores corpus, queries and centers in row-major little-endian order.

Go assigns vectors and constructs lists in **183.039 ms** and repeats the build in **165.133 ms**, excluding offline training. Estimated logical payload is **6,816,384 bytes** for coordinates, centers and two 64-bit indices per document. Slice overhead, reserved capacity, query buffers and allocator costs are excluded. This is not a peak memory measurement.

| Workers | nprobe | Candidates | Recall@10 | Median ms | P95 ms | Queries/s |
|---:|---:|---:|---:|---:|---:|---:|
| 1 | Exact | 25000.0 | 100.00% | 3.661 | 4.601 | 281.6 |
| 1 | 1 | 425.7 | 46.10% | 0.115 | 0.299 | 7268.5 |
| 1 | 2 | 856.8 | 53.80% | 0.200 | 0.406 | 4498.2 |
| 1 | 4 | 1727.2 | 63.80% | 0.516 | 0.993 | 1757.0 |
| 1 | 8 | 3454.5 | 75.30% | 0.821 | 1.573 | 1103.0 |
| 1 | 16 | 6886.3 | 86.60% | 1.873 | 2.923 | 510.6 |
| 1 | 32 | 13377.4 | 94.80% | 4.493 | 6.816 | 214.5 |
| 1 | 64 | 25000.0 | 100.00% | 11.288 | 15.801 | 89.7 |
| 2 | Exact | 25000.0 | 100.00% | 4.477 | 10.153 | 315.8 |
| 2 | 1 | 425.7 | 46.10% | 0.283 | 1.695 | 3405.2 |
| 2 | 2 | 856.8 | 53.80% | 0.365 | 4.330 | 1788.6 |
| 2 | 4 | 1727.2 | 63.80% | 0.708 | 3.469 | 1437.0 |
| 2 | 8 | 3454.5 | 75.30% | 1.936 | 4.390 | 848.1 |
| 2 | 16 | 6886.3 | 86.60% | 4.421 | 10.655 | 331.9 |
| 2 | 32 | 13377.4 | 94.80% | 7.167 | 14.156 | 226.7 |
| 2 | 64 | 25000.0 | 100.00% | 12.080 | 26.022 | 151.6 |

The first exact run supplies the reference neighbors. Per-query times cover the Go kernel, including centroid selection for IVF. Throughput uses wall time across the batch, excluding post-hoc recall computation. Median averages the middle pair, P95 uses nearest rank. Candidate counts and agreement are arithmetic means. Two workers process alternating queries. They improved exact throughput and reduced throughput at several IVF settings. High-probe IVF took longer than sequential exact search despite scanning fewer vectors at 32 probes. List indirection and memory locality are plausible contributors. This experiment does not isolate them.

![Measured numerical search](../docs/screenshots/numeric.png)

## Text workload

Reopening SQLite, validating all 2,048 documents and reconstructing indexes took **276.168 ms** in this run. An IVF search returned identical ranked records before and after reopening. The service demo separately verifies insertions and deletions across process restarts.

| nprobe | Candidates | Recall@10 | Median ms | P95 ms | Queries/s |
|---:|---:|---:|---:|---:|---:|
| Exact | 2005.3 | 100.00% | 0.346 | 0.710 | 2587.8 |
| 1 | 40.2 | 69.27% | 0.034 | 0.088 | 23015.9 |
| 2 | 67.2 | 83.44% | 0.049 | 0.110 | 17166.9 |
| 4 | 119.0 | 91.04% | 0.077 | 0.131 | 11279.6 |
| 8 | 215.1 | 93.54% | 0.079 | 0.145 | 11979.4 |
| 16 | 452.5 | 95.94% | 0.122 | 0.228 | 7499.6 |
| 32 | 1054.4 | 98.44% | 0.226 | 0.337 | 4307.3 |
| 64 | 2005.3 | 100.00% | 0.333 | 0.708 | 2585.9 |

Text timings include tokenization, encoding, ranking and hit assembly. Single-worker throughput divides query count by summed search duration. No HTTP, disk or browser timing is included. Two of 96 queries had no known words, produced zero candidates and matched the empty reference. See [evaluation design](../docs/RETRIEVAL_EVALUATION.md).
