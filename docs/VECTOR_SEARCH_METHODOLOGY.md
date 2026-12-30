# From words to neighbors

## A portable coordinate system

Extract maximal ASCII letter or digit sequences with `[A-Za-z0-9]+` and lowercase each match. Both implementations split before changing case. Thus `DNS_CACHE-2` yields `dns`, `cache` and `2`. Title and body are separated by one space. Metadata is excluded. There is no stemming, multilingual segmentation or learned synonym dictionary.

For term t, let tf be its count, N the document count and df the number of documents containing t. The smooth inverse document frequency is

```text
idf(t) = 1 + ln((N + 1) / (df(t) + 1))
weight(t,d) = tf(t,d) × idf(t)
```

Normalize each sparse weighted row to unit length. TruncatedSVD learns 64 orthogonal directions from the sparse training matrix. Multiplying a row by the exported projection gives latent coordinates. Normalize again after projection. The original document-term matrix stays sparse.

Go sums a term's weighted projection row once per occurrence. The first normalization multiplies every component by a common positive scalar, which disappears in the final normalization. Shared fixtures compare coordinates within **0.00002 absolute error** to allow float32 accumulation differences. Unknown terms contribute zero. An empty or punctuation-only query is invalid. Entirely unfamiliar words produce an explicit unknown flag and no vector matches.

Latent semantic analysis can group terms that appear in similar contexts. It loses order, negation structure and unseen terminology. It has no pretrained transformer knowledge.

## Exact and approximate scoring

For unit vectors x and y, cosine equals the dot product Σ xᵢyᵢ. Squared Euclidean distance equals 2 − 2(x·y). The implementation computes distance directly and returns positive distances, with smaller values ranked first. Zero vectors are excluded. Accumulation can create small discrepancies near ties.

Exact search visits every eligible vector. The worst retained hit sits at the root of a size-K heap. A better candidate replaces it in O(log K) time. Only the selected results are sorted. Equal scores favor the lexicographically smaller ID.

MiniBatchKMeans trains 64 centers on normalized document vectors. Each nonzero vector belongs to the list of its nearest center by squared Euclidean distance. At query time another bounded heap selects nprobe centers. The engine scans those lists, applies metadata filters and scores survivors with the requested metric. List selection ignores filters, so narrow filters may yield fewer than K hits. Searching every list visits every nonzero vector exactly once. The same final comparison and tie rule recover exact results.

With C centers, dimension D and M eligible candidates, centroid distances cost O(CD) and scoring costs O(MD), plus list traversal and heap work. Broad probing adds indirection and may lose to a sequential scan.

![Real cluster size distribution](screenshots/laboratory.png)

## Keyword and hybrid rankings

BM25 postings record per-document term counts. Each distinct query term contributes once. Let L be document length in tokens, A the collection mean, k₁ = 1.2 and b = 0.75.

```text
rarity = ln(1 + (N − df + 0.5) / (df + 0.5))
contribution = rarity × tf × (k₁ + 1) / (tf + k₁ × (1 − b + b × L/A))
```

The denominator limits repeated-term gains and adjusts for length. The sum is a ranking score. BM25 reflects live collection statistics, while the encoder retains its original IDF weights.

Hybrid search retrieves the first max(100, K) BM25 and exact vector results, takes their union, and sums 1/(60 + rank) for each list containing a document. Rank starts at 1. Missing ranks contribute zero. For example, ranks 1 and 3 contribute approximately 0.03227 together. This reciprocal rank fusion uses positions, avoiding assumptions about the relative scales of distances and keyword scores.

## Projection

The browser displays centered PCA coordinates computed from two exported axes. Points are colored by list, with retrieved records highlighted and outlines for centers. Axis scaling fits the display. The two-dimensional plot can collapse large distances and overlap unrelated records. All retrieval uses the original 64 coordinates.
