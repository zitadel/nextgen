<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests;

/**
 * Records the shared case of the data set of a test that passed.
 */
trait RecordsVectors
{
    #[\Override]
    protected function assertPostConditions(): void
    {
        parent::assertPostConditions();
        Vectors::passed((string) $this->dataName());
    }
}
