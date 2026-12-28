#!/usr/bin/env python3
"""A small MCP client and the scenario of the to-do demo (standard library only).

todo.py                              runs the scenario and ends with 0 if all is right
todo.py call TOOL [name=value ...]   logs in through your browser and calls a tool
todo.py list                         logs in through your browser and lists the tools
todo.py walk                         walks you through the demo, one step for each Enter
"""

import base64
import hashlib
import http.server
import json
import pathlib
import secrets
import subprocess
import sys
import urllib.error
import urllib.parse
import urllib.request
import webbrowser

SERVER = "http://localhost:3002/mcp"
HERE = pathlib.Path(__file__).resolve().parent


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None


HTTP = urllib.request.build_opener(NoRedirect)


def send(url, data=None, headers=None):
    """Returns the status, the headers and the body, also for a refusal."""
    request = urllib.request.Request(url, data=data, headers=headers or {})
    try:
        with HTTP.open(request, timeout=20) as answer:
            return answer.status, answer.headers, answer.read().decode()
    except urllib.error.HTTPError as refused:
        return refused.code, refused.headers, refused.read().decode()


def discover():
    """Follows the 401 of the MCP server to the login server."""
    status, headers, _ = send(SERVER, b"{}", {"Content-Type": "application/json"})
    challenge = headers.get("WWW-Authenticate", "")
    if status != 401 or 'resource_metadata="' not in challenge:
        sys.exit(f"{SERVER} gave {status} and no login address")
    address = challenge.split('resource_metadata="')[1].split('"')[0]
    issuer = json.loads(send(address)[2])["authorization_servers"][0]
    return json.loads(send(issuer + "/.well-known/openid-configuration")[2])


def authorize_url(server, client, redirect, verifier, state):
    challenge = base64.urlsafe_b64encode(hashlib.sha256(verifier.encode()).digest())
    return (
        server["authorization_endpoint"]
        + "?"
        + urllib.parse.urlencode(
            {
                "response_type": "code",
                "client_id": client,
                "redirect_uri": redirect,
                "scope": "openid offline_access todos:read",
                "state": state,
                "resource": SERVER,
                "code_challenge": challenge.rstrip(b"=").decode(),
                "code_challenge_method": "S256",
            }
        )
    )


def exchange(server, client, redirect, verifier, code):
    status, _, body = send(
        server["token_endpoint"],
        urllib.parse.urlencode(
            {
                "grant_type": "authorization_code",
                "code": code,
                "redirect_uri": redirect,
                "client_id": client,
                "code_verifier": verifier,
                "resource": SERVER,
            }
        ).encode(),
    )
    if status != 200:
        sys.exit(f"no token: {status} {body}")
    return json.loads(body)["access_token"]


def scripted_login(user, client="todo-demo"):
    """Fills in the login form of the mock server."""
    server, verifier = discover(), secrets.token_urlsafe(48)
    redirect = "http://localhost:9999/callback"
    url = authorize_url(server, client, redirect, verifier, "s")
    _, headers, _ = send(url, urllib.parse.urlencode({"username": user}).encode())
    query = urllib.parse.urlsplit(headers["Location"]).query
    return exchange(server, client, redirect, verifier, urllib.parse.parse_qs(query)["code"][0])


def browser_login():
    server, verifier, state = discover(), secrets.token_urlsafe(48), secrets.token_urlsafe(16)
    answer = {}

    class Callback(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            query = urllib.parse.parse_qs(urllib.parse.urlsplit(self.path).query)
            if query.get("state") == [state] and "code" in query:
                answer["code"] = query["code"][0]
            self.send_response(200)
            self.end_headers()
            self.wfile.write(b"You can close this window and return to the terminal.\n")

        def log_message(self, *args):
            pass

    with http.server.HTTPServer(("127.0.0.1", 0), Callback) as listener:
        redirect = f"http://127.0.0.1:{listener.server_port}/callback"
        url = authorize_url(server, "todo-demo", redirect, verifier, state)
        print("Log in as alice or bob:", url, file=sys.stderr)
        webbrowser.open(url)
        while "code" not in answer:
            listener.handle_request()
    return exchange(server, "todo-demo", redirect, verifier, answer["code"])


class Client:
    def __init__(self, token):
        self.headers = {
            "Content-Type": "application/json",
            "Accept": "application/json, text/event-stream",
            "Authorization": "Bearer " + token,
        }
        _, headers, _ = self.post(
            "initialize",
            {
                "protocolVersion": "2025-06-18",
                "capabilities": {},
                "clientInfo": {"name": "todo-demo", "version": "1"},
            },
        )
        if headers.get("Mcp-Session-Id"):
            self.headers["Mcp-Session-Id"] = headers["Mcp-Session-Id"]
        self.headers["MCP-Protocol-Version"] = "2025-06-18"
        self.post("notifications/initialized", None)

    def post(self, method, params):
        message = {"jsonrpc": "2.0", "method": method}
        if not method.startswith("notifications/"):
            message["id"] = 1
        if params is not None:
            message["params"] = params
        return send(SERVER, json.dumps(message).encode(), self.headers)

    def ask(self, method, params):
        """The result as text, or the refusal in one line."""
        status, headers, body = self.post(method, params)
        for line in body.splitlines():
            if line.startswith("data:") and '"jsonrpc"' in line:
                body = line[5:]
        try:
            message = json.loads(body)
        except ValueError:
            challenge = headers.get("WWW-Authenticate", "")
            error = challenge.split('error="')[1].split('"')[0] if 'error="' in challenge else ""
            return f"HTTP {status} {error}".strip()
        if "error" in message:
            return f"error {message['error']['code']} {message['error']['message']}"
        result = message["result"]
        if "tools" in result:
            return "\n".join(f"{t['name']}: {t.get('description', '')}" for t in result["tools"])
        said = "\n".join(c.get("text", "") for c in result.get("content", []))
        return ("tool error: " if result.get("isError") else "") + said

    def call(self, tool, **arguments):
        return self.ask("tools/call", {"name": tool, "arguments": arguments})


failures = []


def expect(step, got, wanted):
    right = got == wanted if isinstance(wanted, str) else wanted(got)
    print(("ok   " if right else "FAIL ") + step + ": " + got.replace("\n", " | "))
    if not right:
        failures.append(step)


def compose(*arguments):
    subprocess.run(
        ["docker", "compose", "-f", str(HERE / "compose.yaml"), *arguments],
        check=True,
        capture_output=True,
    )


def scenario():
    status, _, _ = send(SERVER, b"{}", {"Content-Type": "application/json"})
    expect("no token", f"HTTP {status}", "HTTP 401")
    alice, bob = Client(scripted_login("alice")), Client(scripted_login("bob"))
    expect("alice is alice", alice.call("whoami"), "alice")
    expect("bob is bob", bob.call("whoami"), "bob")
    narrow = Client(scripted_login("alice", client="no-scope"))
    expect("a token without todos:read", narrow.call("list_todos"), "HTTP 403 insufficient_scope")
    expect("alice lists", alice.call("list_todos"), lambda got: "groceries g1 Buy milk" in got)

    added = bob.call("add_todo", listId="groceries", title="Buy bread")
    expect(
        "bob, an editor, adds",
        added,
        lambda got: got.startswith("added todo-") and got.endswith(" to groceries"),
    )
    todo = added.split()[1] if added.startswith("added ") else "none"
    expect(
        "bob, not an owner, cannot delete",
        bob.call("delete_todo", listId="groceries", todoId=todo),
        "error -32001 permission_missing",
    )
    expect(
        "alice cannot add to the list of bob",
        alice.call("add_todo", listId="work", title="x"),
        "error -32001 permission_missing",
    )
    expect(
        "a to-do of another list",
        alice.call("delete_todo", listId="groceries", todoId="w1"),
        "tool error: to-do w1 is not in list groceries",
    )
    expect(
        "alice, the owner, deletes",
        alice.call("delete_todo", listId="groceries", todoId=todo),
        f"deleted {todo} from groceries",
    )

    compose("pause", "openfga")
    try:
        expect(
            "OpenFGA is down",
            alice.call("delete_todo", listId="groceries", todoId="g1"),
            "error -32603 permission_missing",
        )
    finally:
        compose("unpause", "openfga")
    expect("nothing was deleted", alice.call("list_todos"), lambda got: "groceries g1 " in got)
    sys.exit(1 if failures else 0)


def step(title, action):
    input(f"\n{title}\nPress Enter...")
    said = action()
    print("  " + said.replace("\n", "\n  "))
    return said


def walk():
    """The demo for an audience. The two logins happen in the browser."""
    step(
        "1. Call the server without a login.",
        lambda: f"HTTP {send(SERVER, b'{}', {'Content-Type': 'application/json'})[0]}: refused",
    )
    people = {}

    def login(name):
        print(f"  Type {name} on the login page and sign in.")
        people[name] = Client(browser_login())
        return "Logged in as " + people[name].call("whoami")

    step("2. Log in as alice.", lambda: login("alice"))
    step("3. Alice lists the to-dos.", lambda: people["alice"].call("list_todos"))
    step("4. Log in as bob.", lambda: login("bob"))
    added = step(
        "5. Bob, an editor of groceries, adds a to-do.",
        lambda: people["bob"].call("add_todo", listId="groceries", title="Buy eggs"),
    )
    todo = added.split()[1] if added.startswith("added ") else "g1"
    step(
        "6. Bob tries to delete it. Only the owner can.",
        lambda: people["bob"].call("delete_todo", listId="groceries", todoId=todo),
    )
    step(
        "7. Alice, the owner, deletes it.",
        lambda: people["alice"].call("delete_todo", listId="groceries", todoId=todo),
    )
    compose("pause", "openfga")
    try:
        step(
            "8. OpenFGA is now switched off. Alice tries to delete a to-do.",
            lambda: people["alice"].call("delete_todo", listId="groceries", todoId="g1"),
        )
    finally:
        compose("unpause", "openfga")
    print("\nEnd of the demo.")


def main(arguments):
    if not arguments:
        scenario()
    if arguments == ["walk"]:
        return walk()
    client = Client(browser_login())
    if arguments[0] == "list":
        print(client.ask("tools/list", {}))
    elif arguments[0] == "call" and len(arguments) > 1:
        print(client.call(arguments[1], **dict(a.split("=", 1) for a in arguments[2:])))
    else:
        sys.exit(__doc__)


if __name__ == "__main__":
    main(sys.argv[1:])
