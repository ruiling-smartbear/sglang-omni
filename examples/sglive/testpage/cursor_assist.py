"""Loopback-only SGLang bridge for the cursor playground. No images or credentials."""

import argparse
import concurrent.futures
import http.client
import json
import math
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

EDGES = ("left", "top", "right", "bottom")
PAGE = Path(__file__).with_name("multi_cursor.html")
LIMIT = threading.BoundedSemaphore(2)


def valid_number(n):
    return type(n) in (float, int) and math.isfinite(n)


def scene(data):
    if not isinstance(data, dict):
        raise ValueError
    goal, box = data.get("goal"), data.get("edges")
    lead, delta = data.get("lead"), data.get("delta")
    if not isinstance(goal, str) or not 1 <= len(goal.strip()) <= 240:
        raise ValueError
    if lead not in EDGES or not valid_number(delta) or not 6 <= abs(delta) <= 1120:
        raise ValueError
    if not isinstance(box, list) or len(box) != 4 or not all(map(valid_number, box)):
        raise ValueError
    l, t, r, b = box
    if not (0 <= l < r <= 1120 and 0 <= t < b <= 500):
        raise ValueError
    return dict(goal=goal, edges=dict(zip(EDGES, box)), lead=lead, delta=delta)


def completion(port, path, payload=None):
    conn = http.client.HTTPConnection("127.0.0.1", port, timeout=4)
    try:
        body = json.dumps(payload).encode() if payload is not None else None
        conn.request(
            "POST" if body else "GET",
            "/v1/" + path,
            body,
            {"Content-Type": "application/json"},
        )
        res = conn.getresponse()
        if res.status != 200:
            raise ValueError
        return json.loads(res.read(65536))
    finally:
        conn.close()


def decide(port, model, state, edge):
    system = (
        f"You are the independent cursor responsible only for the {edge} edge. "
        "Coordinate with the other edges to achieve the user's stated goal. "
        "Coordinates increase to the right and down. Canvas is 1120 by 500. "
        "The user controls lead. delta is the signed change of its coordinate. "
        "Choose gain so YOUR coordinate changes by gain times delta throughout this drag. "
        "Preserve unrelated edges. If uncertain or no action helps, choose zero. "
        "Reply only with JSON containing gain (number from -3 to 3), confidence "
        "(number from 0 to 1) and note (your short role in Traditional Chinese, max 12 characters)."
    )
    payload = dict(
        model=model,
        messages=[
            {"role": "system", "content": system},
            {"role": "user", "content": json.dumps(state, ensure_ascii=False)},
        ],
        temperature=0,
        max_tokens=128,
        response_format={"type": "json_object"},
        chat_template_kwargs={"enable_thinking": False},
    )
    try:
        reply = completion(port, "chat/completions", payload)
        plan = json.loads(reply["choices"][0]["message"]["content"])
        gain, confidence, note = plan["gain"], plan["confidence"], plan["note"]
        if not (
            valid_number(gain)
            and abs(gain) <= 3
            and valid_number(confidence)
            and 0 <= confidence <= 1
            and isinstance(note, str)
        ):
            raise ValueError
        if confidence < 0.75:
            return dict(gain=0, note="不確定，待命")
        return dict(gain=gain, note=note.strip()[:12] or "已回覆")
    except (
        ValueError,
        TypeError,
        KeyError,
        IndexError,
        OverflowError,
        OSError,
        http.client.HTTPException,
    ):
        return dict(gain=0, note="模型回覆無效")


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def send(self, code, body=b"{}", mime="application/json"):
        self.send_response(code)
        self.send_header("Content-Type", mime + "; charset=utf-8")
        self.send_header("Content-Length", str(len(body)))
        self.send_header("Cache-Control", "no-store")
        self.send_header(
            "Content-Security-Policy",
            "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'",
        )
        self.end_headers()
        self.wfile.write(body)

    def local(self):
        return self.headers.get("Host") == f"127.0.0.1:{self.server.server_port}"

    def do_GET(self):
        if self.local() and self.path == "/":
            return self.send(200, PAGE.read_bytes(), "text/html")
        self.send(404)

    def do_POST(self):
        if (
            not self.local()
            or self.path != "/plan"
            or (
                self.headers.get("Origin") != "http://" + self.headers["Host"]
                or self.headers.get("Content-Type") != "application/json"
            )
        ):
            return self.send(403)
        if not LIMIT.acquire(False):
            return self.send(429)
        try:
            self.connection.settimeout(5)
            n = int(self.headers.get("Content-Length", "0"))
            if not 0 < n <= 4096:
                return self.send(400)
            state = scene(json.loads(self.rfile.read(n)))
            port = self.server.model_port
            model = self.server.model_id or completion(port, "models")["data"][0]["id"]
            roles = [e for e in EDGES if e != state["lead"]]
            with concurrent.futures.ThreadPoolExecutor(3) as pool:
                jobs = {e: pool.submit(decide, port, model, state, e) for e in roles}
                result = {e: job.result() for e, job in jobs.items()}
            self.send(200, json.dumps(result).encode())
        except (ValueError, TypeError, OverflowError):
            self.send(400)
        except (OSError, KeyError, IndexError, http.client.HTTPException):
            self.send(503)
        finally:
            LIMIT.release()


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--port", type=int, default=18927)
    parser.add_argument("--model-port", type=int, default=28903)
    parser.add_argument("--model")
    args = parser.parse_args()
    if args.port == args.model_port or not 1 <= args.model_port <= 65535:
        parser.error("Choose a separate, valid model port")
    with ThreadingHTTPServer(("127.0.0.1", args.port), Handler) as server:
        server.model_port = args.model_port
        server.model_id = args.model
        print(f"http://127.0.0.1:{server.server_port}/", flush=True)
        try:
            server.serve_forever()
        except KeyboardInterrupt:
            pass
