<?php

declare(strict_types=1);

namespace Zitadel\Auth\AuthZen;

use Zitadel\Auth\Permission\ZitadelAnswer;

/**
 * Answers the questions of the MCP endpoint.
 */
interface ZitadelCoazEvaluatorInterface
{
    /**
     * @param list<ZitadelEvaluation> $questions
     * @return list<ZitadelAnswer> one for each question, in the same order
     */
    public function evaluate(array $questions): array;
}
