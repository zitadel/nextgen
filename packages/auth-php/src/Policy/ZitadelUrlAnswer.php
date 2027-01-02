<?php

declare(strict_types=1);

namespace Zitadel\Auth\Policy;

use Mcp\Schema\Result\InputRequiredResult;
use Zitadel\Auth\Failure\ZitadelCallbackInvalidException;

/**
 * In a tool call: whether the question is answered, and what to return while it is not. On the
 * page of the question: `complete` marks it as done.
 */
final readonly class ZitadelUrlAnswer
{
    /** @param (\Closure(): void)|null $complete */
    public function __construct(
        public bool $answered,
        private ?InputRequiredResult $result = null,
        private ?\Closure $complete = null,
    ) {}

    /** What the tool returns while the question has no answer. */
    public function result(): ?InputRequiredResult
    {
        return $this->result;
    }

    public function complete(): void
    {
        ($this->complete ?? throw new ZitadelCallbackInvalidException('There is no question to complete.'))();
    }
}
