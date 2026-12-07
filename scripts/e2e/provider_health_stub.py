#!/usr/bin/env python3
"""provider_health_stub.py — local OpenAI-compatible chat-completions stub.

Used by scripts/e2e/test-provider-preflight.sh and the SCN-CONSENSUS-036
evidence captures to exercise scripts/e2e/harness-scenarios.sh without a
funded provider:

  python3 scripts/e2e/provider_health_stub.py <port> <mode>

Modes:
  ok      every POST answers HTTP 200 with a valid chat-completion shape,
          and non-probe turns return an AgentOutput-shaped turn (health probe
          gets a plain "OK" content reply; a first planning turn asks for the
          bash tool, a turn carrying a tool result responds).
  fail402 HTTP 402 insufficient_balance_error shaped like the live
          2026-12-07 outage (SCN-CONSENSUS-036 evidence).
  fail401 HTTP 401 authentication_error.
  fail429 HTTP 429 rate-limit error.
  fail500 HTTP 500 internal server error.

The Authorization header is REDACTED before logging. No key material is
printed or stored.
"""

import json
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer


MODE = "ok"
ERR_SHAPES = {
    "fail402": (402, {
        "error": {
            "message": "Insufficient Balance (request_id: scn-036-proof-stub)",
            "type": "insufficient_balance_error",
            "param": None,
            "code": "insufficient_balance_error",
        }
    }),
    "fail401": (401, {
        "error": {
            "message": "Authentication Fails, Your api key is invalid",
            "type": "authentication_error",
            "param": None,
            "code": "invalid_request_error",
        }
    }),
    "fail429": (429, {
        "error": {
            "message": "rate limit reached, retries left: 0",
            "type": "rate_limit_error",
            "param": None,
            "code": "rate_limit_error",
        }
    }),
    "fail500": (500, {"error": "internal stub failure (fail500)"}),
}

TOOL_TURN = {
    "internal_monologue": "provider-health stub: run the requested bash echo",
    "memory_state_changes": [],
    "system_actions": [],
    "tool_requests": [
        {"tool_name": "bash", "parameters": {"command": "echo -n SCN-OK > scn1.txt"}}
    ],
    "sub_agent_spawns": [],
}

RESPOND_TURN = {
    "internal_monologue": "provider-health stub: bash result observed, replying",
    "memory_state_changes": [],
    "system_actions": ["respond"],
    "message_to_user": "SCN-OK written by the provider-health stub.",
    "tool_requests": [],
    "sub_agent_spawns": [],
}


class Handler(BaseHTTPRequestHandler):
    def do_POST(self):
        length = int(self.headers.get("Content-Length") or 0)
        raw = self.rfile.read(length) if length else b"{}"
        auth = self.headers.get("Authorization") or "<absent>"
        try:
            body = json.loads(raw.decode("utf-8"))
        except Exception:
            body = {}

        if self.path.rstrip("/") != "/chat/completions" \
                and not self.path.rstrip("/").endswith("/chat/completions"):
            self.send_json(404, {"error": {"message": "stub serves /chat/completions only"}})
            return

        # Redacted evidence line: method, path, model, bearer-present-only.
        redacted = "Bearer <redacted>" if auth.startswith("Bearer ") else auth
        print("REQ method=POST path=%s authorization=%s model=%s"
              % (self.path, redacted, body.get("model", "<none>")), flush=True)

        if MODE != "ok":
            status, payload = ERR_SHAPES[MODE]
            self.send_json(status, payload)
            return

        messages = body.get("messages") or []
        probe = (
            len(messages) == 1
            and messages[0].get("role") == "user"
            and str(messages[0].get("content", "")).startswith("Health check:")
        )
        if probe:
            content = "OK"
        elif any(m.get("role") == "assistant" for m in messages) \
                and any(str(m.get("content", "")).startswith("Tool result —")
                        for m in messages):
            # Continuation call after the stub's bash hand-off was executed.
            payload_obj = RESPOND_TURN
            content = json.dumps(payload_obj)
        else:
            payload_obj = TOOL_TURN
            content = json.dumps(payload_obj)

        self.send_json(200, {
            "id": "chatcmpl-provider-health-stub",
            "object": "chat.completion",
            "model": body.get("model", MODE),
            "choices": [{
                "index": 0,
                "message": {"role": "assistant", "content": content},
                "finish_reason": "stop",
            }],
            "usage": {
                "prompt_tokens": 1,
                "completion_tokens": 1,
                "total_tokens": 2,
            },
        })

    def send_json(self, status, payload):
        data = json.dumps(payload).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def log_message(self, *args):
        pass


def main():
    global MODE
    if len(sys.argv) != 3:
        print("usage: provider_health_stub.py <port> <ok|fail402|fail401|fail429|fail500>",
              file=sys.stderr)
        return 2
    port = int(sys.argv[1])
    MODE = sys.argv[2]
    if MODE not in ("ok",) and MODE not in ERR_SHAPES:
        print("unknown mode: %s" % MODE, file=sys.stderr)
        return 2
    server = ThreadingHTTPServer(("127.0.0.1", port), Handler)
    print("provider-health stub mode=%s listening on 127.0.0.1:%d" % (MODE, port), flush=True)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        server.server_close()
    return 0


if __name__ == "__main__":
    sys.exit(main())
