<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Zitadel\Auth\AuthZen\ZitadelEntity;
use Zitadel\Auth\AuthZen\ZitadelEvaluation;
use Zitadel\Auth\AuthZen\ZitadelExpressionEvaluatorInterface;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Policy\ZitadelPolicy;

/**
 * Builds the AuthZEN questions of one MCP message, from the declared mapping or from the default
 * mapping of the COAZ binding.
 *
 * @internal
 */
final readonly class CoazQuestions
{
    private const array MEMBERS = ['subject', 'action', 'resource', 'context'];

    public function __construct(private ZitadelExpressionEvaluatorInterface $expressions) {}

    /**
     * @param array<array-key, mixed> $meta `_meta` of the entry
     * @param array<array-key, mixed> $params
     * @param string $server the audience that names this MCP server
     * @param array<string, array<array-key, mixed>> $subscribed `_meta` of each resource that
     *                                                         `subscriptions/listen` names
     * @return list<ZitadelEvaluation>|null null when the method has no mapping, so it is refused
     * @throws ZitadelConfigInvalidException when a mapping cannot be read or filled
     */
    public function questions(ZitadelPrincipal $principal, array $meta, string $method, array $params, string $server, array $subscribed = []): ?array
    {
        // A resource with its own mapping is asked as declared, not with the default.
        $own = [];
        if ($method === 'subscriptions/listen') {
            foreach ($subscribed as $uri => $entry) {
                if (!array_key_exists(ZitadelPolicy::COAZ_KEY, $entry)) {
                    continue;
                }
                array_push($own, ...$this->questions($principal, $entry, 'resources/subscribe', ['uri' => $uri], $server) ?? []);
                $notifications = Json::map($params['notifications'] ?? null) ?? [];
                $notifications['resourceSubscriptions'] = array_values(array_diff(Json::strings($notifications['resourceSubscriptions'] ?? []), [$uri]));
                $params['notifications'] = $notifications;
            }
        }
        $templates = array_key_exists(ZitadelPolicy::COAZ_KEY, $meta)
            ? $this->declared($meta[ZitadelPolicy::COAZ_KEY])
            : $this->defaults($method, $params, $server);
        if ($templates === null) {
            return null;
        }
        $token = $principal->claims->all();
        $questions = [];
        foreach ($templates as $template) {
            $filled = Json::map($this->fill($template, $token, $params)['value']) ?? [];
            $subject = new ZitadelEntity('identity', $principal->id->value);
            if (isset($filled['subject'])) {
                $declared = $this->entity($filled['subject']);
                if ($declared->id !== $subject->id) {
                    throw new ZitadelConfigInvalidException('coaz', 'names another subject than the caller');
                }
                $subject = $declared;
            }
            $action = Json::map($filled['action'] ?? null)['name'] ?? null;
            if (!is_string($action) || $action === '') {
                throw new ZitadelConfigInvalidException('coaz', 'has no action');
            }
            $questions[] = new ZitadelEvaluation(
                $subject,
                $action,
                $this->entity($filled['resource'] ?? null),
                Json::map($filled['context'] ?? null) ?? [],
            );
        }

        return [...$questions, ...$own];
    }

    /**
     * Refuses a mapping that cannot be filled later: one that is not well formed, or one with an
     * expression that an evaluator with a `check` method does not know.
     *
     * @throws ZitadelConfigInvalidException
     */
    public function check(mixed $mapping): void
    {
        $check = [$this->expressions, 'check'];
        $declared = $this->declared($mapping);
        if (!is_callable($check)) {
            return;
        }
        array_walk_recursive($declared, static function (mixed $value) use ($check): void {
            if (is_string($value) && str_starts_with($value, '$') && !str_starts_with($value, '$$')) {
                $check(substr($value, 1));
            }
        });
    }

    private function entity(mixed $value): ZitadelEntity
    {
        $data = Json::map($value) ?? [];
        $type = $data['type'] ?? null;
        $id = $data['id'] ?? null;
        if (!is_string($type) || $type === '' || !is_string($id) || $id === '') {
            throw new ZitadelConfigInvalidException('coaz', 'has an entity without type or ID');
        }

        return new ZitadelEntity($type, $id);
    }

    /** @return non-empty-list<array<string, mixed>> */
    private function declared(mixed $value): array
    {
        $bad = new ZitadelConfigInvalidException('coaz', 'is not well formed');
        $top = Json::map($value instanceof \JsonSerializable ? $value->jsonSerialize() : $value) ?? throw $bad;
        $many = $top['evaluations'] ?? null;
        if (isset($top['evaluation']) && count($top) === 1) {
            $list = [Json::map($top['evaluation']) ?? throw $bad];
        } elseif (is_array($many) && $many !== []) {
            unset($top['evaluations']);
            $list = [];
            foreach ($many as $item) {
                $entry = Json::map($item) ?? throw $bad;
                // The subject is the caller, so an entry of a batch cannot name one.
                if (array_key_exists('subject', $entry)) {
                    throw $bad;
                }
                $list[] = [...$top, ...$entry];
            }
        } else {
            throw $bad;
        }
        foreach ($list as $question) {
            if (array_diff(array_keys($question), self::MEMBERS) !== [] || !isset($question['action'], $question['resource'])) {
                throw $bad;
            }
        }

        return $list;
    }

    /**
     * @param array<array-key, mixed> $params
     * @return list<array<string, mixed>>|null
     */
    private function defaults(string $method, array $params, string $server): ?array
    {
        // Values of the request are data and never expressions.
        $data = static fn(mixed $v): string => is_string($v) ? (str_starts_with($v, '$') ? '$' . $v : $v) : '';
        $question = static fn(string $action, string $type, string $id): array => [
            'action' => ['name' => $action],
            'resource' => ['type' => $type, 'id' => $id],
            'context' => ['agent' => '$token.?client_id'],
        ];
        $ref = is_array($params['ref'] ?? null) ? $params['ref'] : [];
        switch ($method) {
            case 'tools/list':
            case 'resources/list':
            case 'resources/templates/list':
            case 'prompts/list':
            case 'tasks/list':
                return [$question($method, 'mcp_server', $data($server))];
            case 'logging/setLevel':
                $level = $question($method, 'mcp_server', $data($server));
                $level['context']['level'] = $data($params['level'] ?? null);

                return [$level];
            case 'tools/call':
                return [$question($method, 'tool', $data($params['name'] ?? null))];
            case 'prompts/get':
                return [$question($method, 'prompt', $data($params['name'] ?? null))];
            case 'resources/read':
            case 'resources/subscribe':
            case 'resources/unsubscribe':
                return [$question($method, 'resource', $data($params['uri'] ?? null))];
            case 'completion/complete':
                return [($ref['type'] ?? null) === 'ref/prompt'
                    ? $question($method, 'prompt', $data($ref['name'] ?? null))
                    : $question($method, 'resource', $data($ref['uri'] ?? null))];
            case 'tasks/get':
            case 'tasks/result':
            case 'tasks/cancel':
                return [$question($method, 'task', $data($params['taskId'] ?? null))];
            case 'subscriptions/listen':
                $list = [$question($method, 'mcp_server', $data($server))];
                $notifications = is_array($params['notifications'] ?? null) ? $params['notifications'] : [];
                foreach (Json::strings($notifications['resourceSubscriptions'] ?? []) as $uri) {
                    $list[] = $question('resources/subscribe', 'resource', $data($uri));
                }

                return $list;
            default:
                return null;
        }
    }

    /**
     * @param array<array-key, mixed> $token
     * @param array<array-key, mixed> $params
     * @return array{present: bool, value: mixed}
     */
    private function fill(mixed $value, array $token, array $params): array
    {
        if (is_string($value) && str_starts_with($value, '$')) {
            if (str_starts_with($value, '$$')) {
                return ['present' => true, 'value' => substr($value, 1)];
            }

            return $this->expressions->evaluate(substr($value, 1), Json::map($token) ?? [], Json::map($params) ?? []);
        }
        if (!is_array($value)) {
            return ['present' => true, 'value' => $value];
        }
        $filled = [];
        foreach ($value as $key => $item) {
            $result = $this->fill($item, $token, $params);
            if ($result['present']) {
                $filled[$key] = $result['value'];
            }
        }

        return ['present' => true, 'value' => array_is_list($value) ? array_values($filled) : $filled];
    }
}
