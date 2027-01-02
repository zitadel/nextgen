import datetime
import gc
import http.server
import socket
import ssl
import threading
from pathlib import Path

import pytest
from cryptography import x509
from cryptography.hazmat.primitives import hashes, serialization
from cryptography.hazmat.primitives.asymmetric import ec
from cryptography.x509.oid import NameOID

from zitadel_auth.client import address as address_module
from zitadel_auth.client.address import checked_transport, is_private_address, resolve_host
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.port.transport import Headers, Request

_ADDRESSES = {
    "private": [
        "0.0.0.0",
        "0.1.2.3",
        "10.0.0.1",
        "100.64.0.1",
        "100.100.100.200",
        "127.0.0.1",
        "169.254.169.254",
        "172.16.0.1",
        "192.0.0.192",
        "192.0.2.1",
        "192.88.99.1",
        "192.168.1.1",
        "198.18.0.1",
        "198.19.255.1",
        "198.51.100.1",
        "203.0.113.1",
        "224.0.0.1",
        "240.0.0.1",
        "255.255.255.255",
        "::",
        "::1",
        "::127.0.0.1",
        "::ffff:127.0.0.1",
        "64:ff9b::a9fe:a9fe",
        "64:ff9b:1::a00:1",
        "100::1",
        "2001::1",
        "2001:db8::1",
        "2002:7f00:1::",
        "3fff::1",
        "fc00::1",
        "fd00::1",
        "fe80::1",
        "fec0::1",
        "ff02::1",
    ],
    "public": [
        "1.1.1.1",
        "8.8.8.8",
        "100.128.0.1",
        "193.0.0.1",
        "2001:4860:4860::8888",
        "2606:4700:4700::1111",
    ],
}


def _certificate(tmp_path: Path) -> tuple[str, str]:
    key = ec.generate_private_key(ec.SECP256R1())
    name = x509.Name([x509.NameAttribute(NameOID.COMMON_NAME, "pinned.test")])
    now = datetime.datetime.now(datetime.UTC)
    certificate = (
        x509.CertificateBuilder()
        .subject_name(name)
        .issuer_name(name)
        .public_key(key.public_key())
        .serial_number(1)
        .not_valid_before(now - datetime.timedelta(days=1))
        .not_valid_after(now + datetime.timedelta(days=1))
        .add_extension(x509.SubjectAlternativeName([x509.DNSName("pinned.test")]), False)
        .add_extension(x509.BasicConstraints(ca=True, path_length=None), True)
        .sign(key, hashes.SHA256())
    )
    cert, secret = tmp_path / "cert.pem", tmp_path / "key.pem"
    cert.write_bytes(certificate.public_bytes(serialization.Encoding.PEM))
    secret.write_bytes(
        key.private_bytes(
            serialization.Encoding.PEM,
            serialization.PrivateFormat.PKCS8,
            serialization.NoEncryption(),
        )
    )
    return str(cert), str(secret)


def _an_event_stream_releases_its_socket(port: int, monkeypatch: pytest.MonkeyPatch) -> None:
    with monkeypatch.context() as patch:
        patch.setattr(address_module, "resolve_host", lambda host: ["127.0.0.1"])
        patch.setattr(address_module, "is_private_address", lambda address: False)
        request = Request(f"https://pinned.test:{port}/events", live=True)
        answer = address_module.checked_transport(request, 5)
    assert answer.stream is not None
    sock = answer.stream._answer.reader._sock  # type: ignore[attr-defined]
    gc.disable()
    try:
        assert b"".join(answer.stream) == b"data: 1\n\n"
        assert sock.fileno() == -1
    finally:
        gc.enable()


@pytest.mark.parametrize("address", _ADDRESSES["private"])
def test_RefusesTheSharedAddress(address: str) -> None:
    assert is_private_address(address)


@pytest.mark.parametrize("address", _ADDRESSES["public"])
def test_AllowsTheSharedAddress(address: str) -> None:
    assert not is_private_address(address)


@pytest.mark.parametrize(
    "address", ["127.0.0.1", "10.1.2.3", "169.254.169.254", "::1", "fd00::1", "::ffff:7f00:1"]
)
def test_Refuses(address: str) -> None:
    assert is_private_address(address)


@pytest.mark.parametrize(
    "address",
    [
        "::7f00:1",
        "0:0:0:0:0:ffff:127.0.0.1",
        "64:ff9b::7f00:1",
        "64:ff9b:1::a00:1",
        "2002:7f00:1::",
        "2001:0:4136:e378::1",
        "2001:db8::1",
        "3fff::1",
        "fec0::1",
        "ff02::1",
        "100::1",
        "192.0.0.192",
        "192.0.2.1",
        "192.88.99.1",
        "198.18.0.1",
        "198.19.255.255",
        "198.51.100.1",
        "203.0.113.1",
        "224.0.0.1",
        "240.0.0.1",
        "255.255.255.255",
        "not an address",
        "fe80::1%en0",
    ],
)
def test_RefusesTheSpecialAddress(address: str) -> None:
    assert is_private_address(address)


@pytest.mark.parametrize("address", ["93.184.216.34", "172.32.0.1", "2606:4700::1111"])
def test_Takes(address: str) -> None:
    assert not is_private_address(address)


def test_GivesTheAddressesOfAHost() -> None:
    assert resolve_host("127.0.0.1") == ["127.0.0.1"]


def test_RefusesThePrivateAddressAtConnectTimeAndSendsNothing() -> None:
    listener = socket.create_server(("127.0.0.1", 0))
    try:
        port = listener.getsockname()[1]
        request = Request(
            f"https://127.0.0.1:{port}/token", "GET", Headers({"authorization": "Bearer secret"})
        )
        with pytest.raises(ZitadelAuthError, match="server_refused"):
            checked_transport(request, 5)
        listener.setblocking(False)
        with pytest.raises(BlockingIOError):
            listener.accept()
    finally:
        listener.close()


def test_OnlyPublicAddressesAreDialed(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    # The connection goes to the checked address, with the TLS name and Host of the server.
    cert, key = _certificate(tmp_path)
    context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    context.load_cert_chain(cert, key)
    names: list[str | None] = []
    context.sni_callback = lambda sock, name, ctx: names.append(name)
    hosts: list[str | None] = []

    class Handler(http.server.BaseHTTPRequestHandler):
        def do_GET(self) -> None:
            if self.path == "/events":
                # Kept alive, so that nothing but the client closes the socket.
                self.protocol_version = "HTTP/1.1"
                self.send_response(200)
                self.send_header("content-type", "text/event-stream")
                self.send_header("content-length", "9")
                self.end_headers()
                self.wfile.write(b"data: 1\n\n")
                return
            hosts.append(self.headers["host"])
            self.send_response(302)
            self.send_header("location", "https://elsewhere.test/")
            self.end_headers()

        def log_message(self, *args: object) -> None:
            pass

    server = http.server.HTTPServer(("127.0.0.1", 0), Handler)
    server.socket = context.wrap_socket(server.socket, server_side=True)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    port = server.server_port
    trusted = ssl.create_default_context(cafile=cert)
    monkeypatch.setattr(address_module.ssl, "create_default_context", lambda: trusted)
    try:
        connection = address_module._Pinned("pinned.test", port, "127.0.0.1", 5)
        connection.request("GET", "/")
        assert connection.getresponse().status == 302
        connection.close()
        assert names == ["pinned.test"] and hosts == [f"pinned.test:{port}"]
        _an_event_stream_releases_its_socket(port, monkeypatch)
    finally:
        server.shutdown()
        server.server_close()
    # A name that leads to a private address is never dialed.
    monkeypatch.setattr(address_module, "resolve_host", lambda host: ["93.184.216.34", "10.0.0.1"])
    with pytest.raises(ZitadelAuthError, match="server_refused"):
        address_module.checked_transport(Request("https://mixed.example.com/"), 1)
