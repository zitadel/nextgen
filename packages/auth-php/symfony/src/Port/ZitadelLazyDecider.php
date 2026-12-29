<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Port;

use Zitadel\Auth\Authzen\ZitadelAuthZenDecider;
use Zitadel\Auth\Authzen\ZitadelIdEncoding;
use Zitadel\Auth\Permission\ZitadelDeciderInterface;
use Zitadel\Auth\ZitadelAuth;

/**
 * The AuthZEN decision point of `zitadel.authzen`, built at the first question: it needs the
 * Zitadel object, which itself holds the decider, and it reads the metadata of the login server.
 *
 * @internal
 */
final class ZitadelLazyDecider implements ZitadelDeciderInterface
{
    private ?ZitadelAuthZenDecider $decider = null;

    /** @param \Closure(): ZitadelAuth $auth */
    public function __construct(
        private readonly \Closure $auth,
        private readonly ?string $endpoint = null,
        private readonly ZitadelIdEncoding $idEncoding = ZitadelIdEncoding::None,
    ) {}

    #[\Override]
    public function decide(array $questions): array
    {
        $this->decider ??= new ZitadelAuthZenDecider(($this->auth)(), $this->endpoint, idEncoding: $this->idEncoding);

        return $this->decider->decide($questions);
    }
}
