<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Mcp\Server\Capability\RegistryInterface;
use Zitadel\Auth\Mcp\ZitadelAccess;

/**
 * Finds the `_meta` of the entry that a message names, in the registry of the MCP server.
 *
 * @internal
 */
final readonly class McpRules
{
    public function __construct(private RegistryInterface $registry) {}

    /**
     * @param array<array-key, mixed> $params
     * @return array{found: bool, meta: array<array-key, mixed>, kind: string} `found` is false when the entry
     *                                                                        does not exist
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
            return ['found' => true, 'meta' => [], 'kind' => ''];
        }
        $named = $method === 'completion/complete' ? $ref : $params;
        $name = $named[$kind === 'resource' ? 'uri' : 'name'] ?? null;
        $missing = ['found' => false, 'meta' => [], 'kind' => $kind];
        if (!is_string($name) || $kind === 'unknown') {
            return $missing;
        }
        try {
            if ($kind === 'tool') {
                return ['found' => true, 'meta' => $this->registry->getTool($name)->tool->meta ?? [], 'kind' => $kind];
            }
            if ($kind === 'prompt') {
                return ['found' => true, 'meta' => $this->registry->getPrompt($name)->prompt->meta ?? [], 'kind' => $kind];
            }
        } catch (\Mcp\Server\Exception\ExceptionInterface) {
            return $missing;
        }

        return $this->resource($name) ?? $missing;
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
            if (isset($meta[ZitadelAccess::KEY])) {
                array_push($scopes, ...ZitadelAccess::fromMeta($meta[ZitadelAccess::KEY])->scopes);
            }
        }

        return $scopes;
    }

    /** @return array{found: bool, meta: array<array-key, mixed>, kind: string}|null */
    private function resource(string $uri): ?array
    {
        foreach ($this->registry->getResources()->references as $resource) {
            if ($resource->uri === $uri) {
                return ['found' => true, 'meta' => $resource->meta ?? [], 'kind' => 'resource'];
            }
        }
        $matching = [];
        foreach ($this->registry->getResourceTemplates()->references as $template) {
            // A variable can hold any text, so that more templates match and none is missed.
            $pattern = '/^' . preg_replace('/\\\\\{[^}]*\\\\\}/', '.*', preg_quote($template->uriTemplate, '/')) . '$/D';
            if ($template->uriTemplate === $uri || preg_match($pattern, $uri) === 1) {
                $matching[] = $template;
            }
        }

        // With several templates it is not known which one the server uses.
        return count($matching) === 1 ? ['found' => true, 'meta' => $matching[0]->meta ?? [], 'kind' => 'resource'] : null;
    }
}
