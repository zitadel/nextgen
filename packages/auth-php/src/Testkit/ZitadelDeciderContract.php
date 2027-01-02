<?php

declare(strict_types=1);

namespace Zitadel\Auth\Testkit;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Permission\ZitadelDeciderInterface;
use Zitadel\Auth\Permission\ZitadelQuestion;

/**
 * The rules of a decider.
 *
 * Extend this class and return your implementation from the factory.
 */
abstract class ZitadelDeciderContract extends TestCase
{
    abstract protected function createDecider(): ZitadelDeciderInterface;

    /** @return list<ZitadelQuestion> questions with different subjects */
    abstract protected function createQuestions(): array;

    public function testAnswersEachQuestionInItsOrder(): void
    {
        $decider = $this->createDecider();
        $questions = $this->createQuestions();

        $answers = $decider->decide($questions);
        $reversed = $decider->decide(array_reverse($questions));

        self::assertCount(count($questions), $answers);
        self::assertEquals(array_reverse($answers), $reversed);
        self::assertSame([], $decider->decide([]));
    }
}
