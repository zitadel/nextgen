from zitadel_auth.telemetry.telemetry import ZitadelAttributes


def test_MetricNames() -> None:
    names = [
        value
        for name, value in vars(ZitadelAttributes).items()
        if not name.startswith("_") and isinstance(value, str)
    ]
    assert names and len(names) == len(set(names))
    assert all(value == value.lower() and " " not in value for value in names)
