<?php

declare(strict_types=1);

namespace Zitadel\Auth\Mcp;

use Mcp\Schema\Request\CallToolRequest;
use Mcp\Schema\Request\ElicitRequest;
use Mcp\Schema\Result\InputRequiredResult;
use Mcp\Server\Authorization\AccessToken;
use Mcp\Server\Capability\RegistryInterface;
use Mcp\Server\RequestContext;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\MiddlewareInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\AuthZen\ZitadelCelSubset;
use Zitadel\Auth\AuthZen\ZitadelExpressionEvaluatorInterface;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Dialect\ZitadelTokenVerifierInterface;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelCallbackInvalidException;
use Zitadel\Auth\Failure\ZitadelChallenge;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Failure\ZitadelPermissionMissingException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Guard\ZitadelRefuse;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Internal\CoazQuestions;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Internal\McpRules;
use Zitadel\Auth\Internal\StrictJson;
use Zitadel\Auth\Internal\Telemetry;
use Zitadel\Auth\Jose\ZitadelClaims;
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
final readonly class ZitadelMcpGate implements MiddlewareInterface
{
    private const string PURPOSE = 'mcp-question';
    private const array OPEN = ['initialize', 'ping', 'server/discover', 'tools/list', 'prompts/list', 'resources/list', 'resources/templates/list'];

    private ZitadelProtectedResource $resource;
    private McpRules $rules;
    private CoazQuestions $questions;
    private \Uri\Rfc3986\Uri $address;

    /** @var list<string> */
    private array $hosts;

    /**
     * @param list<ZitadelAudience> $audiences further accepted audiences; ZITADEL v4 needs the project ID
     * @param list<ZitadelPrincipalKind> $callers
     * @param list<ZitadelProofCheckerInterface> $proofs
     * @param list<string> $mfaAcrValues
     * @param bool $anonymousListing lets a caller without a token list the entries
     * @param list<string> $hosts the served `Host` values; the host of the address by default
     */
    public function __construct(
        private ZitadelAuth $auth,
        RegistryInterface $registry,
        private ZitadelResourceUrl $resourceUrl,
        private array $audiences = [],
        ?ZitadelTokenVerifierInterface $verifier = null,
        private array $callers = [ZitadelPrincipalKind::User],
        private bool $anonymousListing = false,
        private array $mfaAcrValues = ['mfa'],
        private int $bodyLimit = 1_048_576,
        array $hosts = [],
        private ?ZitadelCoazEvaluatorInterface $coaz = null,
        ZitadelExpressionEvaluatorInterface $expressions = new ZitadelCelSubset(),
        array $proofs = [],
    ) {
        if ($bodyLimit < 65_536 || $bodyLimit > 16_777_216) {
            throw new ZitadelConfigInvalidException('bodyLimit', 'must be between 64 KiB and 16 MiB');
        }
        if ($callers === []) {
            throw new ZitadelConfigInvalidException('callers', 'must not be empty');
        }
        $this->resource = $auth->resource($resourceUrl, $audiences, callers: $callers, verifier: $verifier, proofs: $proofs);
        $this->rules = new McpRules($registry);
        $this->questions = new CoazQuestions($expressions);
        $this->address = new \Uri\Rfc3986\Uri($resourceUrl->value);
        $port = $this->address->getPort();
        $this->hosts = $hosts !== [] ? $hosts : [$this->address->getRawHost() . ($port === null ? '' : ':' . $port)];
        if ($audiences !== []) {
            $auth->services->logger->warning('The MCP server accepts a shared audience.');
        }
    }

    #[\Override]
    public function process(ServerRequestInterface $request, RequestHandlerInterface $handler): ResponseInterface
    {
        if (!$this->hostAllowed($request)) {
            return $this->status(421);
        }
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
            // One message only: the server must decide on the same message as the gate.
            $message = Json::object($body);
            if ($message === null || !StrictJson::isUnambiguous($body)) {
                return $this->status(400);
            }
            $request = $request->withBody($this->auth->services->http->streamFactory->createStream($body));
        }
        $method = is_string($message['method'] ?? null) ? $message['method'] : '';
        $params = Json::map($message['params'] ?? null) ?? [];
        // The token is checked before the rules, so a caller without one learns nothing.
        $principal = null;
        if ($request->hasHeader('Authorization') || array_key_exists('access_token', $request->getQueryParams())) {
            $result = $this->resource->decide($request);
            if ($result instanceof ZitadelRefuse) {
                return $result->toResponse($this->auth->services->http->responseFactory, $this->auth->services->http->streamFactory);
            }
            $principal = $result->principal;
        }
        $messages = [[$method, $params]];
        $notifications = Json::map($params['notifications'] ?? null) ?? [];
        if ($method === 'subscriptions/listen') {
            foreach (Json::strings($notifications['resourceSubscriptions'] ?? []) as $uri) {
                $messages[] = ['resources/subscribe', ['uri' => $uri]];
            }
        }
        $meta = [];
        foreach ($messages as $index => [$name, $data]) {
            $entry = $this->rules->find($name, $data);
            try {
                $rule = isset($entry['meta'][ZitadelAccess::KEY]) ? ZitadelAccess::fromMeta($entry['meta'][ZitadelAccess::KEY]) : null;
                // A resource has no arguments that could name a team.
                if ($entry['kind'] === 'resource' && $rule?->team?->argument !== null) {
                    throw new ZitadelConfigInvalidException(ZitadelAccess::KEY, 'names an argument on a resource');
                }
            } catch (ZitadelConfigInvalidException) {
                if ($principal === null) {
                    return $this->challenge(401);
                }
                $this->auth->services->logger->error('An access rule of the MCP server cannot be read.');

                return $this->status(500);
            }
            if ($principal === null) {
                $listing = $this->anonymousListing && $rule === null
                    && (in_array($name, self::OPEN, true) || str_starts_with($name, 'notifications/'));
                if ($rule?->public !== true && !$listing) {
                    return $this->challenge(401, $rule === null || $rule->scopes === [] ? [] : ['scope' => implode(' ', $rule->scopes)]);
                }
                continue;
            }
            if (!$entry['found']) {
                return $this->status(403);
            }
            if ($rule !== null && !$rule->public) {
                $refusal = $this->apply($rule, $principal, $data);
                if ($refusal !== null) {
                    return $refusal;
                }
            }
            if ($index === 0) {
                $meta = $entry['meta'];
            }
        }
        if ($principal === null) {
            return $handler->handle($request);
        }
        if ($this->coaz !== null) {
            $refusal = $this->ask($principal, $meta, $method, $params, $message['id'] ?? null);
            if ($refusal !== null) {
                return $refusal;
            }
        }
        // The SDK binds a session to this token, and tools read the caller from it.
        $token = new AccessToken(
            array_map(static fn(ZitadelScope $s): string => $s->value, $principal->scopes),
            [...$principal->claims->all(), 'sub' => $principal->id->value],
        );

        $request = $request->withAttribute(AccessToken::class, $token);
        $tool = $method === 'tools/call' && is_string($params['name'] ?? null) ? $params['name'] : null;

        return $tool === null ? $handler->handle($request) : Telemetry::span(
            ZitadelAttributes::SPAN_MCP_CALL,
            [ZitadelAttributes::MCP_METHOD => $method, ZitadelAttributes::MCP_TOOL => $tool],
            static fn(): ResponseInterface => $handler->handle($request),
        );
    }

    /** The caller of a tool, prompt or resource; null without a token. */
    public function caller(RequestContext $context): ?ZitadelPrincipal
    {
        $token = $context->getAccessToken();

        return $token === null ? null : $this->auth->options->dialect->principal(
            new ZitadelClaims(Json::map($token->getClaims()) ?? []),
        );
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
        $key = 'zitadel:mcp:question:' . hash('sha256', Json::encode([$principal->id->value, $request->name, $arguments, $question->path]));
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
            $scopes = array_values(array_unique($this->rules->scopes()));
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
     * Applies a rule in this order: kind of caller, role, team, scope and login.
     *
     * @param array<array-key, mixed> $params
     */
    private function apply(ZitadelAccess $rule, ZitadelPrincipal $principal, array $params): ?ResponseInterface
    {
        if ($rule->callers !== [] && !in_array($principal->kind, $rule->callers, true)) {
            return $this->status(403);
        }
        if ($rule->roles !== [] && !array_any(
            $rule->roles,
            static fn(string $role): bool => $principal->hasRole(new ZitadelRole($role), $principal->team),
        )) {
            return $this->status(403);
        }
        if ($rule->team !== null) {
            $arguments = Json::map($params['arguments'] ?? null) ?? [];
            if (
                $principal->team === null
                || ($rule->team->argument !== null && ($arguments[$rule->team->argument] ?? null) !== $principal->team->value)
            ) {
                return $this->status(403);
            }
        }
        if (array_any($rule->scopes, static fn(string $s): bool => !$principal->hasScope(new ZitadelScope($s)))) {
            return $this->challenge(403, ['error' => 'insufficient_scope', 'scope' => implode(' ', $rule->scopes)]);
        }
        $login = $rule->login;
        if ($login === null) {
            return null;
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
        $parameters = ['error' => 'insufficient_user_authentication'];
        $acr = $login->acr !== [] ? $login->acr : ($login->mfa ? $this->mfaAcrValues : []);
        if ($acr !== []) {
            $parameters['acr_values'] = implode(' ', $acr);
        }
        if ($login->maxAgeSeconds !== null) {
            $parameters['max_age'] = (string) $login->maxAgeSeconds;
        }

        return $this->challenge(401, $parameters);
    }

    /**
     * The policy enforcement point of COAZ. Every doubt refuses the request.
     *
     * @param array<array-key, mixed> $meta
     * @param array<array-key, mixed> $params
     */
    private function ask(ZitadelPrincipal $principal, array $meta, string $method, array $params, mixed $id): ?ResponseInterface
    {
        if ($method === '' || in_array($method, ['initialize', 'ping', 'server/discover'], true) || str_starts_with($method, 'notifications/')) {
            return null;
        }
        $deny = function (int $code, string $reason) use ($id): ResponseInterface {
            return $this->json(['jsonrpc' => '2.0', 'id' => $id, 'error' => ['code' => $code, 'message' => $reason]]);
        };
        $accepted = [$this->resourceUrl->value, ...array_map(static fn(ZitadelAudience $a): string => $a->value, $this->audiences)];
        $server = array_first(array_intersect($principal->claims->strings('aud'), $accepted)) ?? $this->resourceUrl->value;
        try {
            $questions = $this->questions->questions($principal, $meta, $method, $params, $server);
            if ($questions === null) {
                return $deny(-32001, 'permission_missing');
            }
            $answers = $this->coaz?->evaluate($questions) ?? [];
        } catch (ZitadelConfigInvalidException) {
            return $deny(-32602, 'config_invalid');
        } catch (ZitadelAuthException) {
            $this->auth->services->logger->error('The policy decision point gave no answer.');

            return $deny(-32603, 'permission_missing');
        }
        if (count($answers) !== count($questions) || array_any($answers, static fn($a): bool => !$a->allowed)) {
            return $deny(-32001, 'permission_missing');
        }

        return null;
    }

    private function hostAllowed(ServerRequestInterface $request): bool
    {
        // Some request factories give the same Host twice.
        $values = array_unique($request->getHeader('Host'));
        $host = $values === [] ? $request->getUri()->getAuthority() : implode(', ', $values);
        $name = (string) preg_replace('/:\d+$/', '', $host);

        return array_any($this->hosts, static fn(string $a): bool => strcasecmp($a, $host) === 0 || strcasecmp($a, $name) === 0);
    }

    private function status(int $status): ResponseInterface
    {
        return $this->auth->services->http->responseFactory->createResponse($status);
    }

    /** @param array<string, string> $parameters */
    private function challenge(int $status, array $parameters = []): ResponseInterface
    {
        $parameters['resource_metadata'] = $this->resource->metadataUrl;

        return $this->status($status)->withHeader('WWW-Authenticate', new ZitadelChallenge('Bearer', $parameters)->toHeader());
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
            if (!in_array($request->getMethod(), ['GET', 'HEAD'], true)) {
                return $this->status(405)->withHeader('Allow', 'GET, HEAD');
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
