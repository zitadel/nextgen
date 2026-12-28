"""Records the shared vector cases that passed, for the parity test of auth-testdata."""

from collections.abc import Generator
from typing import Any

import pytest
import vectors


def pytest_sessionstart(session: pytest.Session) -> None:
    vectors.RECORD.unlink(missing_ok=True)


def pytest_runtest_setup(item: pytest.Item) -> None:
    vectors.reached.clear()


@pytest.hookimpl(wrapper=True)
def pytest_runtest_makereport(item: pytest.Item, call: Any) -> Generator[None, Any, Any]:
    report = yield
    if report.when == "call" and report.passed:
        ran = set(vectors.reached)
        for value in (
            getattr(item, "callspec", None).params.values() if hasattr(item, "callspec") else ()
        ):
            found = vectors.identities.get(id(value))
            if found is not None:
                ran.add(found)
        for line in sorted(ran):
            vectors.passed(line)
    return report
