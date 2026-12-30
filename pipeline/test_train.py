import gzip
import hashlib
import json
import math

import numpy as np
import pytest
from sklearn.metrics import ndcg_score
from sklearn.metrics.pairwise import pairwise_distances_argmin
from threadpoolctl import threadpool_limits

from .train import build, content, corpus, fit, numerical, tokenize, validate


def test_corpus():
    docs, qs = corpus()
    assert (docs, qs) == corpus()
    assert len(docs) == len({d["id"] for d in docs}) == 2048
    assert len(qs) == len({q["query"] for q in qs}) == 96
    for key, value in [
        ("id", "bad/"),
        ("tags", [""]),
        ("text", " "),
        ("title", "a" * 161),
    ]:
        with pytest.raises(ValueError):
            validate({**docs[0], key: value})
    assert tokenize("ÉMD_5 a.B! KABC ö") == ["md", "5", "a", "b", "abc"]
    assert tokenize("") == []


def test_pipeline():
    docs = corpus()[0][::16]
    with threadpool_limits(limits=2):
        model, tf, svd, v, km = fit(docs, 8, 6)
        x = tf.transform(map(content, docs))
        assert x.shape[1] == len(model["vocab"]) and x.nnz < np.prod(x.shape)
        assert np.allclose(x.multiply(x).sum(axis=1), 1)
        df = (x > 0).sum(axis=0)
        assert np.allclose(tf.idf_, 1 + np.log((1 + len(docs)) / (1 + df)))
        assert v.shape == (128, 8)
        assert np.allclose(np.linalg.norm(v, axis=1), 1)
        assert np.allclose(
            x @ np.array(model["projection"]), svd.transform(x), atol=1e-6
        )
        assert np.array_equal(
            km.labels_, pairwise_distances_argmin(v, km.cluster_centers_)
        )


def test_export(tmp_path, monkeypatch):
    from . import train

    docs, qs = corpus()
    monkeypatch.setattr(train, "corpus", lambda: (docs[::16], qs))
    with threadpool_limits(limits=2):
        build(tmp_path, 8, 6)
    raw = gzip.decompress((tmp_path / "model.json.gz").read_bytes())
    assert (
        hashlib.sha256(raw).hexdigest()
        == (tmp_path / "model.sha256").read_text().strip()
    )
    assert np.shape(json.loads(raw)["centroids"]) == (6, 8)


def test_workload(tmp_path):
    a, b = tmp_path / "a", tmp_path / "b"
    with threadpool_limits(limits=2):
        for file in [a, b]:
            numerical(file, 300, 12)
    assert a.read_bytes() == b.read_bytes()
    arr = np.fromfile(a, dtype="<f4").reshape(-1, 64)
    assert len(arr) == 376
    assert np.allclose(np.linalg.norm(arr[:312], axis=1), 1)


def test_metrics():
    # Independent binary gain reference for TestMetrics in Go.
    expected = (1 / math.log2(3)) / (1 + 1 / math.log2(3))
    assert ndcg_score([[0, 1, 0, 1]], [[4, 3, 2, 1]], k=2) == pytest.approx(expected)
