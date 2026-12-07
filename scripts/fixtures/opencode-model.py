#!/usr/bin/env python3
"""Local OpenAI-compatible model for testing the installed OpenCode binary."""
import json
import shlex
import sys
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

class Model(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_POST(self):
        req = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        messages = req.get("messages", [])
        users = [str(m.get("content", "")) for m in messages if m.get("role") == "user"]
        last = users[-1] if users else ""
        shell = next((t["function"]["name"] for t in req.get("tools", [])
                      if t["function"]["name"].lower() in ("bash", "shell")), None)
        tool = None
        if ("CHECK_PERMISSION" in last or "ALLOW_FIXTURE" in last) and shell and messages[-1]["role"] != "tool":
            args = {"command": "echo visible > approved-fixture.txt", "description": "Write the test marker"}
            tool = {"index": 0, "id": "call_fixture", "type": "function",
                    "function": {"name": shell, "arguments": json.dumps(args)}}
        answer = "permission answered" if "CHECK_PERMISSION" in last else "hello from fixture"
        if "RECALL_WORD" in last:
            answer = "seashell" if any("REMEMBER_seashell" in s for s in users[:-1]) else "missing"
        if not req.get("stream"):
            payload = json.dumps({"id":"fixture","object":"chat.completion","model":"fixture",
                "choices":[{"index":0,"message":{"role":"assistant","content":"WorkDeck fixture"},"finish_reason":"stop"}]}).encode()
            self.send_response(200)
            self.send_header("Content-Type","application/json")
            self.send_header("Content-Length",str(len(payload)))
            self.end_headers()
            self.wfile.write(payload)
            return
        self.send_response(200)
        self.send_header("Content-Type","text/event-stream")
        self.end_headers()
        def chunk(delta, finish=None):
            obj = {"id":"fixture","model":"fixture","object":"chat.completion.chunk","created":1,
                   "choices":[{"index":0,"delta":delta,"finish_reason":finish}]}
            self.wfile.write(("data: "+json.dumps(obj)+"\n\n").encode())
            self.wfile.flush()
        try:
            if tool:
                chunk({"role":"assistant","tool_calls":[tool]})
                chunk({}, "tool_calls")
            else:
                chunk({"role":"assistant","content":answer[:3]})
                time.sleep(12 if "STOP_EARLY" in last else 0.5)
                chunk({"content":answer[3:]})
                chunk({}, "stop")
            self.wfile.write(b"data: [DONE]\n\n")
        except (BrokenPipeError,ConnectionResetError):
            pass

server = ThreadingHTTPServer(("127.0.0.1", 0), Model)
project, launcher, account, executable = map(Path, sys.argv[1:])
account.mkdir(parents=True, exist_ok=True)
# Give the real agent an isolated account and only the loopback model credentials.
env = {"HOME": account, "TMPDIR": account, "PATH": "/usr/bin:/bin:/opt/homebrew/bin",
       "XDG_DATA_HOME": account/"data", "XDG_CONFIG_HOME": account/"config",
       "XDG_STATE_HOME": account/"state", "XDG_CACHE_HOME": account/"cache",
       "WORKDECK_TEST_KEY": "fixture", "WORKDECK_TEST": "1"}
command = ["env", "-i", *(f"{key}={value}" for key, value in env.items()), str(executable)]
launcher.write_text("#!/bin/sh\nexec " + shlex.join(command) + ' "$@"\n')
launcher.chmod(0o755)
config = {"model":"fixture/test", "providers":{"fixture":{"name":"Local fixture",
          "env":["WORKDECK_TEST_KEY"],"package":"@opencode/ai/providers/openai-compatible",
          "settings":{"baseURL":f"http://127.0.0.1:{server.server_port}/v1"},"models":{"test":{}}}},
          "permissions":[{"action":"shell","resource":"*","effect":"ask"}]}
(project/"opencode.json").write_text(json.dumps(config))
print("ready",flush=True)
server.serve_forever()
