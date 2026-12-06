#!/usr/bin/env python3
"""s9_embed_proxy.py — local embeddings stand-in for the s9 compaction e2e scenario.

Usage: s9_embed_proxy.py <upstream-base-url> <port>

Proxies every request to the real OpenAI-compatible upstream (arg 1, byte-exact,
forwarding Authorization/Content-Type) EXCEPT POSTs to a path ending in
/embeddings, which are answered locally with a deterministic pseudo-embedding
whose shared-component design gives any two inputs cosine similarity ~0.99 —
forcing the compression worker's ACCEPT path (cosine threshold 0.85, SPEC-002
§8.2) deterministically instead of gambling on a random-vector cosine.

Why this exists: the routed provider (9router) serves no /embeddings model, and
the compression pipeline resolves chat and embeddings from ONE base URL
(cmd/consensus embeddingBaseURL). The scenario reboots the server with
CONSENSUS_LLM_BASE_URL pointed here so the summarization leg stays LIVE (real
provider chat completions) while the embedding leg is a documented local
stand-in. See s9_compaction in harness-scenarios.sh for the full limitation
notes.
"""
import hashlib
import json
import math
import sys
import urllib.error
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

UPSTREAM = sys.argv[1].rstrip("/") if len(sys.argv) > 1 and sys.argv[1] else ""
PORT = int(sys.argv[2]) if len(sys.argv) > 2 else 0

# 32 shared dims (value 1.0) vs 32 noise dims (sha256-derived, scaled 0.25):
# shared energy dominates, so cos(a, b) ~= 0.99 for any two inputs.
SHARED_DIMS = 32
NOISE_DIMS = 32


def pseudo_embed(text):
    vec = [1.0] * SHARED_DIMS
    digest = hashlib.sha256(text.encode("utf-8", "replace")).digest()
    for i in range(NOISE_DIMS):
        vec.append(((digest[i % len(digest)] / 255.0) - 0.5) * 0.25)
    norm = math.sqrt(sum(v * v for v in vec)) or 1.0
    return [round(v / norm, 8) for v in vec]


class Handler(BaseHTTPRequestHandler):

    def log_message(self, fmt, *args):  # one line per request into the stub log
        sys.stderr.write("proxy: %s\n" % (fmt % args))

    def _reply(self, status, payload, ctype="application/json"):
        self.send_response(status)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)

    def _handle(self):
        length = int(self.headers.get("Content-Length") or 0)
        body = self.rfile.read(length) if length else None

        if self.path == "/healthz":
            self._reply(200, b"ok\n", "text/plain")
            return

        if self.path.endswith("/embeddings"):
            req = {}
            try:
                req = json.loads(body) if body else {}
            except ValueError:
                pass
            texts = req.get("input", "")
            if isinstance(texts, str):
                texts = [texts]
            data = [
                {"object": "embedding", "index": i, "embedding": pseudo_embed(t or "")}
                for i, t in enumerate(texts)
            ]
            out = json.dumps({
                "object": "list",
                "data": data,
                "model": req.get("model", "s9-stub-embeddings"),
                "usage": {"prompt_tokens": 0, "total_tokens": 0},
            }).encode()
            sys.stderr.write("stub: embeddings served (%d input(s))\n" % len(data))
            self._reply(200, out)
            return

        if not UPSTREAM:
            self._reply(502, json.dumps(
                {"error": {"message": "s9 proxy: no upstream base URL configured"}}).encode())
            return

        # Everything else goes to the real provider, byte-exact, so the session
        # planner AND the compression summarizer run against the live model.
        # Collapse a doubled version prefix: an upstream base already ending in
        # /v1 plus a request path starting with /v1 must forward to
        # <base>/chat/completions, never <base>/v1/v1/chat/completions.
        path = self.path
        if UPSTREAM.endswith("/v1") and (path == "/v1" or path.startswith("/v1/")):
            path = path[len("/v1"):]
        url = UPSTREAM + path
        headers = {}
        for h in ("Authorization", "Content-Type", "Accept"):
            if self.headers.get(h):
                headers[h] = self.headers[h]
        # Explicit User-Agent: the upstream sits behind Cloudflare, which
        # signature-bans urllib's default "Python-urllib/3.x" UA with HTTP 403
        # "error code: 1010" (live-probed 2026-12-06: Python-urllib UA -> 403
        # 1010, any other UA -> 200), while the identical request with a
        # non-Python UA passes. Send a plain product UA on every proxied call.
        headers["User-Agent"] = "consensus-s9-embed-proxy/1.0"
        req = urllib.request.Request(url, data=body, headers=headers, method=self.command)
        try:
            with urllib.request.urlopen(req, timeout=180) as resp:
                self._reply(resp.status, resp.read(),
                            resp.headers.get("Content-Type", "application/json"))
        except urllib.error.HTTPError as e:
            payload = e.read()
            self._reply(e.code, payload, e.headers.get("Content-Type", "application/json"))
        except Exception as e:  # upstream unreachable / timeout
            sys.stderr.write("proxy error: %s\n" % e)
            self._reply(502, json.dumps(
                {"error": {"message": "s9 proxy: upstream call failed: %s" % e}}).encode())

    do_GET = _handle
    do_POST = _handle


if __name__ == "__main__":
    ThreadingHTTPServer(("127.0.0.1", PORT), Handler).serve_forever()
