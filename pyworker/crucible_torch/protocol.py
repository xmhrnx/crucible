"""Newline-delimited JSON to the app, on a private copy of stdout.

ComfyUI and PyTorch print to stdout; the protocol stream must only carry
events, so fd 1 is pointed at stderr and events go to a duplicate of the
original stdout.
"""
import json
import os
import sys
import threading

PROTOCOL_VERSION = 1


class Emitter:
    def __init__(self):
        fd = os.dup(1)
        os.dup2(2, 1)
        sys.stdout = sys.stderr
        self._out = os.fdopen(fd, "w", buffering=1, encoding="utf-8", newline="\n")
        self._lock = threading.Lock()

    def emit(self, event):
        line = json.dumps({k: v for k, v in event.items() if v not in (None, "", [], {})}, separators=(",", ":"))
        with self._lock:
            self._out.write(line + "\n")
            self._out.flush()

    def log(self, req_id, level, msg):
        self.emit({"id": req_id, "type": "log", "level": level, "msg": msg})

    def error(self, req_id, code, msg, fatal=False):
        self.emit({"id": req_id, "type": "error", "code": code, "msg": msg, "fatal": fatal or None})


def ns(seconds):
    """Seconds as the nanoseconds of a Go time.Duration."""
    return int(seconds * 1e9)
