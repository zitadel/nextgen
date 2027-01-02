<?php

declare(strict_types=1);

namespace Zitadel\Auth\Authorize;

/**
 * Asks the login server for the needed strength with `acr_values` and `max_age`.
 */
final readonly class ZitadelAssuranceStep implements ZitadelAuthorizeStepInterface
{
    /** @param list<string> $mfaAcrValues */
    public function __construct(
        private ZitadelAssurance $assurance,
        private array $mfaAcrValues = ['mfa'],
    ) {}

    #[\Override]
    public function prepare(ZitadelAuthorizeRequest $request): ZitadelAuthorizeRequest
    {
        $values = $this->assurance->acr !== [] ? $this->assurance->acr
            : ($this->assurance->mfa ? $this->mfaAcrValues : []);
        if ($values !== []) {
            $request = $request->withParameter('acr_values', implode(' ', $values));
        }
        if ($this->assurance->maxAgeSeconds !== null) {
            $request = $request->withParameter('max_age', (string) $this->assurance->maxAgeSeconds);
        }

        return $request;
    }

    #[\Override]
    public function accept(ZitadelAuthorizeAnswer $answer): ZitadelAuthorizeAnswer
    {
        return $answer;
    }
}
