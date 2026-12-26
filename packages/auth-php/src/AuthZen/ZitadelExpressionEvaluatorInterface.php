<?php

declare(strict_types=1);

namespace Zitadel\Auth\AuthZen;

/**
 * Fills the `$` expressions of a COAZ mapping. The expression comes without its `$`.
 */
interface ZitadelExpressionEvaluatorInterface
{
    /**
     * @param array<string, mixed> $token
     * @param array<string, mixed> $params
     * @return array{present: bool, value: mixed} not present when an optional selection finds no key
     * @throws \Zitadel\Auth\Failure\ZitadelConfigInvalidException when the expression cannot be used
     */
    public function evaluate(string $expression, array $token, array $params): array;
}
