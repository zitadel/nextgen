from zitadel_auth.telemetry.telemetry import ZitadelAttributes


def test_NamesSevenDifferentMetricsOfTheLibrary() -> None:
    names = [
        value
        for name, value in vars(ZitadelAttributes).items()
        if not name.startswith("_") and isinstance(value, str)
    ]
    assert names and len(names) == len(set(names))
    assert all(value == value.lower() and " " not in value for value in names)
    metrics = [
        value for name, value in vars(ZitadelAttributes).items() if name.startswith("METRIC_")
    ]
    assert len(metrics) == 7 and len(set(metrics)) == 7
    assert all(value.startswith("zitadel.auth.") for value in metrics)

