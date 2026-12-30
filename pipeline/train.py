"""Build the demonstration corpus and portable LSA model."""

import argparse
import gzip
import hashlib
import json
import random
import re
from pathlib import Path

import numpy as np
from sklearn.cluster import MiniBatchKMeans
from sklearn.decomposition import PCA, TruncatedSVD
from sklearn.feature_extraction.text import TfidfVectorizer
from sklearn.preprocessing import normalize
from threadpoolctl import threadpool_limits

TOKEN = "[A-Za-z0-9]+"
SEED = 411


def tokenize(text):
    return [word.lower() for word in re.findall(TOKEN, text)]


def validate(doc):
    for key, limit in dict(id=64, title=160, text=8192, category=80, source=80).items():
        value = doc[key]
        if (
            not isinstance(value, str)
            or not value.strip()
            or len(value.encode()) > limit
        ):
            raise ValueError(key)
    if not re.fullmatch("[a-zA-Z0-9_-]+", doc["id"]) or not tokenize(doc["text"]):
        raise ValueError("invalid id or content")
    tags = doc["tags"]
    if (
        not isinstance(tags, list)
        or len(tags) > 12
        or any(
            not isinstance(t, str) or not t.strip() or len(t.encode()) > 40
            for t in tags
        )
    ):
        raise ValueError("tags")


def corpus():
    rng = random.Random(SEED)
    docs, queries = [], []
    contexts = [
        "after the migration",
        "during peak hours",
        "at the east branch",
        "after a manual change",
        "on the night shift",
        "during monthly reporting",
        "at the regional office",
        "following a service interruption",
    ]
    observations = [
        "The issue affects only one team.",
        "Reports came in from three locations.",
        "The first attempt worked, but the next two failed.",
        "The previous shift recorded no exceptions.",
        "A similar case was closed last week.",
        "The issue appeared twice in the last hour.",
        "No other services appear to be affected.",
        "The alert cleared briefly and then returned.",
    ]
    follow = [
        "Log the result before handover.",
        "If the problem persists, escalate with timestamps.",
        "Compare against the same period yesterday.",
        "Request confirmation from the original reporter.",
        "Keep the case open until Friday.",
        "Document any change in the shared register.",
    ]
    sources = ["Field notes", "Runbook", "Incident log", "Team handbook"]
    for line in Path(__file__).with_name("topics.txt").read_text().splitlines():
        if line.startswith("["):
            category = line[1:-1]
            continue
        tag, symptoms, actions, questions = line.split("|")
        a, b = symptoms.split(";"), actions.split(";")
        ids = []
        for i in range(64):
            x, y, z = i % 4, (i // 4) % 4, i // 16
            context = contexts[(x * 3 + y + 2 * z) % 8]
            other = rng.choice([v for v in a if v != a[x]])
            second = rng.choice([v for v in b if v != b[y]])
            obs = rng.choice(observations)
            title = [
                f"{a[x]} {context}",
                f"{a[x]} — {b[y].capitalize()}",
                f"{a[x]} {context} · case review",
                f"How to {b[y]} {context}",
            ][z]
            text = [
                f"We observed {a[x].lower()} {context}. {obs} The team will {b[y]} and {second}.",
                f"For {other.lower()} {context}, first {b[y]}. If you see {a[x].lower()}, {second}.",
                f"{obs} The initial report described {other.lower()}. Investigation confirmed {a[x].lower()}. Next steps include a check to {b[y]}.",
                f"{a[x]} can look like {other.lower()}. Before you {b[y]}, {second}.",
            ][z]
            if rng.random() < 0.65:
                text += " " + rng.choice(follow)
            key = f"RG-{len(docs) + 1001}"
            ids.append(key)
            doc = dict(
                id=key,
                title=title,
                text=text,
                category=category,
                tags=[tag, ["triage", "procedure", "review", "guide"][z]],
                source=sources[z],
            )
            validate(doc)
            docs.append(doc)
        for q in questions.split(";"):
            queries.append(dict(query=q, relevant=ids))
    return docs, queries


def content(doc):
    return doc["title"] + " " + doc["text"]


def fit(docs, dims, clusters):
    tf = TfidfVectorizer(
        tokenizer=tokenize, token_pattern=None, lowercase=False, dtype=np.float32
    )
    sparse = tf.fit_transform(map(content, docs))
    svd = TruncatedSVD(n_components=dims, random_state=SEED, n_iter=7)
    svd.fit(sparse)
    vectors = normalize(svd.transform(sparse))
    km = MiniBatchKMeans(
        n_clusters=clusters, n_init=3, batch_size=512, random_state=SEED
    ).fit(vectors)
    pca = PCA(n_components=2, random_state=SEED).fit(vectors)
    model = dict(
        version="lsa-1",
        token=TOKEN,
        normalization="raw-tf/smooth-idf/l2/svd/l2",
        vocab=tf.vocabulary_,
        idf=tf.idf_.tolist(),
        projection=svd.components_.T.tolist(),
        centroids=km.cluster_centers_.tolist(),
        axes=pca.components_.tolist(),
        mean=pca.mean_.tolist(),
    )
    return model, tf, svd, vectors, km


def build(out, dims=64, clusters=64):
    docs, queries = corpus()
    model, tf, svd, _, _ = fit(docs, dims, clusters)
    cases = [
        queries[0]["query"],
        "DNS dns. DNS_CACHE + lookup",
        "café Ａb 42",
        "未知",
        "",
        content(docs[9]),
        "Slow database query after migration",
    ]
    expected = normalize(svd.transform(tf.transform(cases)))
    fixtures = [dict(text=t, vector=v.tolist()) for t, v in zip(cases, expected)]
    out.mkdir(exist_ok=True)
    for name, obj in [
        ("model", model),
        ("documents", docs),
        ("queries", queries),
        ("parity", fixtures),
    ]:
        raw = json.dumps(
            obj, default=int, separators=(",", ":"), allow_nan=False
        ).encode()
        (out / (name + ".json.gz")).write_bytes(gzip.compress(raw, mtime=0))
        (out / (name + ".sha256")).write_text(hashlib.sha256(raw).hexdigest() + "\n")


def numerical(path, n=25000, count=100):
    rng = np.random.default_rng(SEED)
    centers = normalize(rng.standard_normal((80, 64), dtype=np.float32))

    def sample(size):
        v = rng.standard_normal((size, 64), dtype=np.float32)
        half = size // 2
        v[:half] += centers[rng.integers(80, size=half)] * 6
        return normalize(v)

    v, q = sample(n), sample(count)
    km = MiniBatchKMeans(
        n_clusters=64, n_init=2, batch_size=1024, random_state=SEED
    ).fit(v)
    with open(path, "wb") as f:
        for arr in [v, q, km.cluster_centers_]:
            arr.astype("<f4").tofile(f)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--numeric")
    parser.add_argument("--clusters", type=int, choices=range(32, 129), default=64)
    parser.add_argument("--dimensions", type=int, choices=[64, 96, 128], default=64)
    args = parser.parse_args()
    with threadpool_limits(limits=2):
        if args.numeric:
            numerical(args.numeric)
        else:
            build(Path("data"), args.dimensions, args.clusters)
