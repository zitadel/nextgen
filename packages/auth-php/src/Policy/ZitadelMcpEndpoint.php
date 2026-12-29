<?php

declare(strict_types=1);

namespace Zitadel\Auth\Policy;

use Mcp\Schema\Request\CallToolRequest;
use Mcp\Schema\Request\ElicitRequest;
use Mcp\Schema\Result\InputRequiredResult;
use Mcp\Server\Authorization\AccessToken;
use Mcp\Server\Capability\RegistryInterface;
use Mcp\Server\RequestContext;
use Mcp\Server\Transport\StreamableHttpTransport;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\MiddlewareInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Authzen\ZitadelAuthZenDecider;
use Zitadel\Auth\Authzen\ZitadelCelSubset;
use Zitadel\Auth\Authzen\ZitadelCoazEvaluatorInterface;
use Zitadel\Auth\Authzen\ZitadelExpressionEvaluatorInterface;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Dialect\ZitadelTokenVerifierInterface;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelCallbackInvalidException;
use Zitadel\Auth\Failure\ZitadelChallenge;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Failure\ZitadelPermissionMissingException;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Guard\ZitadelRefuse;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Internal\AnonymousSessions;
use Zitadel\Auth\Internal\Binding;
use Zitadel\Auth\Internal\CoazQuestions;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Internal\McpRules;
use Zitadel\Auth\Internal\StrictJson;
use Zitadel\Auth\Internal\Telemetry;
use Zitadel\Auth\Proof\ZitadelProofCheckerInterface;
use Zitadel\Auth\Resource\ZitadelProtectedResource;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Telemetry\ZitadelAttributes;
use Zitadel\Auth\ZitadelAuth;

/**
 * PSR-15 middleware in front of an MCP server: it checks every token and applies the access rule
 * of each tool, prompt and resource. Give it to the transport after the CORS and DNS rebinding
 * middleware of the SDK.
 */
final readonly class ZitadelMcpEndpoint implements MiddlewareInterface
{
    private const string PURPOSE = 'mcp-question';
    private const int MAX_SUBSCRIPTIONS = 19;
    /** Who the SDK is told opened a session without a token, also after a caller claimed it. */
    private const string ANONYMOUS = 'com.zitadel/anonymous';
    /** A session that is not used for this long is forgotten, in seconds. */
    private const int SESSION_LIFE = 86_400;
    private const int MAX_PAGES = 100;
    /** For each list method: the member of the result, the name of an entry, its kind and the call. */
    private const array LISTS = [
        'tools/list' => ['tools', 'name', 'tool', 'tools/call'],
        'prompts/list' => ['prompts', 'name', 'prompt', 'prompts/get'],
        'resources/list' => ['resources', 'uri', 'resource', 'resources/read'],
        'resources/templates/list' => ['resourceTemplates', 'uriTemplate', 'template', 'resources/read'],
    ];
    private const array OPEN = ['initialize', 'ping', 'server/discover', 'tools/list', 'prompts/list', 'resources/list', 'resources/templates/list'];

    private const string ALLOWED_HEADERS = 'Authorization, Content-Type, Accept, DPoP, Last-Event-ID, '
        . 'Mcp-Session-Id, Mcp-Protocol-Version, Mcp-Method, Mcp-Name';

    private ZitadelProtectedResource $resource;
    private McpRules $rules;
    /** The decider of the questions of the COAZ mappings; null when there is none. */
    private ?ZitadelCoazEvaluatorInterface $decider;
    private CoazQuestions $questions;
    private AnonymousSessions $anonymousSessions;
    private \Uri\Rfc3986\Uri $address;

    /** @var list<ZitadelProofCheckerInterface> */
    private array $proofs;

    /** @var list<string> */
    private array $hosts;

    /** @var list<string> */
    private array $origins;

    /**
     * @param list<ZitadelAudience> $audiences accepted audiences, instead of the address; ZITADEL v4 needs the project ID
     * @param list<ZitadelPrincipalKind> $callers
     * @param list<ZitadelProofCheckerInterface> $proofs
     * @param list<ZitadelScope> $scopes every one of them is needed for each call with a token
     * @param list<string> $mfaAcrValues
     * @param bool $anonymousListing lets a caller without a token list the entries; on by default
     * @param list<string> $hosts the served `Host` values; the host of the address by default
     * @param list<string> $origins further `Origin` values of browser clients; the origin of the
     *                              address is always accepted
     * @param bool $visibleToEveryone lists every entry to every caller who can list, also an
     *                                entry that the caller cannot call. It allows no call. A
     *                                rule can override it per entry
     */
    public function __construct(
        private ZitadelAuth $auth,
        RegistryInterface $registry,
        private ZitadelResourceUrl $resourceUrl,
        private array $audiences = [],
        ?ZitadelTokenVerifierInterface $verifier = null,
        private array $callers = [ZitadelPrincipalKind::User],
        private bool $anonymousListing = true,
        private array $mfaAcrValues = ['mfa'],
        private int $bodyLimit = 1_048_576,
        array $hosts = [],
        ?ZitadelCoazEvaluatorInterface $decider = null,
        ?string $authzen = null,
        ZitadelExpressionEvaluatorInterface $expressions = new ZitadelCelSubset(),
        array $proofs = [],
        array $origins = [],
        private bool $visibleToEveryone = false,
        private array $scopes = [],
    ) {
        $this->proofs = $proofs;
        if ($authzen === '') {
            throw new ZitadelConfigInvalidException('authzen', 'must not be empty');
        }
        if ($authzen !== null && $decider !== null) {
            throw new ZitadelConfigInvalidException('authzen', 'and decider are both given');
        }
        $this->decider = $authzen === null ? $decider : new ZitadelAuthZenDecider($auth, $authzen);
        if ($bodyLimit < 65_536 || $bodyLimit > 16_777_216) {
            throw new ZitadelConfigInvalidException('bodyLimit', 'must be between 64 KiB and 16 MiB');
        }
        if ($callers === []) {
            throw new ZitadelConfigInvalidException('callers', 'must not be empty');
        }
        // Without bearer tokens nothing is served to a caller without one.
        if (Binding::schemeChecker($proofs) !== null && !Binding::allowsBearer($proofs) && $anonymousListing) {
            throw new ZitadelConfigInvalidException('anonymousListing', 'must be off when every token needs a proof');
        }
        foreach ($auth->options->consentOrigins as $origin) {
            $uri = \Uri\Rfc3986\Uri::parse($origin);
            if ($uri === null || $uri->getScheme() !== 'https' || self::originOf($uri) !== $origin) {
                throw new ZitadelConfigInvalidException('consentOrigins', 'must be https origins');
            }
        }
        $this->resource = $auth->resource($resourceUrl, $audiences, scopes: $scopes, callers: $callers, verifier: $verifier, proofs: $proofs);
        $this->anonymousSessions = new AnonymousSessions($auth->services, $resourceUrl->value);
        $this->rules = new McpRules($registry);
        $this->questions = new CoazQuestions($expressions);
        $this->address = new \Uri\Rfc3986\Uri($resourceUrl->value);
        $port = $this->address->getPort();
        $this->hosts = array_map(
            $this->withoutDefaultPort(...),
            $hosts !== [] ? $hosts : [$this->address->getRawHost() . ($port === null ? '' : ':' . $port)],
        );
        $this->origins = array_map(self::normalizedOrigin(...), [$this->origin(), ...$origins]);
        if ($audiences !== []) {
            $auth->services->logger->warning('The MCP server accepts a shared audience.');
        }
    }

    #[\Override]
    public function process(ServerRequestInterface $request, RequestHandlerInterface $handler): ResponseInterface
    {
        return $this->withScopes($this->served($request, $handler));
    }

    /**
     * Every 401 says which scopes a new login can ask for. A refusal that names the scopes of its
     * entry keeps them.
     */
    private function withScopes(ResponseInterface $response): ResponseInterface
    {
        $challenge = $response->getHeaderLine('WWW-Authenticate');
        if ($response->getStatusCode() !== 401 || $challenge === '' || str_contains($challenge, 'scope="')) {
            return $response;
        }
        $configured = array_map(static fn(ZitadelScope $s): string => $s->value, $this->scopes);
        try {
            $scopes = array_values(array_unique([...$configured, ...$this->rules->scopes()]));
        } catch (ZitadelConfigInvalidException) {
            $scopes = $configured;
        }
        if ($scopes === []) {
            return $response;
        }

        return $response->withHeader('WWW-Authenticate', str_replace('resource_metadata=', 'scope="' . implode(' ', $scopes) . '", resource_metadata=', $challenge));
    }

    private function served(ServerRequestInterface $request, RequestHandlerInterface $handler): ResponseInterface
    {
        if (!$this->hostAllowed($request)) {
            return $this->status(421);
        }
        // A page of another origin must not use the server (MCP transports, DNS rebinding).
        if ($request->hasHeader('Origin') && !in_array(self::requestedOrigin($request->getHeaderLine('Origin')), $this->origins, true)) {
            return $this->status(403);
        }
        $origin = $request->getHeaderLine('Origin');
        if ($origin === '') {
            return $this->serve($request, $handler);
        }
        // A browser sends no token with a preflight. It asks and does nothing.
        $response = $request->getMethod() === 'OPTIONS' && $request->hasHeader('Access-Control-Request-Method')
            ? $this->status(204)
                ->withHeader('Access-Control-Allow-Methods', 'GET, POST, DELETE')
                ->withHeader('Access-Control-Allow-Headers', self::allowedHeaders($request))
                ->withHeader('Access-Control-Max-Age', '600')
            : $this->serve($request, $handler);

        return $response->withHeader('Access-Control-Allow-Origin', $origin)
            ->withHeader('Access-Control-Expose-Headers', 'Mcp-Session-Id, WWW-Authenticate, DPoP-Nonce')
            ->withAddedHeader('Vary', 'Origin');
    }

    private function serve(ServerRequestInterface $request, RequestHandlerInterface $handler): ResponseInterface
    {
        if ($request->getMethod() === 'OPTIONS') {
            return $handler->handle($request);
        }
        $message = [];
        if ($request->getMethod() === 'POST') {
            $stream = $request->getBody();
            if ($stream->isSeekable()) {
                $stream->rewind();
            }
            $body = '';
            while (!$stream->eof() && strlen($body) <= $this->bodyLimit) {
                $body .= $stream->read(8192);
            }
            if (strlen($body) > $this->bodyLimit) {
                return $this->status(413);
            }
            // One message only: the server must decide on the same message as the endpoint.
            $message = Json::object($body);
            if ($message === null || !StrictJson::isUnambiguous($body)) {
                return $this->status(400);
            }
            // A cursor of the client would start the list in the middle of what is filtered.
            if (array_key_exists(is_string($message['method'] ?? null) ? $message['method'] : '', self::LISTS)) {
                $raw = json_decode($body);
                if ($raw instanceof \stdClass && ($raw->params ?? null) instanceof \stdClass && property_exists($raw->params, 'cursor')) {
                    unset($raw->params->cursor);
                    $body = self::encode($raw);
                    $message = Json::object($body) ?? [];
                }
            }
            $request = $request->withBody($this->auth->services->http->streamFactory->createStream($body));
        }
        $method = is_string($message['method'] ?? null) ? $message['method'] : '';
        $params = Json::map($message['params'] ?? null) ?? [];
        if ($method !== 'tools/call') {
            $added = [];
            $code = null;
            $checked = $this->check($request, $handler, $message, $method, $params, $added, $code);

            return self::withHeaders($checked instanceof \Closure ? $checked() : $checked, $added);
        }

        return Telemetry::span(
            ZitadelAttributes::SPAN_MCP_CALL,
            [ZitadelAttributes::MCP_METHOD => $method],
            function (\Closure $set) use ($request, $handler, $message, $method, $params): ResponseInterface {
                $added = [];
                $code = null;
                $checked = $this->check($request, $handler, $message, $method, $params, $added, $code, $set);
                $response = $checked instanceof \Closure ? $checked() : $checked;
                if (!$checked instanceof \Closure || $response->getStatusCode() >= 400) {
                    $set(ZitadelAttributes::ERROR_CODE, ($code ?? self::refusalCode($response))->value);
                }

                return self::withHeaders($response, $added);
            },
        );
    }

    /**
     * Applies the token check and the rules. A refusal is an answer; else it gives the function
     * that runs the server.
     *
     * @param array<array-key, mixed> $message
     * @param array<array-key, mixed> $params
     * @param array<string, string|list<string>> $added gets the headers of the proof, such as a new nonce
     * @param ZitadelErrorCode|null $code gets the code of a refusal that the answer does not tell
     * @param (\Closure(non-empty-string, string): void)|null $set sets a value of the span of a call
     * @return ResponseInterface|\Closure(): ResponseInterface
     */
    private function check(
        ServerRequestInterface $request,
        RequestHandlerInterface $handler,
        array $message,
        string $method,
        array $params,
        array &$added,
        ?ZitadelErrorCode &$code,
        ?\Closure $set = null,
    ): ResponseInterface|\Closure {
        // The token is checked before the rules, so a caller without one learns nothing.
        $principal = null;
        $scheme = Binding::token($request)['scheme'];
        if ($request->hasHeader('Authorization') || array_key_exists('access_token', $request->getQueryParams())) {
            // The `htu` of a proof is the resource address, wherever the endpoint is mounted.
            $result = $this->resource->decide(Binding::schemeChecker($this->proofs) === null
                ? $request
                : $request->withUri($request->getUri()->withPath($this->address->getRawPath()), true));
            if ($result instanceof ZitadelRefuse) {
                $code = $result->errorCode;

                return $result->toResponse($this->auth->services->http->responseFactory, $this->auth->services->http->streamFactory);
            }
            $principal = $result->principal;
            $added = $result->headers;
        }
        $messages = [[$method, $params]];
        $notifications = Json::map($params['notifications'] ?? null) ?? [];
        if ($method === 'subscriptions/listen') {
            $uris = Json::strings($notifications['resourceSubscriptions'] ?? []);
            // Each one is looked up and asked, so one message cannot name any number.
            if (count($uris) > self::MAX_SUBSCRIPTIONS) {
                return $this->status(400);
            }
            foreach ($uris as $uri) {
                $messages[] = ['resources/subscribe', ['uri' => $uri]];
            }
        }
        // Every message with the mappings of its entries, for the decider.
        $decisions = [];
        foreach ($messages as [$name, $data]) {
            $entry = $this->rules->find($name, $data);
            $metas = [$entry['meta'], ...$entry['others'] ?? []];
            $rules = [];
            $mappings = [];
            $mappedNames = [];
            try {
                foreach ($metas as $meta) {
                    $rule = array_key_exists(ZitadelPolicy::KEY, $meta) ? ZitadelPolicy::fromMeta($meta[ZitadelPolicy::KEY]) : null;
                    // A resource has no arguments that could name a team.
                    if ($entry['kind'] === 'resource' && $rule?->team?->argument !== null) {
                        throw new ZitadelConfigInvalidException(ZitadelPolicy::KEY, 'names an argument on a resource');
                    }
                    if (array_key_exists(ZitadelPolicy::COAZ_KEY, $meta)) {
                        if ($this->decider !== null) {
                            $this->questions->check($meta[ZitadelPolicy::COAZ_KEY]);
                        }
                        $mappings[] = $meta;
                        $mappedNames = [...$mappedNames, ...self::mappedNames($meta[ZitadelPolicy::COAZ_KEY])];
                    }
                    if ($rule !== null) {
                        $this->provable($rule);
                    }
                    $rules[] = $rule;
                }
            } catch (ZitadelConfigInvalidException) {
                if ($principal === null) {
                    return $this->challenge(401, [], $scheme);
                }
                $this->auth->services->logger->error('An access rule of the MCP server cannot be read.');

                return $this->status(500);
            }
            // Only a name that the server knows: any other one is free text of the caller.
            if ($set !== null && $entry['found'] && is_string($data['name'] ?? null)) {
                $set(ZitadelAttributes::MCP_TOOL, $data['name']);
            }
            $mapped = $mappings !== [];
            if ($principal !== null && !$entry['found']) {
                return $this->status(403);
            }
            if ($principal !== null && $mapped && $this->decider === null) {
                $this->auth->services->logger->error('An entry has a COAZ mapping, but the endpoint has no decider.');

                return $this->status(500);
            }
            foreach ($rules as $rule) {
                $bound = $rule?->proof === ZitadelProof::DPoP;
                if ($principal === null) {
                    // GET and DELETE carry no message: they read and end the own session.
                    $listing = $this->anonymousListing && $rule === null
                        && (in_array($name, self::OPEN, true) || str_starts_with($name, 'notifications/')
                            || in_array($request->getMethod(), ['GET', 'DELETE'], true));
                    // A policy is about a caller, so a mapped entry needs one, public or not.
                    if (($rule?->public !== true || $mapped) && !$listing) {
                        return $this->challenge(401, $this->needed($rule), $scheme, $bound);
                    }
                } else {
                    // A token that reached this point with the DPoP scheme is bound and proven.
                    if ($bound && $scheme !== Binding::DPOP) {
                        $code = ZitadelErrorCode::ProofInvalid;

                        return $this->challenge(401, ['error' => 'invalid_token', ...$this->needed($rule)], $scheme, true);
                    }
                    if ($rule !== null && !$rule->public) {
                        $refusal = $this->apply($rule, $principal, $data, scheme: $scheme);
                        if ($refusal !== null) {
                            return $refusal;
                        }
                    }
                }
                if (self::misspelled($name, $data, [...$entry['names'] ?? [], ...$mappedNames], $rule)) {
                    return $this->status(400);
                }
            }
            $decisions[] = [$name, $data, $mappings];
        }
        $id = $message['id'] ?? null;
        if ($principal === null) {
            return fn(): ResponseInterface => $this->answer($request, $handler, null, null, $message, $method, $id);
        }
        if ($this->decider !== null) {
            foreach ($decisions as [$name, $data, $mappings]) {
                $refusal = $this->ask($principal, $mappings, $name, $data, $id);
                if ($refusal !== null) {
                    return $refusal;
                }
            }
        }
        // The SDK binds a session to this token, and tools read the caller from it.
        $token = new AccessToken(
            array_map(static fn(ZitadelScope $s): string => $s->value, $principal->scopes),
            [...$principal->claims->all(), 'sub' => $principal->id->value],
        );
        $request = $request->withAttribute(AccessToken::class, $token);

        return fn(): ResponseInterface => $this->answer($request, $handler, $token, $principal, $message, $method, $id);
    }

    /**
     * Runs the server. A list is read to its end and filtered into one page, because a cursor of
     * the server counts the entries that the caller may not see.
     *
     * @param array<array-key, mixed> $message
     */
    private function answer(
        ServerRequestInterface $request,
        RequestHandlerInterface $handler,
        ?AccessToken $token,
        ?ZitadelPrincipal $principal,
        array $message,
        string $method,
        mixed $id,
    ): ResponseInterface {
        $response = $this->inSession($request, $handler, $token, $method);
        if (!array_key_exists($method, self::LISTS) || $response->getStatusCode() >= 400) {
            return $this->filtered($response, $principal, $method, $id);
        }
        $member = self::LISTS[$method][0];
        // The body can be a stream that is read only once.
        $response = $response->withBody($this->auth->services->http->streamFactory->createStream((string) $response->getBody()));
        $first = self::parse($response);
        $result = $first->result ?? null;
        if ($first === null || !$result instanceof \stdClass || !isset($result->nextCursor)) {
            return $this->filtered($response, $principal, $method, $id);
        }
        $entries = [];
        $page = $result;
        for ($read = 1; isset($page->nextCursor); ++$read) {
            $more = $page->{$member} ?? null;
            if ($read >= self::MAX_PAGES || !is_array($more)) {
                return $this->error($id, -32603, 'permission_missing');
            }
            array_push($entries, ...$more);
            $params = [...(Json::map($message['params'] ?? null) ?? []), 'cursor' => $page->nextCursor];
            $body = Json::encode([...$message, 'params' => $params]);
            $next = $request->withBody($this->auth->services->http->streamFactory->createStream($body));
            $page = self::parse($this->inSession($next, $handler, $token, $method))->result ?? null;
            if (!$page instanceof \stdClass) {
                return $this->error($id, -32603, 'permission_missing');
            }
        }
        $more = $page->{$member} ?? null;
        if (!is_array($more)) {
            return $this->error($id, -32603, 'permission_missing');
        }
        $result->{$member} = [...$entries, ...$more];
        unset($result->nextCursor);
        $whole = $response->withHeader('Content-Type', 'application/json')
            ->withBody($this->auth->services->http->streamFactory->createStream(self::encode($first)));

        return $this->filtered($whole, $principal, $method, $id);
    }

    /** The message of an answer, also of one that comes as a stream. Null when there is none. */
    private static function parse(ResponseInterface $response): ?\stdClass
    {
        $body = (string) $response->getBody();
        if (str_contains(strtolower($response->getHeaderLine('Content-Type')), 'text/event-stream')) {
            $data = array_filter(explode("\n", $body), static fn(string $line): bool => str_starts_with($line, 'data:'));
            $body = trim(substr(array_last($data) ?? '', 5));
        }
        $message = json_decode($body);

        return $message instanceof \stdClass ? $message : null;
    }

    private static function encode(\stdClass $message): string
    {
        return json_encode($message, JSON_THROW_ON_ERROR | JSON_UNESCAPED_SLASHES | JSON_PRESERVE_ZERO_FRACTION);
    }

    /** The code of a refusal of the endpoint, as its span records it. */
    private static function refusalCode(ResponseInterface $response): ZitadelErrorCode
    {
        $error = ZitadelChallenge::fromHeader($response->getHeader('WWW-Authenticate')[0] ?? '')?->parameters['error'] ?? null;

        return match ($response->getStatusCode()) {
            200 => ZitadelErrorCode::tryFrom(self::reason($response)) ?? ZitadelErrorCode::PermissionMissing,
            401 => match ($error) {
                'insufficient_user_authentication' => ZitadelErrorCode::AssuranceRequired,
                'invalid_token' => ZitadelErrorCode::TokenInvalid,
                default => ZitadelErrorCode::LoginRequired,
            },
            403, 404 => ZitadelErrorCode::PermissionMissing,
            500 => ZitadelErrorCode::ConfigInvalid,
            503 => ZitadelErrorCode::ServerUnavailable,
            default => ZitadelErrorCode::TokenInvalid,
        };
    }

    private static function reason(ResponseInterface $response): string
    {
        $error = self::parse($response)->error ?? null;
        $reason = $error instanceof \stdClass ? $error->message ?? null : null;

        return is_string($reason) ? $reason : '';
    }

    /**
     * Runs the server, so that a session which was opened without a token goes on after a login:
     * the first caller with a token claims it, and it then never changes its owner. The SDK binds
     * a session to one principal for good, so it is told the same one for both. It is told only
     * for a session that the cache knows: else the SDK compares the caller of the token itself.
     */
    private function inSession(
        ServerRequestInterface $request,
        RequestHandlerInterface $handler,
        ?AccessToken $token,
        string $method,
    ): ResponseInterface {
        $cache = $this->auth->services->cache;
        $key = fn(string $session): string => 'zitadel:mcp:session:' . hash('sha256', Json::encode([$this->resourceUrl->value, $session]));
        $session = $request->getHeaderLine('Mcp-Session-Id');
        $anonymous = $token === null;
        if ($session !== '') {
            $known = $key($session);
            $owner = $cache->get($known . ':owner');
            $open = $owner === null && $cache->get($known . ':open') !== null;
            // Somebody else learns nothing: the answer is the one for an unknown session.
            // A session that was claimed has an owner, and one that a token opened has an opener.
            $holder = $owner ?? $cache->get($known . ':opener');
            $asked = $token === null ? null : hash('sha256', $token->getPrincipal());
            if ($holder === null ? !$open : $holder !== $asked) {
                return $this->status(404);
            }
            if ($token === null) {
                $anonymous = true;
                $cache->put($known . ':open', '1', self::SESSION_LIFE);
                $this->anonymousSessions->used($known);
            } else {
                $caller = hash('sha256', $token->getPrincipal());
                if ($open && $cache->addIfAbsent($known . ':claim', self::SESSION_LIFE)) {
                    $owner = $caller;
                }
                // Another request can claim at the same time, also one of the same caller.
                $owner ??= $cache->get($known . ':owner');
                $anonymous = $owner === $caller;
                if ($anonymous) {
                    $cache->put($known . ':owner', $caller, self::SESSION_LIFE);
                }
                if ($open && $anonymous) {
                    $this->anonymousSessions->forget($known);
                }
            }
        }
        // Only `initialize` opens a session.
        $reservation = null;
        if ($token === null && $session === '' && $method === 'initialize') {
            [$reservation, $dropped] = $this->anonymousSessions->reserve();
            if ($reservation === null) {
                return $this->status(429);
            }
            if ($dropped !== null && $dropped !== '' && $cache->addIfAbsent($key($dropped) . ':claim', self::SESSION_LIFE)) {
                $this->end($request, $handler, $dropped);
            }
        }
        $opened = '';
        try {
            $response = $handler->handle($anonymous ? $request->withAttribute(StreamableHttpTransport::PRINCIPAL_ATTRIBUTE, self::ANONYMOUS) : $request);
            $opened = $response->getHeaderLine('Mcp-Session-Id');
        } finally {
            if ($reservation !== null) {
                $this->anonymousSessions->settle($reservation, $opened === '' ? null : $key($opened), $opened);
            }
        }
        if ($token === null && $session === '' && $opened !== '') {
            $cache->put($key($opened) . ':open', '1', self::SESSION_LIFE);
        }
        if ($token !== null && $session === '' && $opened !== '') {
            $cache->put($key($opened) . ':opener', hash('sha256', $token->getPrincipal()), self::SESSION_LIFE);
        }
        // The opener stays as long as the session is in use.
        if ($session !== '' && $token !== null && $cache->get($key($session) . ':opener') !== null) {
            $cache->put($key($session) . ':opener', hash('sha256', $token->getPrincipal()), self::SESSION_LIFE);
        }
        if ($session !== '' && $anonymous && $request->getMethod() === 'DELETE' && $response->getStatusCode() < 300) {
            $this->anonymousSessions->forget($key($session));
        }

        return $response;
    }

    /**
     * Ends a dropped session in the server too, which would else keep it until it is idle. The
     * `initialize` that needs the room does not fail when this one cannot end.
     */
    private function end(ServerRequestInterface $request, RequestHandlerInterface $handler, string $session): void
    {
        try {
            $handler->handle($request
                ->withMethod('DELETE')
                ->withHeader('Mcp-Session-Id', $session)
                ->withBody($this->auth->services->http->streamFactory->createStream(''))
                ->withAttribute(StreamableHttpTransport::PRINCIPAL_ATTRIBUTE, self::ANONYMOUS));
        } catch (\Throwable $e) {
            $this->auth->services->logger->warning('A dropped MCP session was not ended.', ['exception' => $e]);
        }
    }

    /** The headers that a browser may send. A tool can name its own, which start with `Mcp-Param-`. */
    private static function allowedHeaders(ServerRequestInterface $request): string
    {
        $parameters = array_filter(
            array_map(trim(...), explode(',', $request->getHeaderLine('Access-Control-Request-Headers'))),
            static fn(string $name): bool => preg_match('/^mcp-param-[!#$%&\'*+.^_`|~0-9a-z-]+$/iD', $name) === 1,
        );

        return implode(', ', [self::ALLOWED_HEADERS, ...$parameters]);
    }

    /** The host without the port that the scheme of the address implies. */
    private function withoutDefaultPort(string $host): string
    {
        $port = $this->address->getScheme() === 'https' ? '443' : '80';

        return (string) preg_replace('/:' . $port . '$/D', '', $host);
    }

    /** The caller of a tool, prompt or resource; null without a token. */
    public function caller(RequestContext $context): ?ZitadelPrincipal
    {
        return caller($this->auth, $context);
    }

    /**
     * Asks the user of the call to do something on a page. The question is bound to the user, the
     * tool and its arguments, so the retry of the same call finds the answer, which counts once.
     */
    public function askUrl(RequestContext $context, ZitadelUrlQuestion $question): ZitadelUrlAnswer
    {
        $principal = $this->caller($context) ?? throw new ZitadelLoginRequiredException();
        $request = $context->getRequest();
        if (!$request instanceof CallToolRequest) {
            throw new ZitadelConfigInvalidException('question', 'can be asked only in a tool call');
        }
        $arguments = $request->arguments;
        ksort($arguments);
        $key = 'zitadel:mcp:question:' . hash('sha256', Json::encode([$this->auth->config->issuer->value, $principal->id->value, $request->name, $arguments, $question->path]));
        $cache = $this->auth->services->cache;
        $answered = $cache->get($key . ':answered');
        Telemetry::lookup('mcp', $answered !== null);
        // Only one of two retries at the same time uses the answer.
        if ($answered !== null && $cache->addIfAbsent($key . ':used:' . $answered, 3600)) {
            return new ZitadelUrlAnswer(true);
        }
        $sealed = $this->sealer()->seal(self::PURPOSE, Json::encode([
            'key' => $key,
            'user' => $principal->id->value,
            'expires' => $this->auth->services->clock->now()->getTimestamp() + $question->lifeSeconds,
        ]));
        $page = $this->origin() . $question->path . (str_contains($question->path, '?') ? '&' : '?') . 'question=' . $sealed;

        return new ZitadelUrlAnswer(false, new InputRequiredResult(
            ['url' => ElicitRequest::forUrl($question->message, $page)],
            $context->mintRequestState(['question' => substr($key, -32)]),
        ));
    }

    /**
     * Asks the user to give consent on the page that a `consent_required` error names. The link is
     * only offered, never fetched, and only when it is https on the origin of the login server or
     * one of `consentOrigins`. The consent page must check that it is the user who made the call.
     * The call is retried after the consent, so a retry that still needs it asks again.
     *
     * @throws ZitadelServerRefusedException when the error has no link or the link is not allowed
     * @throws ZitadelPermissionMissingException when the client cannot open a page; the message has no link
     */
    public function askConsent(RequestContext $context, ZitadelServerRefusedException $error): ZitadelUrlAnswer
    {
        $link = $error->consentUrl ?? throw new ZitadelServerRefusedException('The server sent no consent link.');
        if (!$this->allowedConsentLink($link)) {
            throw new ZitadelServerRefusedException('The consent link is not on an allowed origin.');
        }
        if (!$context->getClientGateway()->supportsElicitationUrl()) {
            throw new ZitadelPermissionMissingException('The client cannot open a consent page, so the user cannot give consent.');
        }

        return new ZitadelUrlAnswer(false, new InputRequiredResult(
            ['url' => ElicitRequest::forUrl('Consent is needed to continue.', $link)],
            $context->mintRequestState(['consent' => hash('sha256', $link)]),
        ));
    }

    /** True for an https link on the origin of the login server or one of the `consentOrigins`. */
    private function allowedConsentLink(string $link): bool
    {
        $uri = \Uri\Rfc3986\Uri::parse($link);
        if ($uri === null || $uri->getScheme() !== 'https' || $uri->getRawUserInfo() !== null || ($uri->getHost() ?? '') === '') {
            return false;
        }
        $origin = self::originOf($uri);
        foreach ([$this->auth->config->issuer->value, ...$this->auth->options->consentOrigins] as $allowed) {
            $other = \Uri\Rfc3986\Uri::parse($allowed);
            if ($other !== null && self::originOf($other) === $origin) {
                return true;
            }
        }

        return false;
    }

    private static function originOf(\Uri\Rfc3986\Uri $uri): string
    {
        $port = $uri->getPort();

        return strtolower((string) $uri->getScheme()) . '://' . strtolower((string) $uri->getHost())
            . ($port === null || $port === 443 ? '' : ':' . $port);
    }

    /**
     * Reads the question of the page request. Mount the page behind the login guard: only the
     * user who was asked can complete it.
     */
    public function urlAnswer(ServerRequestInterface $request): ZitadelUrlAnswer
    {
        $value = $request->getQueryParams()['question'] ?? null;
        try {
            $data = is_string($value) ? Json::object($this->sealer()->open(self::PURPOSE, $value)) : null;
        } catch (ZitadelTokenInvalidException) {
            $data = null;
        }
        $key = $data['key'] ?? null;
        $user = $data['user'] ?? null;
        $expires = $data['expires'] ?? null;
        $life = is_int($expires) ? $expires - $this->auth->services->clock->now()->getTimestamp() : 0;
        if (!is_string($key) || !is_string($user) || $life < 1) {
            throw new ZitadelCallbackInvalidException('The question is wrong or too old.');
        }
        $session = $request->getAttribute(ZitadelUserSession::class);
        if (!$session instanceof ZitadelUserSession) {
            throw new ZitadelLoginRequiredException();
        }
        if ($session->userId->value !== (new ZitadelUserId($user))->value) {
            throw new ZitadelPermissionMissingException('The question was asked to another user.');
        }
        $cache = $this->auth->services->cache;

        return new ZitadelUrlAnswer(false, complete: static function () use ($cache, $key, $life): void {
            $cache->put($key . ':answered', bin2hex(random_bytes(16)), $life);
        });
    }

    /** Serves the protected resource metadata (RFC 9728). Mount it at the well-known path. */
    public function metadata(): RequestHandlerInterface
    {
        return $this->document(function (): array {
            $document = $this->resource->document()->jsonSerialize();
            $configured = array_map(static fn(ZitadelScope $s): string => $s->value, $this->scopes);
            $scopes = array_values(array_unique([...$configured, ...$this->rules->scopes()]));
            sort($scopes);

            return $scopes === [] ? $document : [...$document, 'scopes_supported' => $scopes];
        });
    }

    /** Serves the metadata of the login server, for clients that look for it at the MCP server. */
    public function serverMetadata(): RequestHandlerInterface
    {
        return $this->document(fn(): array => $this->auth->discovery->metadata()->values);
    }

    /** Serves the server card. Mount it at the path of the endpoint plus `/server-card`. */
    public function serverCard(ZitadelServerCard $card): RequestHandlerInterface
    {
        // A card without its name, version and description is a mistake of the server.
        if ($card->name === '' || $card->version === '' || $card->description === '') {
            return new readonly class ($this->status(500)) implements RequestHandlerInterface {
                public function __construct(private ResponseInterface $response) {}

                #[\Override]
                public function handle(ServerRequestInterface $request): ResponseInterface
                {
                    return $this->response;
                }
            };
        }

        return $this->document(fn(): array => array_filter([
            'name' => $card->name,
            'version' => $card->version,
            'description' => $card->description,
            'title' => $card->title,
            'websiteUrl' => $card->websiteUrl,
            'remotes' => [[
                'type' => 'streamable-http',
                'url' => $this->resourceUrl->value,
                'supportedProtocolVersions' => ['2026-07-28', '2025-11-25', '2025-06-18'],
            ]],
        ], static fn(mixed $v): bool => $v !== null));
    }

    /** Serves `/.well-known/ai-catalog.json` of the domain. */
    public function aiCatalog(): RequestHandlerInterface
    {
        $card = $this->origin() . rtrim($this->address->getRawPath(), '/') . '/server-card';

        return $this->document(static fn(): array => [
            'specVersion' => '1.0',
            'entries' => [['identifier' => $card, 'mediaType' => 'application/mcp-server-card+json', 'url' => $card]],
        ], 'application/ai-catalog+json');
    }

    /**
     * True when an argument differs from a declared name only in its letter case. A tool that
     * reads its arguments without case would read it, and the endpoint not.
     *
     * @param array<array-key, mixed> $params
     * @param list<string> $names
     */
    /**
     * The names of the arguments that the expressions of a mapping read. A caller may not spell
     * them in another letter case, so they are known names like the ones of the tool.
     *
     * @return list<string>
     */
    private static function mappedNames(mixed $mapping): array
    {
        $paths = preg_match_all('/arguments((?:\??\.\??[A-Za-z_]\w*|\[\s*\\\\?["\'][^"\'\\\\]*\\\\?["\']\s*\])+)/', (string) json_encode($mapping, JSON_UNESCAPED_SLASHES), $matches);

        return $paths === false || $paths === 0 ? [] : array_values(array_unique(array_merge(...array_map(
            static fn(string $path): array => preg_match_all('/[A-Za-z_]\w*/', $path, $names) > 0 ? $names[0] : [],
            $matches[1],
        ))));
    }

    /**
     * @param array<array-key, mixed> $params
     * @param list<string> $names
     */
    private static function misspelled(string $method, array $params, array $names, ?ZitadelPolicy $rule): bool
    {
        if ($method !== 'tools/call' && $method !== 'prompts/get') {
            return false;
        }
        if ($rule?->team?->argument !== null) {
            $names[] = $rule->team->argument;
        }
        $open = [Json::map($params['arguments'] ?? null) ?? []];
        while (($values = array_pop($open)) !== null) {
            foreach ($values as $key => $value) {
                $key = (string) $key;
                if (!in_array($key, $names, true) && array_any(
                    $names,
                    static fn(string $name): bool => preg_match('/^' . preg_quote($name, '/') . '$/iuD', $key) === 1,
                )) {
                    return true;
                }
                if (is_array($value)) {
                    $open[] = $value;
                }
            }
        }

        return false;
    }

    /**
     * Applies a rule in this order: kind of caller, role, team, scope and login.
     *
     * @param array<array-key, mixed> $params
     * @param bool $listing keeps an entry whose refusal tells the client how to pass, which a
     *                      missing scope or a weak login of a user does; no argument is known yet
     */
    private function apply(
        ZitadelPolicy $rule,
        ZitadelPrincipal $principal,
        array $params,
        bool $listing = false,
        ?string $scheme = null,
    ): ?ResponseInterface {
        $bound = $rule->proof === ZitadelProof::DPoP;
        if ($rule->callers !== [] && !in_array($principal->kind, $rule->callers, true)) {
            return $this->status(403);
        }
        $team = $principal->team;
        if ($rule->roles !== [] && ($team === null || !array_all(
            $rule->roles,
            static fn(string $role): bool => $principal->hasRole(new ZitadelRole($role), $team),
        ))) {
            return $this->status(403);
        }
        if ($rule->team !== null) {
            $arguments = Json::map($params['arguments'] ?? null) ?? [];
            if (
                $principal->team === null
                || (!$listing && $rule->team->argument !== null && ($arguments[$rule->team->argument] ?? null) !== $principal->team->value)
            ) {
                return $this->status(403);
            }
        }
        // A service has no login, so no new login can help it.
        if ($listing && $principal->kind === ZitadelPrincipalKind::User) {
            return null;
        }
        if (!$listing && array_any($rule->scopes, static fn(string $s): bool => !$principal->hasScope(new ZitadelScope($s)))) {
            return $this->challenge(403, ['error' => 'insufficient_scope', ...$this->needed($rule)], $scheme, $bound);
        }
        $login = $rule->login;
        if ($login === null || (!$login->mfa && $login->maxAgeSeconds === null && $login->acr === [])) {
            return null;
        }
        // A service has no login, so no new login can fix it.
        if ($principal->kind === ZitadelPrincipalKind::Service) {
            return $this->status(403);
        }
        $assurance = new ZitadelAssurance(
            $login->mfa,
            $login->maxAgeSeconds === null ? null : new \DateInterval('PT' . $login->maxAgeSeconds . 'S'),
            $login->acr,
        );
        $now = $this->auth->services->clock->now()->getTimestamp();
        if ($assurance->isMet($principal->acr, $principal->amr, $principal->authTime, $now, $this->mfaAcrValues, $this->auth->config->leewaySeconds())) {
            return null;
        }
        $parameters = ['error' => 'insufficient_user_authentication', ...$this->needed($rule)];
        $acr = $login->acr !== [] ? $login->acr : ($login->mfa ? $this->mfaAcrValues : []);
        if ($acr !== []) {
            $parameters['acr_values'] = implode(' ', $acr);
        }
        if ($login->maxAgeSeconds !== null) {
            $parameters['max_age'] = (string) $login->maxAgeSeconds;
        }

        return $this->challenge(401, $parameters, $scheme, $bound);
    }

    /** Refuses a rule that the proofs of the endpoint cannot serve. */
    private function provable(ZitadelPolicy $rule): void
    {
        if (
            ($rule->proof === ZitadelProof::DPoP && Binding::schemeChecker($this->proofs) === null)
            || ($rule->public && !Binding::allowsBearer($this->proofs))
        ) {
            throw new ZitadelConfigInvalidException(ZitadelPolicy::KEY, 'does not fit the proofs of the endpoint');
        }
    }

    /** @param array<string, string|list<string>> $headers */
    private static function withHeaders(ResponseInterface $response, array $headers): ResponseInterface
    {
        foreach ($headers as $name => $value) {
            $response = $response->withHeader($name, $value);
        }

        return $response;
    }

    /**
     * The policy enforcement point of COAZ. Every doubt refuses the request.
     *
     * @param list<array<array-key, mixed>> $mappings `_meta` of the entries with a mapping
     * @param array<array-key, mixed> $params
     */
    private function ask(ZitadelPrincipal $principal, array $mappings, string $method, array $params, mixed $id): ?ResponseInterface
    {
        if ($method === '' || in_array($method, ['initialize', 'ping', 'server/discover'], true) || str_starts_with($method, 'notifications/')) {
            return null;
        }
        $deny = fn(int $code, string $reason): ResponseInterface => $this->error($id, $code, $reason);
        try {
            $questions = [];
            foreach ($mappings === [] ? [[]] : $mappings as $meta) {
                $more = $this->questions->questions($principal, $meta, $method, $params, $this->serverName($principal));
                if ($more === null) {
                    $questions = null;
                    break;
                }
                array_push($questions, ...$more);
            }
            if ($questions === null) {
                return $deny(-32001, 'permission_missing');
            }
            $answers = $this->decider?->evaluate($questions) ?? [];
        } catch (ZitadelConfigInvalidException) {
            return $deny(-32602, 'config_invalid');
        } catch (ZitadelAuthException) {
            $this->auth->services->logger->error('The decider gave no answer.');

            return $deny(-32603, 'permission_missing');
        }
        if (count($answers) !== count($questions) || array_any($answers, static fn($a): bool => !$a->allowed)) {
            return $deny(-32001, 'permission_missing');
        }

        return null;
    }

    /** The audience that names this MCP server in a question. */
    private function serverName(ZitadelPrincipal $principal): string
    {
        $accepted = [$this->resourceUrl->value, ...array_map(static fn(ZitadelAudience $a): string => $a->value, $this->audiences)];

        return array_first(array_intersect($principal->claims->strings('aud'), $accepted)) ?? $this->resourceUrl->value;
    }

    /**
     * Removes from a list what the caller may not call. A list that cannot be read is not sent.
     */
    private function filtered(ResponseInterface $response, ?ZitadelPrincipal $principal, string $method, mixed $id): ResponseInterface
    {
        if (!array_key_exists($method, self::LISTS) || $response->getStatusCode() >= 400) {
            return $response;
        }
        $body = (string) $response->getBody();
        $stream = str_contains(strtolower($response->getHeaderLine('Content-Type')), 'text/event-stream');
        $parts = $stream ? explode("\n", $body) : [$body];
        try {
            foreach ($parts as $index => $part) {
                if ($stream && !str_starts_with($part, 'data:')) {
                    continue;
                }
                $json = trim($stream ? substr($part, 5) : $part);
                if ($json === '') {
                    continue;
                }
                $message = json_decode($json);
                if (!$message instanceof \stdClass) {
                    return $this->error($id, -32603, 'permission_missing');
                }
                $this->filter($message, $principal, $method);
                $encoded = self::encode($message);
                $parts[$index] = $stream ? 'data: ' . $encoded : $encoded;
            }
        } catch (ZitadelAuthException) {
            $this->auth->services->logger->error('The decider gave no answer.');

            return $this->error($id, -32603, 'permission_missing');
        }

        return $response->withoutHeader('Content-Length')
            ->withBody($this->auth->services->http->streamFactory->createStream(implode("\n", $parts)));
    }

    private function filter(\stdClass $message, ?ZitadelPrincipal $principal, string $method): void
    {
        [$member, $key, $kind, $call] = self::LISTS[$method];
        if (!property_exists($message, 'result')) {
            if (is_string($message->method ?? null) || property_exists($message, 'error')) {
                return;
            }

            throw new ZitadelServerUnavailableException('the server answered no list');
        }
        $result = $message->result;
        if (!$result instanceof \stdClass) {
            throw new ZitadelServerUnavailableException('the server answered no list');
        }
        // The list is made for one caller.
        if (isset($result->cacheScope)) {
            $result->cacheScope = 'private';
        }
        $entries = $result->{$member} ?? null;
        if (!is_array($entries)) {
            throw new ZitadelServerUnavailableException('the server answered no list');
        }
        $result->{$member} = array_values(array_filter(
            $entries,
            fn(mixed $entry): bool => $entry instanceof \stdClass
                && is_string($entry->{$key} ?? null)
                && $this->mayCall($principal, $kind, $call, $entry->{$key}),
        ));
    }

    /**
     * True when a list can show the entry: it is visible to everyone, or the caller can call it.
     * What depends on arguments is decided at the call.
     *
     * @param 'tool'|'prompt'|'resource'|'template' $kind
     */
    private function mayCall(?ZitadelPrincipal $principal, string $kind, string $call, string $name): bool
    {
        $meta = $this->rules->listed($kind, $name);
        if ($meta === null) {
            return false;
        }

        // The rules of every template that matches a resource hold too, as at the call.
        return array_all(
            [$meta, ...($kind === 'resource' ? $this->rules->templates($name) : [])],
            fn(array $one): bool => $this->mayUse($principal, $kind, $call, $name, $one),
        );
    }

    /**
     * @param 'tool'|'prompt'|'resource'|'template' $kind
     * @param array<array-key, mixed> $meta
     */
    private function mayUse(?ZitadelPrincipal $principal, string $kind, string $call, string $name, array $meta): bool
    {
        $mapped = array_key_exists(ZitadelPolicy::COAZ_KEY, $meta);
        // Nobody can answer a mapping without a decider, so no call can pass.
        if ($mapped && $this->decider === null) {
            return false;
        }
        try {
            $rule = array_key_exists(ZitadelPolicy::KEY, $meta) ? ZitadelPolicy::fromMeta($meta[ZitadelPolicy::KEY]) : null;
            // Only the list: the call is decided by the rule alone.
            if ($rule->visibleToEveryone ?? $this->visibleToEveryone) {
                return true;
            }
            if ($principal === null) {
                // Before a login: what is public, and what has no rule and no mapping.
                return !$mapped && ($rule->public ?? true);
            }
            if ($rule !== null && !$rule->public && $this->apply($rule, $principal, [], true) !== null) {
                return false;
            }
            // A template and a mapping of arguments name no entity yet.
            if (
                $this->decider === null
                || $kind === 'template'
                || ($mapped && str_contains((string) json_encode($meta[ZitadelPolicy::COAZ_KEY]), 'params.arguments'))
            ) {
                return true;
            }
            $params = [$kind === 'resource' ? 'uri' : 'name' => $name];
            $questions = $this->questions->questions($principal, $meta, $call, $params, $this->serverName($principal));
        } catch (ZitadelConfigInvalidException) {
            return false;
        }
        if ($questions === null) {
            return false;
        }
        // One entry at a time: the decider stops at the first no.
        $answers = $this->decider->evaluate($questions);

        return count($answers) === count($questions) && array_all($answers, static fn($a): bool => $a->allowed);
    }

    private function error(mixed $id, int $code, string $reason): ResponseInterface
    {
        return $this->json(['jsonrpc' => '2.0', 'id' => $id, 'error' => ['code' => $code, 'message' => $reason]]);
    }

    private static function normalizedOrigin(string $origin): string
    {
        return self::requestedOrigin(rtrim($origin, '/'));
    }

    /** An origin as a browser sends it, without its default port. Its trailing slash counts. */
    private static function requestedOrigin(string $origin): string
    {
        return (string) preg_replace(['#^(https://.+):443$#', '#^(http://.+):80$#'], '$1', strtolower($origin));
    }

    /** @return array<string, string> the scopes that a challenge for a login names */
    private function needed(?ZitadelPolicy $rule): array
    {
        $scopes = array_values(array_unique([
            ...array_map(static fn(ZitadelScope $s): string => $s->value, $this->scopes),
            ...$rule->scopes ?? [],
        ]));
        sort($scopes);

        return $scopes === [] ? [] : ['scope' => implode(' ', $scopes)];
    }

    private function hostAllowed(ServerRequestInterface $request): bool
    {
        // Some request factories give the same Host twice.
        $values = array_unique($request->getHeader('Host'));
        $host = $this->withoutDefaultPort($values === [] ? $request->getUri()->getAuthority() : implode(', ', $values));
        return array_any($this->hosts, static fn(string $a): bool => strcasecmp($a, $host) === 0);
    }

    private function status(int $status): ResponseInterface
    {
        return $this->auth->services->http->responseFactory->createResponse($status);
    }

    /**
     * @param array<string, string> $parameters
     * @param bool $bound offers only the DPoP scheme, whose challenge carries the error
     */
    private function challenge(int $status, array $parameters = [], ?string $scheme = null, bool $bound = false): ResponseInterface
    {
        $parameters['resource_metadata'] = $this->resource->metadataUrl;
        $checker = Binding::schemeChecker($this->proofs);
        $challenges = $bound && $checker !== null
            ? [new ZitadelChallenge(Binding::DPOP, $parameters + ['algs' => implode(' ', $checker->algorithms())])]
            : Binding::challenges($parameters, $scheme, $this->proofs);
        $response = $this->status($status);
        foreach ($challenges as $challenge) {
            $response = $response->withAddedHeader('WWW-Authenticate', $challenge->toHeader());
        }

        return $response;
    }

    /** @param array<string, mixed> $body */
    private function json(array $body, string $type = 'application/json'): ResponseInterface
    {
        return $this->status(200)
            ->withHeader('Content-Type', $type)
            ->withBody($this->auth->services->http->streamFactory->createStream(Json::encode($body)));
    }

    /** @param \Closure(): array<string, mixed> $body */
    private function document(\Closure $body, string $type = 'application/json'): RequestHandlerInterface
    {
        $respond = function (ServerRequestInterface $request) use ($body, $type): ResponseInterface {
            // A browser asks first when it sends a header of its own, such as the protocol version.
            if ($request->getMethod() === 'OPTIONS') {
                return $this->status(204)
                    ->withHeader('Access-Control-Allow-Origin', '*')
                    ->withHeader('Access-Control-Allow-Methods', 'GET, HEAD, OPTIONS')
                    ->withHeader('Access-Control-Allow-Headers', '*');
            }
            if (!in_array($request->getMethod(), ['GET', 'HEAD'], true)) {
                return $this->status(405)->withHeader('Allow', 'GET, HEAD, OPTIONS');
            }
            try {
                return $this->json($body(), $type)->withHeader('Access-Control-Allow-Origin', '*');
            } catch (ZitadelAuthException) {
                return $this->status(503);
            }
        };

        return new readonly class ($respond) implements RequestHandlerInterface {
            /** @param \Closure(ServerRequestInterface): ResponseInterface $respond */
            public function __construct(private \Closure $respond) {}

            #[\Override]
            public function handle(ServerRequestInterface $request): ResponseInterface
            {
                return ($this->respond)($request);
            }
        };
    }

    private function origin(): string
    {
        $port = $this->address->getPort();

        return $this->address->getScheme() . '://' . $this->address->getRawHost() . ($port === null ? '' : ':' . $port);
    }

    private function sealer(): ZitadelSealer
    {
        return new ZitadelSealer($this->auth->config->secrets);
    }
}
