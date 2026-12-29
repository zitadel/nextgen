"""Flask: ``install(app, auth)``, then ``@require(guard)`` on a view."""

from __future__ import annotations

from collections.abc import Callable
from functools import wraps
from typing import Any

from flask import Flask, g, make_response, request
from flask import Response as FlaskResponse

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.guard.guard import ZitadelGuard, unwritten
from zitadel_auth.integrations.common import check
from zitadel_auth.integrations.wsgi import ZitadelWsgi, request_from_environ
from zitadel_auth.port.transport import Response


def install(app: Flask, auth: ZitadelAuth) -> None:
    app.wsgi_app = ZitadelWsgi(auth, app.wsgi_app)  # type: ignore[method-assign]


def to_flask(response: Response) -> FlaskResponse:
    out = FlaskResponse(response.body, response.status)
    out.headers.clear()
    for name, value in response.headers:
        out.headers.add(name, value)
    return out


def require(guard: ZitadelGuard) -> Callable[[Callable[..., Any]], Callable[..., Any]]:
    """The view finds the caller in ``flask.g.zitadel``."""

    def decorator(view: Callable[..., Any]) -> Callable[..., Any]:
        @wraps(view)
        def wrapped(*args: Any, **kwargs: Any) -> Any:
            # Keeps the body for the view.
            request.get_data(cache=True)
            found = request_from_environ({**request.environ, "wsgi.input": None})
            found.__dict__["body"] = request.get_data()
            checked = check(guard, found, g.get("zitadel"))
            if checked.response is not None:
                return to_flask(checked.response)
            g.zitadel = checked.context
            answer = make_response(view(*args, **kwargs))
            written = answer.headers.getlist("set-cookie")
            for name, value in checked.headers:
                if name.lower() == "cache-control":
                    answer.headers[name] = value
                elif name.lower() != "set-cookie" or unwritten(written, [value]):
                    answer.headers.add(name, value)
            return answer

        return wrapped

    return decorator
