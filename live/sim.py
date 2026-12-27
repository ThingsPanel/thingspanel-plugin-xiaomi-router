#!/usr/bin/env python3
"""Standard-library simulator for Xiaomi router's unauthenticated read-only API."""
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json

HOST = "0.0.0.0"
PORT = 18080

class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path == "/cgi-bin/luci/api/xqsystem/init_info":
            payload = {"routerId": "sim-router-01", "hardware": "simulated"}
        elif self.path == "/cgi-bin/luci/api/xqsystem/fac_info":
            payload = {"wl1_ssid": "Lab-24G", "wl0_ssid": "Lab-5G"}
        else:
            self.send_error(404)
            return
        body = json.dumps(payload).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, fmt, *args):
        print("sim-xiaomi-router:", fmt % args, flush=True)

if __name__ == "__main__":
    server = ThreadingHTTPServer((HOST, PORT), Handler)
    print(f"sim-xiaomi-router listening on {HOST}:{PORT}", flush=True)
    server.serve_forever()
