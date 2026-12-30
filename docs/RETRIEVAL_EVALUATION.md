# Interpreting the retrieval experiments

## Does IVF recover the exact neighbors?

For each query, compute exact cosine top 10 and intersect its IDs with the IVF top 10. Divide by the actual number of eligible exact hits, which can be less than 10. Empty versus empty counts as agreement of 1, while empty versus nonempty counts as 0. This convention rewards correct empty outputs. It says nothing about whether the query was useful.

All 96 text queries are included. *Why are packets disappearing* and *box arrived torn* have zero vocabulary coverage. At nprobe 8 the mean was 93.54% including those two empty matches and about 93.40% among the 94 encodable queries. At 64 lists every result matched. The numerical experiment has a different distribution and achieved 75.30% at nprobe 8. Avoid transferring a probe setting between workloads without measuring it.

## Does the ranking find the intended topic?

Each of the 32 topics defines three separately authored questions and 64 relevant document IDs. The remaining records count as irrelevant for that question. Queries include paraphrases, ambiguous language and competing terms. The training input excludes questions, labels, IDs, categories and tags. This holds out query text while fitting the representation to the searchable collection.

The evaluator uses the complete original seed even if the user changes the vault. It measures BM25, exact vector and hybrid retrieval with binary judgments and no metadata filters. For each query at K=10 it computes the following values.

- **Precision** divides relevant hits by 10, treating unfilled positions as misses.
- **Recall** divides relevant hits by 64. Even ten correct results cover at most 15.625% of the topic.
- **Reciprocal rank** is one over the first relevant rank, or zero if none appears. MRR is its mean.
- **nDCG** gives a relevant item at rank r a gain of 1/log₂(r+1). Divide total gain by the ideal gain for up to 10 relevant items.

| Method | Precision@10 | Recall@10 | MRR@10 | nDCG@10 |
|---|---:|---:|---:|---:|
| Keyword | 0.6188 | 0.0967 | 0.6924 | 0.6268 |
| Exact vector | 0.6292 | 0.0983 | 0.6867 | 0.6363 |
| Hybrid | 0.6271 | 0.0980 | 0.6911 | 0.6371 |

These are macro averages across questions. Each method missed entirely on 24 queries. Hybrid had the highest measured nDCG by a small margin. Exact vector led precision and BM25 led MRR. There is no statistical significance claim. Repeated templates, word overlap, identical topic sizes and binary judgments limit external validity. Several real interpretations could be useful for an ambiguous query. A human evaluation would need independent assessors, broader candidate pools and explicit treatment of disagreement.

In the application, filter **Held-out queries** to hybrid misses. Click any query to investigate it in the current collection. Changes in the live collection can explain differences from stored evaluation results. The [raw report](../benchmarks/results.json) includes per-query scores and probe curves.

![Evaluation history with measured text recall and latency](screenshots/evaluation.png)
