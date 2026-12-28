"""The public names of this library against its section of parity.json."""

import importlib
import json
import pkgutil
from pathlib import Path

import zitadel_auth

_ROOT = Path(__file__).resolve().parents[1]
_SHARED = json.loads((_ROOT.parent / "auth-testdata" / "parity.json").read_text())
_SECTION = _SHARED.get("python") or json.loads((_ROOT / "parity-section.json").read_text())


def _public_names() -> set[str]:
    names = set(zitadel_auth.__all__)
    for found in pkgutil.walk_packages(zitadel_auth.__path__, "zitadel_auth."):
        if ".integrations" not in found.name:
            module = importlib.import_module(found.name)
            names.update(name for name in vars(module) if not name.startswith("_"))
    return names


def test_Parity() -> None:
    names = _public_names()
    missing = [
        f"{area}: {one}" for area, all in _SECTION.items() for one in all if one not in names
    ]
    assert not missing
