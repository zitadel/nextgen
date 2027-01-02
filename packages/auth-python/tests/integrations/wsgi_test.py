import io
from typing import Any

import pytest

from zitadel_auth.integrations.common import MAX_BODY
from zitadel_auth.integrations.wsgi import OversizeBody, request_from_environ


def _environ(stream: io.BytesIO, **extra: Any) -> dict[str, Any]:
    return {
        "REQUEST_METHOD": "POST",
        "PATH_INFO": "/orders",
        "SERVER_NAME": "app.example.com",
        "wsgi.url_scheme": "https",
        "wsgi.input": stream,
        **extra,
    }


def test_reads_a_body_without_a_length_up_to_the_end_of_the_input() -> None:
    environ = _environ(io.BytesIO(b"abc"), **{"wsgi.input_terminated": True})
    assert request_from_environ(environ).body == b"abc"


def test_reads_a_body_with_a_length() -> None:
    environ = _environ(io.BytesIO(b"abcdef"), CONTENT_LENGTH="3")
    assert request_from_environ(environ).body == b"abc"


def test_puts_the_body_back_for_the_application() -> None:
    environ = _environ(io.BytesIO(b"abc"), CONTENT_LENGTH="3")
    request_from_environ(environ)
    assert environ["wsgi.input"].read() == b"abc"


@pytest.mark.parametrize(
    ("stream", "extra"),
    [
        (io.BytesIO(b"x" * MAX_BODY), {"wsgi.input_terminated": True}),
        (io.BytesIO(b"x" * MAX_BODY), {"CONTENT_LENGTH": str(MAX_BODY)}),
        (io.BytesIO(b""), {"CONTENT_LENGTH": str(MAX_BODY + 10)}),
    ],
)
def test_refuses_a_body_over_the_limit_instead_of_truncating_it(
    stream: io.BytesIO, extra: dict[str, Any]
) -> None:
    with pytest.raises(OversizeBody):
        request_from_environ(_environ(stream, **extra))
