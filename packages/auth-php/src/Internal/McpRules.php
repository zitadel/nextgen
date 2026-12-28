<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Mcp\Schema\PromptArgument;
use Mcp\Server\Capability\Registry\ResourceReference;
use Mcp\Server\Capability\Registry\ResourceTemplateReference;
use Mcp\Server\Capability\RegistryInterface;
use Zitadel\Auth\Policy\ZitadelPolicy;

/**
 * Finds the `_meta` of the entry that a message names, in the registry of the MCP server.
 *
 * @internal
 */
final readonly class McpRules
{
    /** The methods without an entry that can carry a name. */
    private const array PLAIN = ['initialize', 'ping', 'server/discover', 'tools/list', 'prompts/list', 'resources/list', 'resources/templates/list'];

    public function __construct(private RegistryInterface $registry) {}

    /**
     * @param array<array-key, mixed> $params
     * @return array{found: bool, meta: array<array-key, mixed>, kind: string, names?: list<string>, others?: list<array<array-key, mixed>>}
     *         `found` is false when the entry does not exist; `others` has `_meta` of every further
     *         template that matches the address, whose rules hold too
     */
    public function find(string $method, array $params): array
    {
        $ref = is_array($params['ref'] ?? null) ? $params['ref'] : [];
        $kind = match ($method) {
            'tools/call' => 'tool',
            'prompts/get' => 'prompt',
            'resources/read', 'resources/subscribe', 'resources/unsubscribe' => 'resource',
            'completion/complete' => match ($ref['type'] ?? null) {
                'ref/prompt' => 'prompt',
                'ref/resource' => 'resource',
                default => 'unknown',
            },
            default => '',
        };
        if ($kind === '') {
            // A method that the endpoint does not know, and that names an entry, cannot be resolved.
            $found = in_array($method, self::PLAIN, true) || str_starts_with($method, 'notifications/')
                || array_intersect_key($params, ['name' => true, 'uri' => true, 'ref' => true]) === [];

            return ['found' => $found, 'meta' => [], 'kind' => ''];
        }
        $named = $method === 'completion/complete' ? $ref : $params;
        $name = $named[$kind === 'resource' ? 'uri' : 'name'] ?? null;
        $missing = ['found' => false, 'meta' => [], 'kind' => $kind];
        if (!is_string($name) || $kind === 'unknown') {
            return $missing;
        }
        try {
            if ($kind === 'tool') {
                $tool = $this->registry->getTool($name)->tool;

                return ['found' => true, 'meta' => $tool->meta ?? [], 'kind' => $kind, 'names' => self::properties($tool->inputSchema)];
            }
            if ($kind === 'prompt') {
                $prompt = $this->registry->getPrompt($name)->prompt;
                $names = array_values(array_map(static fn(PromptArgument $a): string => $a->name, $prompt->arguments ?? []));

                return ['found' => true, 'meta' => $prompt->meta ?? [], 'kind' => $kind, 'names' => $names];
            }
        } catch (\Mcp\Server\Exception\ExceptionInterface) {
            return $missing;
        }

        // A completion can name the template itself, which no handler reads as an address.
        $entry = $this->resource($name, $method === 'completion/complete');

        return $entry === null ? $missing : [...$entry, 'others' => $this->templates($name, $entry['template'])];
    }

    /**
     * `_meta` of every template that matches the address, but of the one that serves it.
     *
     * @return list<array<array-key, mixed>>
     */
    public function templates(string $uri, ?string $served = null): array
    {
        $metas = [];
        foreach ($this->registry->getResourceTemplates()->references as $template) {
            if ($template->uriTemplate === $served) {
                continue;
            }
            if ($this->registry->getResourceTemplate($template->uriTemplate)->matches($uri)) {
                $metas[] = $template->meta ?? [];
            }
        }

        return $metas;
    }

    /**
     * @param 'tool'|'prompt'|'resource'|'template' $kind
     * @return array<array-key, mixed>|null `_meta` of a listed entry; null when the entry does not exist
     */
    public function listed(string $kind, string $name): ?array
    {
        try {
            $entry = match ($kind) {
                'tool' => $this->registry->getTool($name)->tool,
                'prompt' => $this->registry->getPrompt($name)->prompt,
                'resource' => $this->registry->getResource($name, false),
                'template' => $this->registry->getResourceTemplate($name)->resourceTemplate,
            };
        } catch (\Mcp\Server\Exception\ExceptionInterface) {
            return null;
        }
        if ($entry instanceof ResourceReference) {
            $entry = $entry->resource;
        }

        return $entry instanceof ResourceTemplateReference ? null : $entry->meta ?? [];
    }

    /** @return list<string> the scopes of every rule, for the discovery document */
    public function scopes(): array
    {
        $scopes = [];
        $metas = [];
        foreach ([
            $this->registry->getTools(),
            $this->registry->getPrompts(),
            $this->registry->getResources(),
            $this->registry->getResourceTemplates(),
        ] as $page) {
            foreach ($page->references as $entry) {
                $metas[] = $entry->meta;
            }
        }
        foreach ($metas as $meta) {
            if (isset($meta[ZitadelPolicy::KEY])) {
                array_push($scopes, ...ZitadelPolicy::fromMeta($meta[ZitadelPolicy::KEY])->scopes);
            }
        }

        return $scopes;
    }

    /**
     * The resource or template that the server serves for the address: it is asked itself, so
     * that the endpoint and the server cannot choose differently. A template gets no address that a
     * handler can read as another one: else it can reach a protected resource under its own rule.
     *
     * @return array{found: bool, meta: array<array-key, mixed>, kind: string, template: string|null}|null
     */
    private function resource(string $uri, bool $literal): ?array
    {
        // A template of the server can take a trailing newline for the end of the address.
        if (preg_match('/[\x00-\x1F\x7F]/', $uri) !== 0) {
            return null;
        }
        try {
            $entry = $this->registry->getResource($uri);
        } catch (\Mcp\Server\Exception\ExceptionInterface) {
            return null;
        }
        if (!$literal && !$entry instanceof ResourceReference && (!self::readAsWritten($uri) || !self::sameQuery($uri, $entry->resourceTemplate->uriTemplate)
            || $this->spellsResource($uri))) {
            return null;
        }
        $meta = $entry instanceof ResourceReference ? $entry->resource->meta : $entry->resourceTemplate->meta;

        $template = $entry instanceof ResourceReference ? null : $entry->resourceTemplate->uriTemplate;

        return ['found' => true, 'meta' => $meta ?? [], 'kind' => 'resource', 'template' => $template];
    }

    /** A variable of a template covers no query: only the template itself can open one. */
    private static function sameQuery(string $uri, string $template): bool
    {
        $literal = (string) preg_replace('/\{[^}]*\}/', '', $template);

        return substr_count($uri, '?') <= substr_count($literal, '?');
    }

    private function spellsResource(string $uri): bool
    {
        $bare = self::bare($uri);
        return array_any($this->registry->getResources()->references, fn($resource) => self::bare($resource->uri) === $bare);
    }

    /**
     * Whether a handler reads the address as it is written: no dot or empty segments, no
     * backslash or fragment, no needless or separator encoding, a lower case scheme and, for a
     * web address, a lower case host.
     */
    private static function readAsWritten(string $uri): bool
    {
        if (preg_match('~^([a-z][a-z0-9+.-]*):(?://([^/?]*))?([^?]*)~', $uri, $parts) !== 1 || strpbrk($uri, '\\#') !== false) {
            return false;
        }
        [, $scheme, $host, $path] = $parts;
        // In other schemes the host is an identifier, whose letter case counts.
        if (in_array($scheme, ['http', 'https', 'ws', 'wss', 'file'], true) && $host !== strtolower($host)) {
            return false;
        }
        if ($host === '.' || $host === '..') {
            return false;
        }
        preg_match_all('/%(.{0,2})/', $uri, $escapes);
        foreach ($escapes[1] as $hex) {
            if (preg_match('/^[0-9A-Fa-f]{2}$/', $hex) !== 1) {
                return false;
            }
            // A control character, or one that must not or need not be encoded.
            if (preg_match('~[\x00-\x1F\x7F/\\\\%\-._\~0-9A-Za-z]~', rawurldecode('%' . $hex)) === 1) {
                return false;
            }
        }
        $segments = explode('/', $path);
        return array_all($segments, fn($segment, $at) => !($segment === '.' || $segment === '..' || $segment === '' && $at > 0 && $at < count($segments) - 1));
    }

    /**
     * One form for all spellings of an address: decoded, without its query, without empty and
     * dot segments, also where the host is one, and with one spelling of its host.
     */
    private static function bare(string $uri): string
    {
        [$scheme, $rest] = explode(':', rawurldecode(explode('?', $uri, 2)[0]), 2) + [1 => ''];
        $names = array_values(array_filter(explode('/', $rest), static fn(string $name): bool => !in_array($name, ['', '.', '..'], true)));
        if (str_starts_with($rest, '//') && $names !== []) {
            $names[0] = self::host($scheme, $names[0]);
        }

        return $scheme . ':' . implode('/', $names);
    }

    /**
     * The host of an address without its user, its default port and its trailing dot, and in
     * lower case for a web address. A host of another scheme is an identifier.
     */
    private static function host(string $scheme, string $authority): string
    {
        $host = (string) preg_replace('/^.*@/s', '', $authority);
        $port = match (strtolower($scheme)) {
            'http', 'ws' => '80',
            'https', 'wss' => '443',
            default => null,
        };
        if ($port !== null) {
            $host = strtolower((string) preg_replace('/:(0*' . $port . ')?$/D', '', $host));
        }

        return (string) preg_replace('/\.+(?=$|:\d*$)/D', '', $host);
    }

    /**
     * @param array<array-key, mixed> $schema
     * @return list<string> the names of all properties of a JSON schema
     */
    private static function properties(array $schema): array
    {
        $names = [];
        foreach ($schema as $key => $value) {
            $value = $value instanceof \stdClass ? (array) $value : $value;
            if (!is_array($value)) {
                continue;
            }
            if ($key === 'properties') {
                array_push($names, ...array_map(strval(...), array_keys($value)));
            }
            array_push($names, ...self::properties($value));
        }

        return $names;
    }
}
