import importlib


def test_LoadsThroughRequire() -> None:
    assert hasattr(importlib.import_module("zitadel_auth"), "ZitadelAuth")
