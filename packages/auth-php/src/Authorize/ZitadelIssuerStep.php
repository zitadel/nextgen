<?php

declare(strict_types=1);

namespace Zitadel\Auth\Authorize;

use Zitadel\Auth\Failure\ZitadelIssuerMismatchException;

/**
 * Checks which server answered the login (RFC 9207).
 */
final readonly class ZitadelIssuerStep implements ZitadelAuthorizeStepInterface
{
    #[\Override]
    public function prepare(ZitadelAuthorizeRequest $request): ZitadelAuthorizeRequest
    {
        return $request;
    }

    #[\Override]
    public function accept(ZitadelAuthorizeAnswer $answer): ZitadelAuthorizeAnswer
    {
        $issuer = $answer->parameters['iss'] ?? null;
        if (($issuer === null && $answer->issuerRequired) || ($issuer !== null && $issuer !== $answer->issuer->value)) {
            throw new ZitadelIssuerMismatchException('Another server answered the login.', standard: 'RFC 9207');
        }

        return $answer;
    }
}
