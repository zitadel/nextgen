"""The reads of the signed-in person's own data in the hosted mode."""

from __future__ import annotations

from collections.abc import Callable, Mapping
from typing import Any

Query = Mapping[str, str] | None
Read = Callable[[str, bool, Query], Any]


class ZitadelMe:
    """Ten reads with the session cookie. ``project_id`` in the query replaces the project."""

    def __init__(self, read: Read) -> None:
        self._read = read

    def profile(self, query: Query = None) -> Any:
        return self._read("users/me", True, query)

    def user_schema(self, query: Query = None) -> Any:
        return self._read("users/me/schema", True, query)

    def session_details(self, query: Query = None) -> Any:
        return self._read("sessions/me", True, query)

    def sessions(self, query: Query = None) -> Any:
        return self._read("users/me/sessions", True, query)

    def passkeys(self, query: Query = None) -> Any:
        return self._read("users/me/passkeys", True, query)

    def identity_links(self, query: Query = None) -> Any:
        return self._read("users/me/identity_links", True, query)

    def consents(self, query: Query = None) -> Any:
        return self._read("users/me/consents", True, query)

    def password_state(self, query: Query = None) -> Any:
        return self._read("users/me/password", True, query)

    def access_tokens(self, query: Query = None) -> Any:
        return self._read("users/me/personal_access_tokens", False, query)

    def teams(self, query: Query = None) -> Any:
        return self._read("users/me/teams", True, query)
