<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Zitadel\Auth\Proof\ZitadelProofCheckerInterface;

/**
 * A checker of proofs that come with the `DPoP` scheme.
 *
 * @internal
 */
interface SchemeChecker extends ZitadelProofCheckerInterface
{
    /** @return non-empty-list<string> the accepted algorithms of proofs */
    public function algorithms(): array;

    /** True when a token that is bound to no key passes with `Bearer`. */
    public function allowsBearer(): bool;
}
