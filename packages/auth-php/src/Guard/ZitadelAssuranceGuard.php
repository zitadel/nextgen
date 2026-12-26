<?php

declare(strict_types=1);

namespace Zitadel\Auth\Guard;

use Psr\Clock\ClockInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Failure\ZitadelChallenge;
use Zitadel\Auth\Failure\ZitadelErrorCode;

/**
 * Needs a stronger or newer login (RFC 9470).
 */
final readonly class ZitadelAssuranceGuard implements ZitadelGuardInterface
{
    /** @param list<string> $mfaAcrValues */
    public function __construct(
        private ZitadelAssurance $assurance,
        private ClockInterface $clock,
        private array $mfaAcrValues = ['mfa'],
        private int $leeway = 60,
    ) {}

    #[\Override]
    public function decide(ServerRequestInterface $request): ZitadelProceed|ZitadelRefuse
    {
        $principal = $request->getAttribute(ZitadelPrincipal::class);
        if (!$principal instanceof ZitadelPrincipal) {
            return new ZitadelRefuse(401, ZitadelErrorCode::LoginRequired);
        }
        $met = $this->assurance->isMet(
            $principal->acr,
            $principal->amr,
            $principal->authTime,
            $this->clock->now()->getTimestamp(),
            $this->mfaAcrValues,
            $this->leeway,
        );
        if ($met) {
            return new ZitadelProceed();
        }
        $parameters = ['error' => 'insufficient_user_authentication'];
        $acr = $this->assurance->acr !== [] ? $this->assurance->acr : ($this->assurance->mfa ? $this->mfaAcrValues : []);
        if ($acr !== []) {
            $parameters['acr_values'] = implode(' ', $acr);
        }
        if ($this->assurance->maxAgeSeconds !== null) {
            $parameters['max_age'] = (string) $this->assurance->maxAgeSeconds;
        }

        return new ZitadelRefuse(401, ZitadelErrorCode::AssuranceRequired, new ZitadelChallenge('Bearer', $parameters));
    }
}
