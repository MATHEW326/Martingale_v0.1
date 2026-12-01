"""Small JSON-RPC transport; no Go pointers or callbacks cross this boundary."""

import json
import os
import subprocess
import threading
import uuid
from pathlib import Path


class BridgeError(RuntimeError):
    pass


class Bridge:
    def __init__(self, command=None, cwd=None):
        if command is None:
            command = ["go", "run", "./cmd/bridge"]
        self._process = subprocess.Popen(
            command,
            cwd=cwd or Path(__file__).resolve().parents[2] / "core",
            stdin=subprocess.PIPE,
            stdout=subprocess.PIPE,
            text=True,
            encoding="utf-8",
            bufsize=1,
        )
        self._lock = threading.Lock()

    def call(self, op, **payload):
        request = {"id": uuid.uuid4().hex, "op": op, **payload}
        with self._lock:
            if self._process.poll() is not None:
                raise BridgeError("ScopeGuard bridge is not running")
            self._process.stdin.write(json.dumps(request) + "\n")
            self._process.stdin.flush()
            line = self._process.stdout.readline()
        if not line:
            raise BridgeError("ScopeGuard bridge closed unexpectedly")
        response = json.loads(line)
        if not response.get("ok"):
            raise BridgeError(response.get("error", "bridge operation failed"))
        return response

    def close(self):
        if self._process.poll() is None:
            self._process.terminate()
            self._process.wait(timeout=5)
        if self._process.stdin:
            self._process.stdin.close()
        if self._process.stdout:
            self._process.stdout.close()


def default_bridge_command():
    configured = os.environ.get("SCOPEGUARD_BRIDGE_COMMAND")
    return configured.split() if configured else None
