#!/usr/bin/env python3
"""Stand-in for agent-registry + a mode service, so test-sse-gate.sh needs no live stack.

  GET  /api/modes/active   -> {"mode": "flat"}               (agent-registry)
  POST /v1/execute/stream  -> 501, so dispatch takes its own SSE replay path
  POST /v1/execute         -> {"final": ANSWER, "agents": {AGENT: ANSWER}}

Binds an ephemeral port, writes it to <portfile>, and appends each /v1/execute
request body to <recordfile> so the gate can prove dispatch forwarded the prompt.
"""
import json
import sys
from http.server import BaseHTTPRequestHandler, HTTPServer

AGENT = "stub-agent"
ANSWER = "stub mode answer: the relay works"
portfile, recordfile = sys.argv[1], sys.argv[2]


class Mode(BaseHTTPRequestHandler):
    def _json(self, code, doc):
        body = json.dumps(doc).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        if self.path == "/api/modes/active":
            self._json(200, {"mode": "flat"})
        else:
            self._json(404, {"error": f"unexpected GET {self.path}"})

    def do_POST(self):
        raw = self.rfile.read(int(self.headers.get("Content-Length", 0)))
        if self.path == "/v1/execute/stream":
            self._json(501, {"error": "stream not implemented (stub)"})
        elif self.path == "/v1/execute":
            with open(recordfile, "ab") as f:
                f.write(raw + b"\n")
            self._json(200, {"final": ANSWER, "agents": {AGENT: ANSWER}})
        else:
            self._json(404, {"error": f"unexpected POST {self.path}"})

    def log_message(self, fmt, *args):
        sys.stderr.write("mode-stub: " + fmt % args + "\n")


srv = HTTPServer(("127.0.0.1", 0), Mode)
with open(portfile, "w") as f:
    f.write(str(srv.server_address[1]))
srv.serve_forever()
