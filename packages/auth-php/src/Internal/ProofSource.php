<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Zitadel\Auth\Proof\ZitadelProofSenderInterface;

/**
 * A token source that carries the `proofSender` option to the authorized client.
 *
 * @internal
 */
interface ProofSource
{
    public function proofSender(): ?ZitadelProofSenderInterface;
}
