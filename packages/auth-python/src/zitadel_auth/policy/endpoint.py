"""The gate in front of an MCP server: tokens, policies, COAZ and sessions."""

from __future__ import annotations

import contextlib
import hashlib
import json
import re
import threading
import uuid
from collections.abc import Mapping, Sequence
from dataclasses import dataclass, replace
from typing import Any, Protocol
from urllib.parse import unquote, urlsplit, urlunsplit

from zitadel_auth.authorize.authorize import ZitadelAssurance, meets_assurance
from zitadel_auth.authzen.authzen import (
    ZitadelAuthZenConfig,
    ZitadelAuthZenDecider,
    ZitadelCoazEvaluator,
)
from zitadel_auth.authzen.expression import ZitadelExpressionEvaluator
from zitadel_auth.credential.token import ZitadelAccessToken
from zitadel_auth.dialect.dialect import (
    ZitadelExpectation,
    ZitadelPrincipal,
    ZitadelTokenVerifier,
)
from zitadel_auth.failure.failure import ZitadelAuthError, config_invalid
from zitadel_auth.guard.guard import ZitadelRefuse, refuse
from zitadel_auth.identifier.identifier import ZitadelRole, ZitadelScope
from zitadel_auth.internal.text import LOOPBACK, origin, to_json
from zitadel_auth.policy.card import ZitadelServerCard, ai_catalog, server_card
from zitadel_auth.policy.coaz import (
    COAZ_KEY,
    coaz_error,
    coaz_questions,
    needs_decision,
    questions_of,
    record,
)
from zitadel_auth.policy.filter import (
    MAX_PAGES,
    Asked,
    Context,
    Entry,
    ListFilter,
    Rules,
    warn,
)
from zitadel_auth.policy.message import LISTINGS, OPEN, fold, parse_strict
from zitadel_auth.policy.policy import ACCESS_KEY, ZitadelPolicy, parse_policy
from zitadel_auth.policy.question import (
    ZitadelToolCall,
    ZitadelToolContext,
    ZitadelUrlAnswer,
    ZitadelUrlQuestion,
    ZitadelUrlQuestions,
    ZitadelUrlQuestionState,
)
from zitadel_auth.port.transport import Headers, Request, Response, Stream
from zitadel_auth.proof.dpop import (
    allows_bearer,
    binding_challenges,
    check_binding,
    read_token,
    scheme_checker,
)
from zitadel_auth.proof.signature import ZitadelProofChecker
from zitadel_auth.resource.resource import ZitadelResourceDocument
from zitadel_auth.telemetry.telemetry import ZitadelAttributes, observe, server


@dataclass
class ZitadelMcpAuthInfo:
    token: str
    client_id: str
    scopes: list[str]
    extra: dict[str, Any]
    expires_at: float | None = None

    def __repr__(self) -> str:
        return "ZitadelMcpAuthInfo([redacted])"


class ZitadelMcpHandler(Protocol):
    """The MCP server behind the gate, for example ``ZitadelMcpAsgiHandler``."""

    def fetch(
        self,
        request: Request,
        auth_info: ZitadelMcpAuthInfo | None = None,
        parsed_body: Any = None,
    ) -> Response: ...


@dataclass(frozen=True, kw_only=True)
class ZitadelMcpEndpointOptions:
    resource_url: str
    metadata_url: str | None = None
    verifier: ZitadelTokenVerifier | None = None
    audiences: Sequence[str] | None = None
    scopes: Sequence[ZitadelScope] = ()
    callers: Sequence[str] | None = None
    body_limit: int = 1024 * 1024
    hosts: Sequence[str] | None = None
    origins: Sequence[str] = ()
    anonymous_listing: bool = True
    visible_to_everyone: bool | None = None
    rules_per_request: bool = False
    mfa_acr_values: Sequence[str] | None = None
    proofs: Sequence[ZitadelProofChecker] = ()
    decider: ZitadelCoazEvaluator | None = None
    authzen: str | None = None
    expression_evaluator: ZitadelExpressionEvaluator | None = None


def _decision_point(auth: Any, options: ZitadelMcpEndpointOptions) -> ZitadelCoazEvaluator | None:
    if options.authzen is None:
        return options.decider
    if options.decider is not None:
        raise config_invalid("decider")
    if options.authzen == "":
        raise config_invalid("authzen")
    return ZitadelAuthZenDecider(auth, ZitadelAuthZenConfig(endpoint=options.authzen))


_MAX_SUBSCRIPTIONS = 19
_EXPOSED = "Mcp-Session-Id, WWW-Authenticate, DPoP-Nonce"
_ALLOWED_HEADERS = (
    "Authorization, Content-Type, Accept, DPoP, Last-Event-ID, Mcp-Session-Id, "
    "Mcp-Protocol-Version, Mcp-Method, Mcp-Name"
)
_PARAMETER_HEADER = re.compile(r"mcp-param-[!#$%&'*+.^_`|~0-9a-z-]+", re.I)
_SESSION_SECONDS = 24 * 60 * 60
_MAX_ANONYMOUS = 1000
_IDLE_SECONDS = 30 * 60
_MAX_SESSION_RULES = 100
_MODERN_PROTOCOL = "2026-07-28"


def _misspelled(value: Any, names: Sequence[str]) -> bool:
    """A key that differs from a named one only by its letter case."""
    if isinstance(value, list):
        return any(_misspelled(item, names) for item in value)
    if not isinstance(value, dict):
        return False
    return any(
        (key not in names and any(fold(name) == fold(key) for name in names))
        or _misspelled(item, names)
        for key, item in value.items()
    )


def _properties(schema: Any) -> list[str]:
    if isinstance(schema, list):
        return [name for one in schema for name in _properties(one)]
    if not isinstance(schema, dict):
        return []
    declared = list(record(schema.get("properties")))
    return declared + [name for one in schema.values() for name in _properties(one)]


def _mapped(mapping: Any) -> list[str]:
    paths = re.finditer(
        r"""arguments((?:\??\.\??[A-Za-z_]\w*|\[\s*\\?["'][^"'\\]*\\?["']\s*\])+)""",
        to_json(mapping),
    )
    return [name for found in paths for name in re.findall(r"[A-Za-z_]\w*", found[1])]


_DEFAULT_PORTS = {"http": 80, "https": 443, "ws": 80, "wss": 443, "ftp": 21}


def _href(address: str) -> str | None:
    """The address as a server that reads it as a URL sees it."""
    address = address.strip("".join(map(chr, range(33))))
    address = re.sub(r"[\t\r\n]", "", address)
    found = re.match(r"([A-Za-z][A-Za-z0-9+.-]*):(.*)\Z", address, re.S)
    if found is None:
        return None
    scheme, rest = found[1].lower(), found[2]
    special = scheme in _DEFAULT_PORTS or scheme == "file"
    if special:
        rest = rest.replace("\\", "/")
    fragment = query = None
    if "#" in rest:
        rest, fragment = rest.split("#", 1)
    if "?" in rest:
        rest, query = rest.split("?", 1)

    def encode(text: str, extra: str) -> str:
        return "".join(
            "".join(f"%{b:02X}" for b in c.encode("utf-8", "replace"))
            if ord(c) < 32 or ord(c) > 126 or c in extra
            else c
            for c in text
        )

    authority = None
    if special:
        rest = rest.lstrip("/") if scheme != "file" else rest.removeprefix("//")
        authority, slash, tail = rest.partition("/")
        path = slash + tail or "/"
    elif rest.startswith("//"):
        authority, slash, tail = rest[2:].partition("/")
        path = slash + tail
    else:
        path = rest
    if authority is not None:
        user, at, host = authority.rpartition("@")
        if special:
            host = host.lower()
            name, colon, port = host.rpartition(":")
            if colon and "]" not in port:
                if port and not port.isdigit():
                    return None
                if not port or int(port) == _DEFAULT_PORTS.get(scheme):
                    host = name
            if not host and scheme != "file":
                return None
            if re.search(r"[\s<>^|%]", host):
                return None
        authority = f"{user}{at}{host}"
    if path.startswith("/"):
        segments: list[str] = []
        parts = path[1:].split("/")
        for index, segment in enumerate(parts):
            read = segment.lower().replace("%2e", ".")
            last = index == len(parts) - 1
            if read == "..":
                if segments:
                    segments.pop()
                if last:
                    segments.append("")
            elif read == ".":
                if last:
                    segments.append("")
            else:
                segments.append(segment)
        path = "/" + "/".join(segments)
        path = encode(path, ' "<>`{}')
    else:
        path = encode(path, "")
    out = f"{scheme}:" + ("" if authority is None else f"//{authority}") + path
    if query is not None:
        out += "?" + encode(query, ' "<>' + ("'" if special else ""))
    if fragment is not None:
        out += "#" + encode(fragment, ' "<>`')
    return out


def _read_as_written(address: str) -> bool:
    """False for an address that a server can read as another one."""
    if _href(address) is None or re.search(r"[\x00-\x1f\x7f-\x9f\\#]", address):
        return False
    scheme = address.split(":", 1)[0]
    if scheme != scheme.lower():
        return False
    rest = address[len(scheme) + 1 :]
    if rest.startswith("//"):
        host = re.match(r"//([^/?]*)", rest)
        name = host[1] if host else ""
        if scheme in ("http", "https", "ws", "wss", "file") and name != name.lower():
            return False
        rest = rest[2 + len(name) :]
    for found in re.finditer("%", address):
        digits = address[found.start() + 1 : found.start() + 3]
        code = int(digits, 16) if re.fullmatch(r"[0-9A-Fa-f]{2}", digits) else 0
        if code < 0x20 or code == 0x7F or re.match(r"[/\\%\-._~0-9A-Za-z]", chr(code)):
            return False
    segments = rest.split("?")[0].split("/")
    return all(
        s not in (".", "..") and (s != "" or at in (0, len(segments) - 1))
        for at, s in enumerate(segments)
    )


def _bare(address: str) -> str:
    """The address without what a server can ignore, to find a disguised one."""
    href = re.sub(r"^([^:/?#]+://)[^/?#]*@", r"\1", _href(address) or address)
    path = href.split("?")[0]
    with contextlib.suppress(UnicodeDecodeError):
        path = unquote(path, errors="strict")
    colon = path.find(":") + 1
    segments = [s for s in path[colon:].split("/") if s not in ("", ".", "..")]
    if path[colon:].startswith("//") and segments:
        segments[0] = re.sub(r"\.*(?::(?=$))?\Z", "", segments[0])
        segments[0] = re.sub(r"\.+(?=:\d+\Z)", "", segments[0])
    return f"{path[:colon]}{'/'.join(segments)}"


def _template(uri: str) -> Any:
    """The matcher of a resource template, the one of the MCP SDK, so that the endpoint
    and the server never read a URI in two ways. Without the SDK, a close copy of it."""
    try:
        from mcp.shared.uri_template import UriTemplate
    except ImportError:
        return _plain_template(uri)
    parsed = UriTemplate.parse(uri)
    return lambda name: name == uri or parsed.match(name) is not None


def _plain_template(uri: str) -> Any:
    pattern = ""
    for index, part in enumerate(re.split(r"\{([^{}]*)\}", uri)):
        if index % 2 == 0:
            pattern += re.escape(part)
            continue
        operator = part[0] if part and part[0] in "+#./?&;" else ""
        explode = "*" in part
        if operator in ("+", "#"):
            pattern += ("#" if operator == "#" else "") + "(.+)"
        elif operator in ("?", "&"):
            names = part[1:].replace("*", "").split(",")
            for at, name in enumerate(names):
                lead = "\\?" if operator == "?" and at == 0 else "&"
                pattern += f"{lead}{re.escape(name)}=([^&]+)"
        elif operator == "/":
            pattern += "/([^/]+(?:/[^/]+)*)" if explode else "/([^/,]+)"
        elif operator == ".":
            pattern += "\\.([^/,]+)"
        else:
            pattern += "([^/]+(?:,[^/]+)*)" if explode else "([^/,]+?)"
    compiled = re.compile(pattern)
    return lambda name: name == uri or compiled.fullmatch(name) is not None


def _as_served(message: dict[str, Any]) -> list[dict[str, Any]]:
    params = record(message.get("params"))
    uri = params.get("uri")
    normal = _href(uri) if isinstance(uri, str) else None
    if normal is None or normal == uri:
        return [message]
    served = {**message, "params": {**params, "uri": normal}}
    match message.get("method"):
        case "resources/read":
            return [served]
        case "resources/subscribe" | "resources/unsubscribe":
            return [message, served]
    return [message]


def _owner(principal: ZitadelPrincipal | None) -> str:
    if principal is None:
        return "anonymous"
    claims = principal.claims
    client = claims.get("client_id") or claims.get("azp")
    return to_json([principal.kind, claims.get("iss"), client, principal.id])


def _has_role(access: ZitadelPolicy, principal: ZitadelPrincipal) -> bool:
    roles = access.roles or ()
    return not roles or all(principal.holds(ZitadelRole.from_string(r)) for r in roles)


def _subscribed(message: dict[str, Any]) -> list[dict[str, Any]] | None:
    if message.get("method") != "subscriptions/listen":
        return [message]
    notifications = record(message.get("params")).get("notifications")
    if notifications is not None and not isinstance(notifications, dict):
        return None
    uris = record(notifications).get("resourceSubscriptions")
    uris = [] if uris is None else uris
    if not isinstance(uris, list) or any(not isinstance(u, str) for u in uris):
        return None
    if len(uris) > _MAX_SUBSCRIPTIONS:
        return None
    return [message] + [
        {"id": message.get("id"), "method": "resources/subscribe", "params": {"uri": uri}}
        for uri in uris
    ]


def _entry_of(method: str, params: Mapping[str, Any]) -> tuple[str, Any] | None:
    match method:
        case "tools/call":
            return "tools", params.get("name")
        case "prompts/get":
            return "prompts", params.get("name")
        case "resources/read" | "resources/subscribe" | "resources/unsubscribe":
            return "resources", params.get("uri")
        case "completion/complete":
            ref = record(params.get("ref"))
            if ref.get("type") == "ref/prompt":
                return "prompts", ref.get("name")
            return "resources", ref.get("uri")
    return None


def _auth_info(
    principal: ZitadelPrincipal, token: str, calls: Mapping[Any, ZitadelToolCall] | None = None
) -> ZitadelMcpAuthInfo:
    expiry = principal.claims.get("exp")
    team = principal.team
    extra: dict[str, Any] = {
        "principal": principal,
        "team": team,
        "roles": [str(r) for r in principal.roles(team) if principal.holds(r)],
        "acr": principal.acr,
        "amr": principal.amr,
        "authTime": principal.auth_time,
    }
    if calls is not None:
        extra["calls"] = calls
    return ZitadelMcpAuthInfo(
        token=token,
        client_id=str(principal.client_id or ""),
        scopes=[str(s) for s in principal.scopes],
        expires_at=expiry if type(expiry) in (int, float) else None,
        extra=extra,
    )


def caller(auth_info: ZitadelMcpAuthInfo | None) -> ZitadelPrincipal | None:
    principal = None if auth_info is None else auth_info.extra.get("principal")
    return principal if isinstance(principal, ZitadelPrincipal) else None


class ZitadelMcpEndpoint:
    def __init__(
        self, auth: Any, handler: ZitadelMcpHandler, options: ZitadelMcpEndpointOptions
    ) -> None:
        resource = urlsplit(options.resource_url)
        local = (resource.hostname or "") in LOOPBACK
        if not resource.hostname or (
            resource.scheme != "https" and not (local and resource.scheme == "http")
        ):
            raise config_invalid("resourceUrl")
        metadata_url = (
            options.metadata_url
            or ZitadelResourceDocument(resource=options.resource_url, issuers=[]).url
        )
        if origin(metadata_url) != origin(options.resource_url):
            raise config_invalid("metadataUrl")
        if not 64 * 1024 <= options.body_limit <= 16 * 1024 * 1024:
            raise config_invalid("bodyLimit")
        if options.callers is not None and not options.callers:
            raise config_invalid("callers")
        if (
            scheme_checker(options.proofs) is not None
            and not allows_bearer(options.proofs)
            and options.anonymous_listing
        ):
            raise config_invalid("anonymousListing")
        if any(str(a) != str(options.resource_url) for a in options.audiences or ()):
            warn(config_invalid("audiences"))
        if options.visible_to_everyone not in (None, True, False):
            raise config_invalid("visibleToEveryone")
        origins = set()
        for one in (options.resource_url, *options.origins):
            parts = urlsplit(one)
            if not parts.scheme or not parts.hostname:
                raise config_invalid("origins")
            origins.add(origin(one))
        self._origins = origins
        self._resource = resource
        self._auth = auth
        self._handler = handler
        self._options = options
        self.coaz = _decision_point(auth, options)
        self.visible_to_everyone = options.visible_to_everyone
        self._metadata_url = metadata_url
        netloc = resource.netloc.rsplit("@", 1)[-1]
        self._hosts = {self._host_of(h) for h in (options.hosts or [netloc])}
        self._callers = tuple(options.callers or ("user",))
        self._questions = ZitadelUrlQuestions(auth, options.resource_url)
        self._lists = ListFilter(self)
        self._rules: Rules | None = None
        self._anonymous: dict[str, list[Any]] = {}
        # The streams that were opened without a token, by session.
        self._streams: dict[str, set[Stream]] = {}
        self._relisted = float("-inf")
        self._sessions: dict[str, Rules] = {}
        self._lock = threading.Lock()

    def server_card(self, card: ZitadelServerCard) -> Any:
        return server_card(self._options.resource_url, card)

    def ai_catalog(self, cards: Sequence[str] | None = None) -> Any:
        own = urlsplit(self._options.resource_url)
        path = f"{own.path.removesuffix('/')}/server-card"
        return ai_catalog(cards or [urlunsplit(own._replace(path=path))])

    def ask_url(
        self, context: ZitadelToolContext, question: ZitadelUrlQuestion
    ) -> ZitadelUrlQuestionState:
        return self._questions.ask(context, question)

    def ask_consent(
        self, context: ZitadelToolContext, error: ZitadelAuthError
    ) -> ZitadelUrlQuestionState:
        """Offers the consent page of a consent_required error as URL mode elicitation."""
        return self._questions.consent(context, error)

    def url_answer(self, request: Request) -> ZitadelUrlAnswer:
        return self._questions.answer(request)

    def metadata(self) -> Response:
        """The protected resource metadata, with the scopes of the rules."""
        return ZitadelResourceDocument(
            resource=self._options.resource_url,
            issuers=[self._auth.issuer],
            scopes=[ZitadelScope.from_string(s) for s in self._scopes()],
            proofs=self._options.proofs,
        ).to_response()

    def _scopes(self) -> list[str]:
        try:
            rules: Rules | None = self.load(None, None)
        except Exception:
            rules = None
        scopes = dict.fromkeys(str(s) for s in self._options.scopes)
        if rules is not None:
            for entry in (*rules.tools, *rules.prompts, *rules.resources):
                found = record(record(entry.meta).get(ACCESS_KEY)).get("scopes")
                if isinstance(found, list):
                    scopes.update(dict.fromkeys(str(s) for s in found))
        return list(scopes)

    def _with_scopes(self, response: Response) -> Response:
        challenge = response.headers.get("www-authenticate")
        if response.status != 401 or challenge is None or 'scope="' in challenge:
            return response
        scopes = self._scopes()
        if scopes:
            response.headers.set(
                "www-authenticate",
                challenge.replace(
                    "resource_metadata=", f'scope="{" ".join(scopes)}", resource_metadata='
                ),
            )
        return response

    def fetch(self, request: Request) -> Response:
        return self._shared(request, self._with_scopes(self._serve(request)))

    def _shared(self, request: Request, response: Response) -> Response:
        sent = request.headers.get("origin")
        if (
            sent is None
            or not self._allows_origin(sent)
            or request.path == urlsplit(self._metadata_url).path
        ):
            return response
        headers = response.headers.copy()
        headers.set("access-control-allow-origin", sent)
        headers.set("access-control-expose-headers", _EXPOSED)
        headers.add("vary", "Origin")
        return replace(response, headers=headers)

    def _allows_origin(self, header: str) -> bool:
        if not re.fullmatch(r"[a-z][a-z0-9+.-]*://[^/?#@\\]+", header, re.I):
            return False
        try:
            return origin(header) in self._origins
        except ValueError:
            return False

    def _host_of(self, host: str) -> str:
        port = ":443" if self._resource.scheme == "https" else ":80"
        return host.lower().removesuffix(port)

    def _serve(self, request: Request) -> Response:
        metadata_path = urlsplit(self._metadata_url).path
        if request.method == "GET" and request.path == metadata_path:
            return self.metadata()
        host = request.headers.get("host") or urlsplit(request.url).netloc
        if self._host_of(host) not in self._hosts:
            return Response(421)
        sent = request.headers.get("origin")
        if sent is not None and not self._allows_origin(sent):
            return Response(403)
        if (
            sent is not None
            and request.method == "OPTIONS"
            and "access-control-request-method" in request.headers
        ):
            return Response(204, self._preflight(request))
        body: bytes | None = None
        parsed: Any = None
        if request.method == "POST":
            body = request.body
            if len(body) > self._options.body_limit:
                return Response(413)
            try:
                parsed = parse_strict(body.decode("utf-8"))
            except ValueError:
                return Response(400)
        method = record(parsed).get("method")
        added = Headers()
        if method != "tools/call":
            response = self._handle(request, body, parsed, {}, added)
        else:
            attributes = {ZitadelAttributes.MCP_METHOD: method, **server(self._auth.issuer)}
            response = self._observed(request, body, parsed, attributes, added)
        if not len(added):
            return response
        headers = response.headers.copy()
        for name, value in added:
            headers.add(name, value)
        return replace(response, headers=headers)

    def _observed(
        self,
        request: Request,
        body: bytes | None,
        parsed: Any,
        attributes: dict[str, Any],
        added: Headers,
    ) -> Response:
        response: Response | None = None
        try:
            with observe(ZitadelAttributes.SPAN_MCP_CALL, attributes) as published:
                response = self._handle(request, body, parsed, published, added)
                code = response.__dict__.get("_zitadel_code")
                if code is None and response.status >= 500:
                    code = "server_unavailable"
                elif code is None and response.status >= 400:
                    code = "token_invalid"
                if code is not None:
                    raise ZitadelAuthError(code)
        except ZitadelAuthError:
            # The span carries the reason of a refusal; the answer stays.
            if response is None:
                raise
        return response

    def _preflight(self, request: Request) -> Headers:
        asked = [
            name.strip()
            for name in (request.headers.get("access-control-request-headers") or "").split(",")
        ]
        allowed = [_ALLOWED_HEADERS, *(n for n in asked if _PARAMETER_HEADER.fullmatch(n))]
        return Headers(
            {
                "access-control-allow-methods": "GET, POST, DELETE",
                "access-control-allow-headers": ", ".join(allowed),
                "access-control-max-age": "600",
            }
        )

    def _handle(
        self,
        request: Request,
        body: bytes | None,
        parsed: Any,
        attributes: dict[str, Any],
        added: Headers,
    ) -> Response:
        sent = read_token(request)
        scheme, token = sent.scheme, sent.token
        if sent.invalid:
            return self._refuse(400, "token_invalid", {"error": "invalid_request"}, scheme)
        principal: ZitadelPrincipal | None = None
        if token is not None:
            try:
                principal = self._verify(token)
            except ZitadelAuthError as error:
                if error.temporary:
                    return self._response(
                        refuse(503, error.code, headers=[("retry-after", "5")]), error.code
                    )
                return self._refuse(401, error.code, {"error": "invalid_token"}, scheme)
            refused = self._check_proofs(request, scheme, principal, added)
            if refused is not None:
                return refused
        elif request.headers.get("authorization"):
            return self._refuse(401, "login_required")
        session = request.headers.get("mcp-session-id")
        calls: dict[Any, ZitadelToolCall] = {}
        context: Context | None = None
        version = request.headers.get("mcp-protocol-version")
        if request.method == "POST":
            if isinstance(parsed, list):
                return Response(400)
            message = record(parsed)
            method = message.get("method")
            params = record(message.get("params"))
            if str(method) in LISTINGS and params.get("cursor") is not None:
                # The gate reads the whole list, so it always starts at the first page.
                params = {k: v for k, v in params.items() if k != "cursor"}
                parsed = {**message, "params": params}
                message = parsed
                body = to_json(parsed).encode()
            listed_as = None if principal is None else _auth_info(principal, token or "")
            decisions: list[tuple[dict[str, Any], list[Any]]] = []
            stranger = None if session is None else self._check_session(session, principal)
            if session is not None and stranger is None:
                context = Context(session, version)
            if method == "tools/call":
                call = ZitadelToolCall(params.get("name"), params.get("arguments"))
                id = message.get("id")
                calls[id if isinstance(id, str | int) else None] = call
            targets = _subscribed(message)
            if targets is None:
                return Response(400)
            for target in targets:
                mappings: list[Any] = []
                refused = self._check(target, principal, listed_as, mappings, context, scheme)
                if refused is not None:
                    if refused.status == 503 and stranger is not None:
                        return stranger
                    return refused
                decisions += [(asked, mappings) for asked in _as_served(target)]
            if stranger is not None:
                return stranger
            for asked, mappings in decisions:
                if principal is not None:
                    refused = self._decide(principal, asked, mappings)
                    if refused is not None:
                        return refused
        elif principal is None and not (
            self._options.anonymous_listing and request.method in ("GET", "DELETE")
        ):
            return self._refuse(401, "login_required")
        else:
            if principal is not None:
                refused = self._check_caller(principal, scheme)
                if refused is not None:
                    return refused
            stranger = None if session is None else self._check_session(session, principal)
            if stranger is not None:
                return stranger
            context = None if session is None else Context(session, version)
        headers = request.headers.copy()
        if scheme == "DPoP" and token is not None:
            headers.set("authorization", f"Bearer {token}")
        forwarded = Request(request.url, request.method, headers, body or b"")
        for call in calls.values():
            attributes[ZitadelAttributes.MCP_TOOL] = call.name
        info = None if principal is None else _auth_info(principal, token or "", calls)
        answer = self._handler.fetch(forwarded, info, parsed)
        if request.method == "DELETE" and session is not None and answer.ok:
            with self._lock:
                self._anonymous.pop(self._session_key(session), None)
        made = answer.headers.get("mcp-session-id")
        if made is not None and made != session:
            refused = self._bind_session(made, principal)
            if refused is not None:
                return refused
        if answer.stream is not None and principal is None and session is not None:
            self._watch(self._session_key(session), answer.stream)
        method = str(record(parsed).get("method") or "")
        return self._lists.filtered(
            answer,
            Asked(
                listing=LISTINGS.get(method),
                principal=principal,
                list_as=None if principal is None else _auth_info(principal, token or ""),
                context=context,
                id=record(parsed).get("id"),
            ),
        )

    # Sessions: a session belongs to the first caller with a token that uses it.

    def _watch(self, key: str, stream: Stream) -> None:
        """A stream without a token ends when its session gets an owner."""
        with self._lock:
            self._streams.setdefault(key, set()).add(stream)

        def forget() -> None:
            with self._lock:
                found = self._streams.get(key)
                if found is not None:
                    found.discard(stream)
                    if not found:
                        del self._streams[key]

        stream.on_close(forget)
        # A claim may have come between the check of the session and here.
        try:
            if self._auth.services.cache.get(key) != "anonymous":
                stream.close()
        except Exception as error:
            warn(error)
            stream.close()

    def _end_streams(self, key: str) -> None:
        with self._lock:
            found = self._streams.pop(key, set())
        for stream in found:
            stream.close()

    def _session_key(self, session: str) -> str:
        digest = hashlib.sha256(session.encode("utf-8", "surrogatepass")).hexdigest()
        return f"zitadel:mcp:session:{digest}"

    def _check_session(self, session: str, principal: ZitadelPrincipal | None) -> Response | None:
        mine = _owner(principal)

        def unknown() -> Response:
            return self._refused(Response(404), "permission_missing")

        try:
            key = self._session_key(session)
            cache, locker = self._auth.services.cache, self._auth.services.locker
            owner = cache.get(key)
            if owner == mine and principal is not None:
                with self._lock:
                    self._anonymous.pop(key, None)
                return self._bind_session(session, principal)
            if owner != "anonymous":
                return unknown()
            with locker.lock(key, lease_seconds=10, wait_seconds=5):
                now = cache.get(key)
                if now != "anonymous" and now != mine:
                    return unknown()
                if principal is None or self._check_caller(principal) is None:
                    cache.put(key, mine, _SESSION_SECONDS)
                    if principal is not None:
                        self._end_streams(key)
                    with self._lock:
                        if principal is not None:
                            self._anonymous.pop(key, None)
                        elif key in self._anonymous:
                            self._anonymous[key][1] = self._auth.services.clock.now()
                return None
        except Exception as error:
            warn(error)
            return self._unavailable()

    def _bind_session(self, session: str, principal: ZitadelPrincipal | None) -> Response | None:
        try:
            key = self._session_key(session)
            self._auth.services.cache.put(key, _owner(principal), _SESSION_SECONDS)
            if principal is not None:
                self._end_streams(key)
            if principal is None:
                with self._lock:
                    evicted = self._make_room(key)
                    self._anonymous[key] = [session, self._auth.services.clock.now()]
                if evicted is not None:
                    self._close(*evicted)
        except Exception as error:
            warn(error)
            return self._unavailable()
        return None

    def _make_room(self, next_key: str) -> tuple[str, str] | None:
        idle = self._auth.services.clock.now() - _IDLE_SECONDS
        oldest: tuple[str, list[Any]] | None = None
        for key, entry in list(self._anonymous.items()):
            if entry[1] < idle:
                del self._anonymous[key]
            elif oldest is None or entry[1] < oldest[1][1]:
                oldest = (key, entry)
        if oldest is None or next_key in self._anonymous or len(self._anonymous) < _MAX_ANONYMOUS:
            return None
        del self._anonymous[oldest[0]]
        return oldest[0], oldest[1][0]

    def _close(self, key: str, session: str) -> None:
        cache, locker = self._auth.services.cache, self._auth.services.locker
        try:
            with locker.lock(key, lease_seconds=10, wait_seconds=5):
                if cache.get(key) != "anonymous":
                    return
                cache.put(key, "closed", _SESSION_SECONDS)
            self._end_streams(key)
            self._handler.fetch(
                Request(
                    self._options.resource_url,
                    "DELETE",
                    Headers({"mcp-session-id": session}),
                )
            )
        except Exception as error:
            warn(error)

    def _unavailable(self) -> Response:
        return self._response(
            refuse(503, "server_unavailable", headers=[("retry-after", "5")]),
            "server_unavailable",
        )

    # The hooks of the list filter.

    def changed(self) -> None:
        self._rules = None
        self._sessions.clear()

    def questions_of(
        self, principal: ZitadelPrincipal, message: dict[str, Any], mappings: Sequence[Any]
    ) -> Any:
        return questions_of(
            principal=principal,
            message=message,
            mappings=mappings,
            audiences=[
                str(self._options.resource_url),
                *(str(a) for a in self._options.audiences or ()),
            ],
            evaluator=self._options.expression_evaluator,
        )

    def may_call(self, meta: Any, principal: ZitadelPrincipal | None, list_name: str) -> bool:
        one = record(meta)
        mapping = one.get(COAZ_KEY)
        if mapping is not None and self.coaz is None:
            warn(config_invalid("decider"))
        if mapping is not None and (self.coaz is None or principal is None):
            return False
        try:
            access = parse_policy(one[ACCESS_KEY]) if ACCESS_KEY in one else ZitadelPolicy()
        except ZitadelAuthError:
            return False
        if access.public:
            return True
        team = access.team
        if principal is None or (
            team is not None and team.argument is not None and list_name == "resources"
        ):
            return False
        needs_team = team is not None and (team.required is True or team.argument is not None)
        return (
            self._is_caller(access, principal)
            and _has_role(access, principal)
            and not (needs_team and principal.team is None)
            and not (
                principal.kind == "service" and self._check_login(access, principal, []) is not None
            )
        )

    def _is_caller(self, access: ZitadelPolicy, principal: ZitadelPrincipal) -> bool:
        return principal.kind in self._callers and principal.kind in (
            access.callers or self._callers
        )

    def _verify(self, token: str) -> ZitadelPrincipal:
        audiences = self._options.audiences or [self._options.resource_url]
        verifier = self._options.verifier or self._auth.token_verifier
        return verifier.verify(
            ZitadelAccessToken(token),
            ZitadelExpectation(self._auth.config.issuer, tuple(str(a) for a in audiences)),
        )

    def _response(self, refused: ZitadelRefuse, code: str) -> Response:
        response = (
            refused.problem.to_response(refused.headers)
            if refused.problem is not None
            else Response(refused.status, refused.headers)
        )
        return self._refused(response, code)

    def _refused(self, response: Response, code: str) -> Response:
        response.__dict__["_zitadel_code"] = str(code)
        return response

    def _check_proofs(
        self,
        request: Request,
        scheme: str,
        principal: ZitadelPrincipal,
        added: Headers,
    ) -> Response | None:
        proofs = self._options.proofs
        url = urlsplit(request.url)
        path = url.path if scheme_checker(proofs) is None else self._resource.path or "/"
        seen = Request(
            urlunsplit(url._replace(path=path)), request.method, request.headers, request.body
        )
        headers, refusal = check_binding(
            seen, self._options.resource_url, scheme, principal.claims, proofs
        )
        for name, value in headers:
            added.add(name, value)
        if refusal is None:
            return None
        if refusal.status != 401:
            return self._response(
                refuse(refusal.status, refusal.code, headers=[("retry-after", "5")]), refusal.code
            )
        return self._refuse(401, refusal.code, {"error": refusal.name}, scheme)

    def _refuse(
        self,
        status: int,
        code: str,
        values: Mapping[str, Any] | None = None,
        scheme: str = "",
        bound: bool = False,
    ) -> Response:
        fields = {**(values or {}), "resource_metadata": self._metadata_url}
        challenge = None
        if status == 401 or values is not None:
            challenge = binding_challenges(fields, scheme, self._options.proofs)
            if bound:
                challenge = [
                    replace(c, **fields, scheme="DPoP") for c in challenge if c.scheme == "DPoP"
                ]
        return self._response(
            refuse(status, code, challenge=challenge, problem_details=status == 500), code
        )

    def _check_caller(
        self, principal: ZitadelPrincipal, scheme: str = "", bound: bool = False
    ) -> Response | None:
        if principal.kind not in self._callers:
            return self._refuse(403, "permission_missing")
        scopes = self._options.scopes
        if not all(principal.has_scope(s) for s in scopes):
            return self._refuse(
                403,
                "permission_missing",
                {"error": "insufficient_scope", "scope": tuple(str(s) for s in scopes)},
                scheme,
                bound,
            )
        return None

    def _check(
        self,
        message: dict[str, Any],
        principal: ZitadelPrincipal | None,
        list_as: ZitadelMcpAuthInfo | None,
        mappings: list[Any],
        context: Context | None,
        scheme: str,
    ) -> Response | None:
        method = message.get("method")
        params = record(message.get("params"))
        named = _entry_of(method, params) if isinstance(method, str) else None

        def denied() -> Response:
            if principal is None:
                return self._refuse(401, "login_required")
            return self._refuse(403, "permission_missing")

        if named is None:
            is_text = isinstance(method, str)
            unknown = (
                is_text and method not in OPEN and not str(method).startswith("notifications/")
            )
            if unknown and any(params.get(key) is not None for key in ("name", "uri", "ref")):
                return denied()
            anonymous = (
                is_text
                and self._options.anonymous_listing
                and (method in OPEN or str(method).startswith("notifications/"))
            )
            if principal is not None:
                return self._check_caller(principal, scheme)
            decided = (
                self.coaz is not None and needs_decision(method) and str(method) not in LISTINGS
            )
            return None if anonymous and not decided else self._refuse(401, "login_required")
        list_name, name = named
        entries: list[ZitadelPolicy] = []
        names: list[str] = []
        try:
            as_ = None if principal is None else list_as
            rules = self.load(as_, context)
            forms = [name] if isinstance(name, str) else []
            normal = _href(forms[0]) if list_name == "resources" and forms else None
            if normal is not None:
                forms.append(normal)

            def find() -> list[Entry]:
                return [e for e in rules.of(list_name) if any(e.match(f) for f in forms)]

            matches = find()
            now = self._auth.services.clock.now()
            stale = now - self._relisted >= 1
            if not matches and not self._options.rules_per_request and stale:
                self._relisted = now
                self._rules = None
                rules = self.load(as_, context)
                matches = find()
            served = None if method == "completion/complete" else normal
            address = list_name == "resources" and method != "completion/complete"
            written = forms[0] if address and forms else None
            single = [e.address for e in rules.resources if e.address is not None]
            disguised = (
                written is not None
                and written not in single
                and (
                    not _read_as_written(written)
                    or any(_bare(other) == _bare(written) for other in single)
                )
            )
            if (
                not matches
                or disguised
                or (served is not None and not any(e.match(served) for e in matches))
            ):
                return denied()
            for entry in matches:
                mapping = record(entry.meta).get(COAZ_KEY)
                if mapping is not None:
                    if self.coaz is None:
                        raise config_invalid("decider")
                    coaz_questions(mapping)
                    mappings.append(mapping)
                one = record(entry.meta)
                access = parse_policy(one[ACCESS_KEY]) if ACCESS_KEY in one else ZitadelPolicy()
                names += entry.names
                if access.team is not None and access.team.argument is not None:
                    names.append(access.team.argument)
                if mapping is not None:
                    names += _mapped(mapping)
                entries.append(access)
        except Exception as error:
            warn(error)
            if isinstance(error, ZitadelAuthError) and error.code == "config_invalid":
                return self._refuse(500, "config_invalid")
            return self._unavailable()
        proofs = self._options.proofs
        unprovable = any(
            (a.proof == "dpop" and scheme_checker(proofs) is None)
            or (a.public is True and not allows_bearer(proofs))
            for a in entries
        )
        if principal is None and (mappings or unprovable):
            bound = any(a.proof == "dpop" for a in entries)
            return self._refuse(401, "login_required", None, scheme, bound)
        if unprovable:
            warn(config_invalid("access"))
            return self._refuse(500, "config_invalid")
        for access in entries:
            refused = self._apply(
                access, principal, record(params.get("arguments")), list_name, scheme
            )
            if refused is not None:
                return refused
        takes = method in ("tools/call", "prompts/get")
        if takes and _misspelled(params.get("arguments"), names):
            return Response(400)
        return None

    def _decide(
        self, principal: ZitadelPrincipal, message: dict[str, Any], mappings: Sequence[Any]
    ) -> Response | None:
        coaz = self.coaz
        if coaz is None or not needs_decision(message.get("method")):
            return None
        id = message.get("id")

        def denied(code: int) -> Response:
            reason = "config_invalid" if code == -32602 else "permission_missing"
            return self._refused(coaz_error(id, code), reason)

        try:
            questions = self.questions_of(principal, message, mappings)
            if questions is None:
                return denied(-32001)
            if any(one.resource.id == "" for one in questions):
                return denied(-32602)
            answers = coaz.evaluate(questions)
            if len(answers) != len(questions):
                return denied(-32603)
            return None if all(a.allowed is True for a in answers) else denied(-32001)
        except Exception as error:
            warn(error)
            invalid = isinstance(error, ZitadelAuthError) and error.code == "config_invalid"
            return denied(-32602 if invalid else -32603)

    def _apply(
        self,
        access: ZitadelPolicy,
        principal: ZitadelPrincipal | None,
        args: Mapping[str, Any],
        list_name: str,
        scheme: str,
    ) -> Response | None:
        if access.public:
            return None if principal is None else self._check_caller(principal, scheme)
        bound = access.proof == "dpop"
        scopes = tuple(
            dict.fromkeys([*(str(s) for s in self._options.scopes), *(access.scopes or ())])
        )
        if principal is None:
            values: dict[str, Any] | None = {"scope": scopes} if scopes else None
            return self._refuse(401, "login_required", values, scheme, bound)
        if bound and scheme != "DPoP":
            values = {"error": "invalid_token", **({"scope": scopes} if scopes else {})}
            return self._refuse(401, "proof_invalid", values, scheme, True)
        if not self._is_caller(access, principal) or not _has_role(access, principal):
            return self._refuse(403, "permission_missing")
        team = access.team
        if team is not None and team.argument is not None and list_name == "resources":
            return self._refuse(500, "config_invalid")
        if team is not None and (
            (team.required is True and principal.team is None)
            or (
                team.argument is not None
                and (principal.team is None or args.get(team.argument) != principal.team)
            )
        ):
            return self._refuse(403, "permission_missing")
        if not all(principal.has_scope(ZitadelScope.from_string(s)) for s in scopes):
            return self._refuse(
                403,
                "permission_missing",
                {"error": "insufficient_scope", "scope": scopes},
                scheme,
                bound,
            )
        return self._check_login(access, principal, scopes, scheme)

    def _check_login(
        self,
        access: ZitadelPolicy,
        principal: ZitadelPrincipal,
        scopes: Sequence[str],
        scheme: str = "",
    ) -> Response | None:
        login = access.login
        if login is None or (not login.mfa and login.max_age_seconds is None and not login.acr):
            return None
        if principal.kind == "service":
            return self._refuse(403, "permission_missing")
        mfa_acr_values = (
            self._options.mfa_acr_values or self._auth.options.mfa_acr_values or ("mfa",)
        )
        leeway = self._auth.config.leeway_seconds
        if meets_assurance(
            ZitadelAssurance(bool(login.mfa), login.max_age_seconds, login.acr),
            acr=principal.acr,
            amr=principal.amr,
            auth_time=principal.auth_time,
            now=self._auth.services.clock.now(),
            leeway_seconds=60 if leeway is None else leeway,
            mfa_acr_values=mfa_acr_values,
        ):
            return None
        acr = login.acr or (tuple(mfa_acr_values) if login.mfa else ())
        values: dict[str, Any] = {"error": "insufficient_user_authentication"}
        if scopes:
            values["scope"] = tuple(scopes)
        if acr:
            values["acr_values"] = tuple(acr)
        if login.max_age_seconds is not None:
            values["max_age_seconds"] = login.max_age_seconds
        return self._refuse(401, "assurance_required", values, scheme, access.proof == "dpop")

    # The rules are the ``_meta`` of the lists of the server.

    def load(self, as_: ZitadelMcpAuthInfo | None, context: Context | None) -> Rules:
        if self._options.rules_per_request:
            try:
                return self._list(as_, None)
            except Exception:
                if context is None:
                    raise
                return self._list(as_, context)
        try:
            rules = self._rules
            if rules is None:
                rules = self._rules = self._list(None, None)
            return rules
        except Exception:
            if context is None:
                raise
            return self._in_session(context)

    def _in_session(self, context: Context) -> Rules:
        rules = self._sessions.get(context.session)
        if rules is None:
            rules = self._list(None, context)
            if len(self._sessions) >= _MAX_SESSION_RULES:
                self._sessions.pop(next(iter(self._sessions)))
            self._sessions[context.session] = rules
        return rules

    def _list(self, as_: ZitadelMcpAuthInfo | None, context: Context | None) -> Rules:
        def entries(method: str, name_of_field: str, key: str) -> list[Entry]:
            out: list[Entry] = []
            cursor: Any = None
            for _ in range(MAX_PAGES):
                params = {} if cursor is None else {"cursor": cursor}
                result = self.call(method, params, as_, context)
                for item in result.get(name_of_field) or ():
                    one = record(item)
                    name = str(one.get(key))
                    declared = one.get("arguments")
                    match = (
                        _template(name)
                        if key == "uriTemplate"
                        else (lambda other, name=name: other == name)
                    )
                    out.append(
                        Entry(
                            match,
                            one.get("_meta"),
                            name if key == "uri" else None,
                            [str(record(a).get("name")) for a in declared]
                            if isinstance(declared, list)
                            else _properties(one.get("inputSchema")),
                        )
                    )
                cursor = result.get("nextCursor")
                if cursor is None:
                    return out
            raise ZitadelAuthError("server_unavailable")

        return Rules(
            entries("tools/list", "tools", "name"),
            entries("prompts/list", "prompts", "name"),
            entries("resources/list", "resources", "uri")
            + entries("resources/templates/list", "resourceTemplates", "uriTemplate"),
        )

    def call(
        self,
        method: str,
        params: dict[str, Any],
        as_: ZitadelMcpAuthInfo | None,
        context: Context | None,
    ) -> dict[str, Any]:
        session: dict[str, str] = {}
        if context is not None:
            session["mcp-session-id"] = context.session
            if context.version is not None:
                session["mcp-protocol-version"] = context.version
        answered = self._post(method, params, session, as_)
        if answered is None:
            meta = {
                "io.modelcontextprotocol/protocolVersion": _MODERN_PROTOCOL,
                "io.modelcontextprotocol/clientInfo": {"name": "zitadel-endpoint", "version": "1"},
                "io.modelcontextprotocol/clientCapabilities": {},
            }
            headers = {"mcp-protocol-version": _MODERN_PROTOCOL, "mcp-method": method}
            answered = self._post(method, {**params, "_meta": meta}, headers, as_)
        if answered is None:
            raise ZitadelAuthError("server_unavailable")
        return answered

    def _post(
        self,
        method: str,
        params: dict[str, Any],
        headers: Mapping[str, str],
        as_: ZitadelMcpAuthInfo | None,
    ) -> dict[str, Any] | None:
        sent = Headers(
            {
                "accept": "application/json, text/event-stream",
                "content-type": "application/json",
                "host": self._resource.netloc,
                **headers,
            }
        )
        if as_ is not None:
            sent.set("authorization", f"Bearer {as_.token}")
        message = {"jsonrpc": "2.0", "id": str(uuid.uuid4()), "method": method, "params": params}
        request = Request(self._options.resource_url, "POST", sent, to_json(message).encode())
        response = self._handler.fetch(request, as_, message)
        text = response.body.decode("utf-8")
        data = [text]
        if (response.headers.get("content-type") or "").startswith("text/event-stream"):
            data = [line[5:] for line in text.split("\n") if line.startswith("data:")]
        for one in data:
            answer = record(json.loads(one.strip() or "null"))
            if "result" in answer:
                return record(answer["result"])
            if record(answer.get("error")).get("code") == -32601:
                return {}
        return None


def mcp(
    auth: Any, handler: ZitadelMcpHandler, options: ZitadelMcpEndpointOptions
) -> ZitadelMcpEndpoint:
    return ZitadelMcpEndpoint(auth, handler, options)


__all__ = [
    "ZitadelMcpAuthInfo",
    "ZitadelMcpEndpoint",
    "ZitadelMcpEndpointOptions",
    "ZitadelMcpHandler",
    "caller",
    "mcp",
]
