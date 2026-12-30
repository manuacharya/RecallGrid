"""Exercise the built service on a disposable SQLite file using the standard library."""

import json
import socket
import subprocess
import time
from contextlib import contextmanager
from pathlib import Path
from tempfile import TemporaryDirectory
from urllib.error import URLError
from urllib.request import Request, urlopen


@contextmanager
def service(db):
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = sock.getsockname()[1]

    def api(path, data=None, method=None):
        req = Request(
            f"http://127.0.0.1:{port}/api/" + path,
            method=method,
            data=None if data is None else json.dumps(data).encode(),
            headers={"Content-Type": "application/json"},
        )
        with urlopen(req, timeout=10) as res:
            return json.load(res)

    proc = subprocess.Popen(["./recallgrid", "-db", str(db), "-port", str(port)])
    try:
        for _ in range(100):
            if proc.poll() is not None:
                raise RuntimeError("service exited")
            try:
                if api("health")["ok"]:
                    break
            except URLError:
                time.sleep(0.1)
        else:
            raise TimeoutError("startup")
        yield api
    finally:
        proc.terminate()
        proc.wait(timeout=10)


def run(db):
    q = "Slow database queries after migration"
    marker = {"query": "junipertest", "mode": "keyword"}
    with service(db) as api:
        print("Indexed vectors", api("index")["vectors"])
        assert len(api("points")["points"]) == 2048
        for mode in ["keyword", "hybrid", "exact"]:
            r = api("search", dict(query=q, mode=mode))
            print(mode, r["hits"][0]["title"])
        truth = [h["id"] for h in r["hits"]]
        for n in [1, 4, 8, 64]:
            approx = api("search", dict(query=q, mode="ivf", nprobe=n))
            ids = [h["id"] for h in approx["hits"]]
            print(
                f"nprobe {n:2}: recall {len(set(ids) & set(truth)) / len(truth):.0%}, {approx['candidates']} candidates, {approx['ms']:.3f} ms"
            )
        assert ids == truth
        doc = dict(
            id="demo",
            title="VPN tunnel",
            text="junipertest remote access",
            source="Manual",
            category="IT support",
            tags=["vpn"],
        )
        api("documents", doc)
        assert api("search", marker)["hits"][0]["id"] == "demo"
        api("rebuild", {})
    with service(db) as api:
        assert api("search", marker)["hits"][0]["id"] == "demo"
        api("documents/demo", method="DELETE")
        assert not api("search", marker)["hits"]
    with service(db) as api:
        assert not api("search", marker)["hits"]
        assert api("index")["count"] == 2048
        print("Insertion, rebuild, deletion and both restarts verified.")


if __name__ == "__main__":
    with TemporaryDirectory() as folder:
        run(Path(folder) / "demo.db")
