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
    /** A text of a mapping: a literal, `$$`, or a selection on `token` or `params`. */
    private const string EXPRESSION = '/^(\$\$.*|\$(token|params)(\.\??[A-Za-z_][A-Za-z0-9_]*)+|[^$].*|)$/sD';

    public function __construct(private ZitadelExpressionEvaluatorInterface $expressions) {}

    /**
     * @param array<array-key, mixed> $meta `_meta` of the entry
     * @param array<array-key, mixed> $params
     * @param string $server the audience that names this MCP server
     * @return list<ZitadelEvaluation>|null null when the method has no mapping, so it is refused
     * @throws ZitadelConfigInvalidException when a mapping cannot be read or filled
     */
    public function questions(ZitadelPrincipal $principal, array $meta, string $method, array $params, string $server): ?array
    {
        if (!array_key_exists(ZitadelPolicy::COAZ_KEY, $meta)) {
            return $this->defaults($principal, $method, $params, $server);
        }
        $token = $principal->claims->all();
        $questions = [];
        foreach ($this->declared($meta[ZitadelPolicy::COAZ_KEY]) as $template) {
            $filled = Json::map($this->fill($template, $token, $params)['value']) ?? [];
            $subject = new ZitadelEntity('identity', $principal->id->value);
            if (isset($filled['subject'])) {
                $declared = $this->entity($filled['subject']);
                if ($declared->id !== $subject->id) {
                    throw new ZitadelConfigInvalidException('coaz', 'names another subject than the caller');
                }
                $subject = $declared;
            }
            $action = self::text(Json::map($filled['action'] ?? null)['name'] ?? null);
            if ($action === '') {
                throw new ZitadelConfigInvalidException('coaz', 'has no action');
            }
            $questions[] = new ZitadelEvaluation(
                $subject,
                $action,
                $this->entity($filled['resource'] ?? null),
                Json::map($filled['context'] ?? null) ?? [],
            );
        }

        return $questions;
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
        $type = self::text($data['type'] ?? null);
        $id = self::text($data['id'] ?? null);
        if ($type === '' || $id === '') {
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
            $resource = Json::map($question['resource'] ?? null);
            $subject = Json::map($question['subject'] ?? null);
            if (
                array_diff(array_keys($question), self::MEMBERS) !== []
                || !is_string(Json::map($question['action'] ?? null)['name'] ?? null)
                || !is_string($resource['type'] ?? null)
                || !is_string($resource['id'] ?? null)
                // The subject is the caller, so no mapping names another one.
                || (array_key_exists('subject', $question) && ($subject['id'] ?? null) !== '$token.sub')
            ) {
                throw $bad;
            }
            array_walk_recursive($question, static function (mixed $value) use ($bad): void {
                if (is_string($value) && preg_match(self::EXPRESSION, $value) !== 1) {
                    throw $bad;
                }
            });
        }

        return $list;
    }

    /**
     * The questions of the default mapping. The values of the request are data here, so none of
     * them is read as an expression.
     *
     * @param array<array-key, mixed> $params
     * @return list<ZitadelEvaluation>|null
     */
    private function defaults(ZitadelPrincipal $principal, string $method, array $params, string $server): ?array
    {
        $agent = $principal->clientId?->value;
        $question = static function (string $type, mixed $id, array $context = []) use ($principal, $method, $agent): array {
            $name = self::text($id);
            if ($name === '') {
                throw new ZitadelConfigInvalidException('coaz', 'has an entity without type or ID');
            }

            return [new ZitadelEvaluation(
                new ZitadelEntity('identity', $principal->id->value),
                $method,
                new ZitadelEntity($type, $name),
                [...($agent === null ? [] : ['agent' => $agent]), ...(Json::map($context) ?? [])],
            )];
        };
        $ref = is_array($params['ref'] ?? null) ? $params['ref'] : [];

        return match ($method) {
            'tools/list', 'resources/list', 'resources/templates/list', 'prompts/list', 'tasks/list' => $question('mcp_server', $server),
            'logging/setLevel' => $question('mcp_server', $server, isset($params['level']) ? ['level' => $params['level']] : []),
            'tools/call' => $question('tool', $params['name'] ?? null),
            'prompts/get' => $question('prompt', $params['name'] ?? null),
            'resources/read', 'resources/subscribe', 'resources/unsubscribe' => $question('resource', $params['uri'] ?? null),
            'completion/complete' => ($ref['type'] ?? null) === 'ref/prompt'
                ? $question('prompt', $ref['name'] ?? null)
                : $question('resource', $ref['uri'] ?? null),
            'tasks/get', 'tasks/result', 'tasks/cancel' => $question('task', $params['taskId'] ?? null),
            // Each resource is asked about as its own message.
            'subscriptions/listen' => $question('mcp_server', $server, isset($params['notifications'])
                ? ['notifications' => $params['notifications'] === [] ? new \stdClass() : $params['notifications']]
                : []),
            default => null,
        };
    }

    /**
     * A text of a question. A number is written as JavaScript writes it, so that every library
     * asks about the same ID: 1.0 and 1e3 are `1` and `1000`.
     */
    private static function text(mixed $value): string
    {
        if (is_string($value)) {
            return $value;
        }
        if (is_int($value)) {
            return (string) $value;
        }
        if (!is_float($value) || !is_finite($value)) {
            return '';
        }
        if ($value === 0.0) {
            return '0';
        }
        if (preg_match('/^(\d+)(?:\.(\d+))?(?:e([+-]\d+))?$/', (string) json_encode(abs($value)), $parts) !== 1) {
            return '';
        }
        $all = $parts[1] . ($parts[2] ?? '');
        $digits = ltrim($all, '0');
        // The place of the decimal point, counted from the first digit that is not zero.
        $point = strlen($parts[1]) + (int) ($parts[3] ?? 0) - (strlen($all) - strlen($digits));
        $digits = rtrim($digits, '0');
        $count = strlen($digits);
        $text = match (true) {
            $count <= $point && $point <= 21 => $digits . str_repeat('0', $point - $count),
            $point > 0 && $point <= 21 => substr($digits, 0, $point) . '.' . substr($digits, $point),
            $point > -6 && $point <= 0 => '0.' . str_repeat('0', -$point) . $digits,
            default => substr($digits, 0, 1) . ($count === 1 ? '' : '.' . substr($digits, 1)) . sprintf('e%+d', $point - 1),
        };

        return ($value < 0 ? '-' : '') . $text;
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
