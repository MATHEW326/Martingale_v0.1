from ._ffi import Bridge, default_bridge_command
from collections.abc import Iterator
from typing import Optional

from .models import Baseline, Finding
from .integrations.hooks import FindingConsumer


class Session:
    def __init__(self, target_url, allowed_hosts, *, bridge_command=None, core_dir=None):
        if not allowed_hosts:
            raise ValueError("allowed_hosts is required for ScopeGuard safety")
        self._bridge = Bridge(command=bridge_command or default_bridge_command(), cwd=core_dir)
        try:
            response = self._bridge.call(
                "create", target_url=target_url, allowlist=list(allowed_hosts)
            )
        except Exception:
            self._bridge.close()
            raise
        self._handle = response["handle"]
        self._closed = False

    def __enter__(self):
        return self

    def __exit__(self, exc_type, exc_value, traceback):
        self.close()
        return False

    def baseline(self):
        self._ensure_open()
        return Baseline.from_payload(self._bridge.call("baseline", handle=self._handle)["result"])

    def scan_error_leak(self, marker, concurrency=4):
        self._ensure_open()
        payload = self._bridge.call(
            "error_leak", handle=self._handle, marker=marker, concurrency=concurrency
        )["result"]
        return [Finding.from_payload(item) for item in payload]

    def stream_findings(
        self, marker, concurrency=4, *, on_finding: Optional[FindingConsumer] = None
    ) -> Iterator[Finding]:
        """Yield typed findings and optionally forward each one to a Python sink."""
        for finding in self.scan_error_leak(marker, concurrency):
            if on_finding is not None:
                on_finding(finding)
            yield finding

    def iter_findings(self, marker, concurrency=4, *, on_finding=None):
        """Alias with iterator-oriented naming for agent/tool integrations."""
        return self.stream_findings(marker, concurrency, on_finding=on_finding)

    def close(self):
        if not self._closed:
            try:
                self._bridge.call("close", handle=self._handle)
            finally:
                self._bridge.close()
                self._closed = True

    def _ensure_open(self):
        if self._closed:
            raise RuntimeError("ScopeGuard session is closed")
