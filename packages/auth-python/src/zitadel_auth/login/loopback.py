"""The login of a command line program, with a redirect to 127.0.0.1 (RFC 8252)."""

from __future__ import annotations

import threading
import time
from collections.abc import Callable
from http.server import BaseHTTPRequestHandler, HTTPServer
from urllib.parse import parse_qs, urlsplit

from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.grant.grant import ZitadelTokenSet
from zitadel_auth.login.login import ZitadelLogin, ZitadelLoginStartOptions

_WAIT_SECONDS = 5 * 60


class ZitadelLoopbackLogin:
    def __init__(self, login: ZitadelLogin) -> None:
        self._login = login

    def login(
        self,
        open: Callable[[str], object],
        *,
        request: ZitadelLoginStartOptions | None = None,
        timeout: float = _WAIT_SECONDS,
    ) -> ZitadelTokenSet:
        """``open`` shows the address to the user, for example ``webbrowser.open``."""
        state = ""
        answer: dict[str, list[str]] = {}
        answered = threading.Event()

        class Handler(BaseHTTPRequestHandler):
            def do_GET(self) -> None:
                url = urlsplit(self.path)
                params = parse_qs(url.query, keep_blank_values=True)
                if url.path != "/callback" or params.get("state") != [state]:
                    self.send_error(404)
                    return
                self.send_response(200)
                self.send_header("content-type", "text/plain")
                self.send_header("connection", "close")
                self.end_headers()
                self.wfile.write(b"You can close this window and return to the terminal.\n")
                answer.update(params)
                answered.set()

            def log_message(self, format: str, *args: object) -> None:
                pass  # The address holds the code.

        server = HTTPServer(("127.0.0.1", 0), Handler)
        server.timeout = 0.2
        stop = threading.Event()

        def serve() -> None:
            while not stop.is_set():
                server.handle_request()

        thread = threading.Thread(target=serve, daemon=True)
        try:
            redirect_url = f"http://127.0.0.1:{server.server_address[1]}/callback"
            location, attempt = self._login.prepare(
                request or ZitadelLoginStartOptions(), redirect_url
            )
            state = attempt.state
            thread.start()
            deadline = time.monotonic() + timeout
            try:
                open(location)
            except Exception as error:
                raise ZitadelAuthError("login_refused", cause=error) from error
            if not answered.wait(max(0.0, deadline - time.monotonic())):
                raise ZitadelAuthError("try_again")
            return self._login.accept(answer, attempt, redirect_url)[0]
        finally:
            stop.set()
            if thread.is_alive():
                thread.join(2)
            server.server_close()
