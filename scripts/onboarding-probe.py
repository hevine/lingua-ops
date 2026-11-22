#!/usr/bin/env python3
"""Throwaway local service for rehearsing the onboarding checklist.

Serves GET /healthz on 127.0.0.1 and appends timestamped lines to a log file, so
the console can exercise port-based PID discovery, the HTTP health probe, and
file/captured log reading without touching a real workload.

Usage:
    python3 scripts/onboarding-probe.py 19101 /tmp/lingua-probe/service.log

Stop with Ctrl-C. Nothing here is imported by the Go binary.
"""
import http.server
import socketserver
import sys
from datetime import datetime

PORT = int(sys.argv[1]) if len(sys.argv) > 1 else 19101
LOG = sys.argv[2] if len(sys.argv) > 2 else "/tmp/lingua-probe/service.log"


def log(level, msg):
    line = f"{datetime.now().strftime('%Y-%m-%d %H:%M:%S')} {level} {msg}\n"
    with open(LOG, "a", encoding="utf-8") as fh:
        fh.write(line)


class Handler(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path.startswith("/healthz"):
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.end_headers()
            self.wfile.write(b'{"status":"ok"}')
            log("DEBUG", "healthz probe served")
            return
        self.send_response(404)
        self.end_headers()
        log("WARN", f"404 for {self.path}")

    def log_message(self, fmt, *args):
        log("INFO", fmt % args)


if __name__ == "__main__":
    log("INFO", f"probe service listening on :{PORT}")
    print(f"[boot] probe service listening on :{PORT}", flush=True)
    with socketserver.TCPServer(("127.0.0.1", PORT), Handler) as httpd:
        httpd.serve_forever()
