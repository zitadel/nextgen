<?php

declare(strict_types=1);

namespace Zitadel\Auth\Authzen;

use Zitadel\Auth\Failure\ZitadelConfigInvalidException;

/**
 * The default evaluator: selection on `token` and `params`, optional selection with `.?`, and
 * literals. Everything else is refused.
 */
final readonly class ZitadelCelSubset implements ZitadelExpressionEvaluatorInterface
{
    /** Refuses an expression outside the subset, before a request needs it. */
    public function check(string $expression): void
    {
        if (preg_match('/^(?:true|false|null|\'[^\'\\\\]*\'|"[^"\\\\]*"|-?\d+(\.\d+)?([eE][+-]?\d+)?|(token|params)(\.\??[A-Za-z_][A-Za-z0-9_]*)+)$/D', $expression) !== 1) {
            throw new ZitadelConfigInvalidException('coaz', 'has an expression outside the subset');
        }
    }

    #[\Override]
    public function evaluate(string $expression, array $token, array $params): array
    {
        $literal = ['true' => true, 'false' => false, 'null' => null];
        if (array_key_exists($expression, $literal)) {
            return ['present' => true, 'value' => $literal[$expression]];
        }
        if (preg_match('/^(?:\'([^\'\\\\]*)\'|"([^"\\\\]*)")$/D', $expression, $quoted) === 1) {
            return ['present' => true, 'value' => $quoted[2] ?? $quoted[1]];
        }
        if (preg_match('/^-?\d+(\.\d+)?([eE][+-]?\d+)?$/D', $expression) === 1) {
            return ['present' => true, 'value' => strpbrk($expression, '.eE') !== false ? (float) $expression : (int) $expression];
        }
        if (preg_match('/^(token|params)(\.\??[A-Za-z_][A-Za-z0-9_]*)+$/D', $expression, $root) !== 1) {
            throw new ZitadelConfigInvalidException('coaz', 'has an expression outside the subset');
        }
        $value = $root[1] === 'token' ? $token : $params;
        preg_match_all('/\.(\??)([A-Za-z_][A-Za-z0-9_]*)/', $expression, $steps, PREG_SET_ORDER);
        foreach ($steps as [, $optional, $name]) {
            if (!is_array($value) || !array_key_exists($name, $value)) {
                if ($optional === '?') {
                    return ['present' => false, 'value' => null];
                }
                throw new ZitadelConfigInvalidException('coaz', 'selects a value that does not exist');
            }
            $value = $value[$name];
        }

        return ['present' => true, 'value' => $value];
    }
}
