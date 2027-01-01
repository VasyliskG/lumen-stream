"""What lumen-update asks GitHub, GHCR, Telegram and the site at home, for the tests.

Everything is in the folder /data: "runs" has one run of CI as JSON in every line, "version" is
the version of the site at home, and messages are written to "messages".
"""

import json
import os
import urllib.error
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import parse_qs, urlsplit

DATA = Path("/data")
REGISTRY = os.environ["REGISTRY"]


class Handler(BaseHTTPRequestHandler):
    def answer(self, status, body=None, headers=None):
        content = json.dumps(body).encode()
        self.send_response(status)
        for name, value in (headers or {}).items():
            self.send_header(name, value)
        if headers is None:
            self.send_header("Content-Length", str(len(content)))
        self.end_headers()
        if self.command != "HEAD":
            self.wfile.write(content)

    def do_GET(self):
        address = urlsplit(self.path)
        query = {name: values[0] for name, values in parse_qs(address.query).items()}
        if (DATA / "down").exists():
            self.answer(403, {"message": "API rate limit exceeded"})
        elif address.path == "/api/actions/workflows/ci.yml/runs":
            # The newest run first, and the filters of GitHub.
            runs = [json.loads(line) for line in (DATA / "runs").read_text().splitlines()][::-1]
            runs = [
                run
                for run in runs
                if query.get("branch") in (None, run["head_branch"])
                and query.get("event") in (None, run["event"])
                and query.get("status") in (None, run["conclusion"])
            ]
            self.answer(200, {"workflow_runs": runs[: int(query.get("per_page", 30))]})
        elif address.path == "/token":
            self.answer(200, {"token": "for everybody"})
        elif address.path == "/api/v1/version":
            self.answer(200, {"version": (DATA / "version").read_text().strip()})
        else:
            self.answer(404, {})

    def do_HEAD(self):
        request = urllib.request.Request(REGISTRY + self.path, method="HEAD")
        request.add_header("Accept", ", ".join(self.headers.get_all("Accept", [])))
        try:
            with urllib.request.urlopen(request) as response:
                self.answer(200, headers={"Docker-Content-Digest": response.headers["Docker-Content-Digest"]})
        except urllib.error.HTTPError as error:
            self.answer(error.code)

    def do_POST(self):
        fields = parse_qs(self.rfile.read(int(self.headers["Content-Length"])).decode())
        with (DATA / "messages").open("a") as file:
            file.write(fields["text"][0] + "\n")
        self.answer(200, {"ok": True})


ThreadingHTTPServer(("", 80), Handler).serve_forever()
