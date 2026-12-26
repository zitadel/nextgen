<?php

declare(strict_types=1);

namespace Zitadel\Auth\Permission;

/**
 * Answers questions. One answer for each question, in the same order.
 */
interface ZitadelDeciderInterface
{
    /**
     * @param list<ZitadelQuestion> $questions
     * @return list<ZitadelAnswer>
     */
    public function decide(array $questions): array;
}
