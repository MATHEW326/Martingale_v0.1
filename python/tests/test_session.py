import http.server
import socketserver
import threading
import unittest
from pathlib import Path

from scopeguard import Session
from scopeguard.integrations import emit_findings


class Handler(http.server.BaseHTTPRequestHandler):
    count = 0

    def do_GET(self):
        type(self).count += 1
        body = b"normal" if type(self).count <= 2 else b"panic at /srv/internal/secret.go"
        self.send_response(200)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *_):
        pass


class ThreadingTCPServer(socketserver.ThreadingMixIn, socketserver.TCPServer):
    daemon_threads = True


class SessionIntegrationTest(unittest.TestCase):
    def test_context_manager_baseline_and_typed_finding(self):
        Handler.count = 0
        server = ThreadingTCPServer(("127.0.0.1", 0), Handler)
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        try:
            target = f"http://127.0.0.1:{server.server_address[1]}"
            core_dir = Path(__file__).resolve().parents[2] / "core"
            with Session(target, ["127.0.0.1"], core_dir=core_dir) as session:
                baseline = session.baseline()
                forwarded = []
                findings = list(
                    session.stream_findings(
                        "/srv/internal/secret.go", concurrency=3, on_finding=forwarded.append
                    )
                )
                self.assertEqual(baseline.status_code, 200)
                self.assertTrue(findings)
                self.assertEqual(findings, forwarded)
                self.assertEqual(findings[0].probe_name, "error-leak-under-load")
                contexts = []
                self.assertEqual(emit_findings(findings, contexts.append), 1)
                self.assertIn("error-leak-under-load", contexts[0].probe_name)
        finally:
            server.shutdown()
            server.server_close()


if __name__ == "__main__":
    unittest.main()
