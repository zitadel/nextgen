<?php

declare(strict_types=1);

namespace Zitadel\Auth\Mcp;

use Zitadel\Auth\AuthZen\ZitadelEvaluation;
use Zitadel\Auth\Permission\ZitadelAnswer;

/**
 * Answers the questions of the MCP gate.
 */
interface ZitadelCoazEvaluatorInterface
{
    /**
     * @param list<ZitadelEvaluation> $questions
     * @return list<ZitadelAnswer> one for each question, in the same order
     */
    public function evaluate(array $questions): array;
}
