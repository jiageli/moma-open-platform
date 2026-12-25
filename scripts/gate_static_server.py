#!/usr/bin/env python3
"""沙箱 gate 用静态/反向代理服务：/moma/ 提供 frontend/dist，/moma/api/ 反代 backend。

不依赖 nginx；仅用于 gate 浏览器验收（生产由 nginx 承担同样职责）。
用法: python3 scripts/gate_static_server.py <distDir> <backendBase> <port>
"""
from __future__ import annotations

import http.client
import mimetypes
import os
import sys
import urllib.parse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

DIST = Path(sys.argv[1]).resolve()
BACKEND = urllib.parse.urlparse(sys.argv[2])
PORT = int(sys.argv[3])
PREFIX = "/moma/"


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, fmt, *args):  # 不打印查询串/凭据
        sys.stderr.write("[static] " + (fmt % args) + "\n")

    def _proxy(self):
        length = int(self.headers.get("Content-Length") or 0)
        body = self.rfile.read(length) if length else None
        path = self.path
        if path.startswith("/moma/api/"):
            path = path  # backend 路由即 /moma/api/v1/...
        conn = http.client.HTTPConnection(BACKEND.hostname, BACKEND.port, timeout=120)
        headers = {k: v for k, v in self.headers.items() if k.lower() not in {"host", "connection", "content-length"}}
        try:
            conn.request(self.command, path, body=body, headers=headers)
            resp = conn.getresponse()
            data = resp.read()
            self.send_response(resp.status)
            for k, v in resp.getheaders():
                if k.lower() in {"transfer-encoding", "connection", "content-length"}:
                    continue
                self.send_header(k, v)
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)
        except Exception as exc:
            msg = f'{{"requestId":"req_gate_proxy","timestamp":"","error":{{"code":"INTERNAL","message":"代理后端失败","details":"{type(exc).__name__}","fields":[]}}}}'.encode()
            self.send_response(502)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(msg)))
            self.end_headers()
            self.wfile.write(msg)
        finally:
            conn.close()

    def _serve_static(self):
        parsed = urllib.parse.urlparse(self.path)
        path = urllib.parse.unquote(parsed.path)
        if path == "/moma":
            self.send_response(302)
            self.send_header("Location", "/moma/")
            self.send_header("Content-Length", "0")
            self.end_headers()
            return
        if not path.startswith(PREFIX):
            self.send_error(404)
            return
        rel = path[len(PREFIX):]
        candidate = (DIST / rel).resolve()
        try:
            candidate.relative_to(DIST)
        except Exception:
            self.send_error(403)
            return
        if not candidate.is_file() or candidate.is_dir():
            candidate = DIST / "index.html"  # SPA history fallback
        if not candidate.is_file():
            self.send_error(404)
            return
        data = candidate.read_bytes()
        ctype = mimetypes.guess_type(str(candidate))[0] or "application/octet-stream"
        if candidate.suffix == ".js":
            ctype = "application/javascript; charset=utf-8"
        elif candidate.suffix == ".css":
            ctype = "text/css; charset=utf-8"
        elif candidate.suffix == ".html":
            ctype = "text/html; charset=utf-8"
        elif candidate.suffix == ".svg":
            ctype = "image/svg+xml"
        self.send_response(200)
        self.send_header("Content-Type", ctype)
        self.send_header("Cache-Control", "no-store")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_GET(self):
        if self.path.startswith("/moma/api/"):
            return self._proxy()
        return self._serve_static()

    def do_HEAD(self):
        if self.path.startswith("/moma/api/"):
            return self._proxy()
        return self._serve_static()

    def do_POST(self):
        return self._proxy() if self.path.startswith("/moma/api/") else self.send_error(405)

    def do_PUT(self):
        return self._proxy() if self.path.startswith("/moma/api/") else self.send_error(405)

    def do_PATCH(self):
        return self._proxy() if self.path.startswith("/moma/api/") else self.send_error(405)

    def do_DELETE(self):
        return self._proxy() if self.path.startswith("/moma/api/") else self.send_error(405)


if __name__ == "__main__":
    if not (DIST / "index.html").is_file():
        print(f"[static] dist 不存在: {DIST}/index.html", file=sys.stderr)
        sys.exit(1)
    server = ThreadingHTTPServer(("127.0.0.1", PORT), Handler)
    print(f"[static] serving {DIST} on http://127.0.0.1:{PORT}/moma/ -> backend {BACKEND.geturl()}", flush=True)
    server.serve_forever()
