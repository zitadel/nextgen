<?php

declare(strict_types=1);

namespace Zitadel\Auth\Grant;

use Zitadel\Auth\Identifier\ZitadelResourceUrl;

/**
 * Exchanges the authorization code of a login.
 */
final readonly class ZitadelCodeGrant implements ZitadelGrantInterface
{
    /** @param list<ZitadelResourceUrl> $resources the APIs of the login (RFC 8707) */
    public function __construct(
        #[\SensitiveParameter]
        private string $code,
        private string $redirectUrl,
        #[\SensitiveParameter]
        private string $verifier,
        private array $resources = [],
    ) {}

    /** @return array<non-empty-string, string|list<string>> */
    #[\Override]
    public function parameters(): array
    {
        $resources = array_map(static fn(ZitadelResourceUrl $r): string => $r->value, $this->resources);

        return [
            'grant_type' => 'authorization_code',
            'code' => $this->code,
            'redirect_uri' => $this->redirectUrl,
            'code_verifier' => $this->verifier,
            ...($resources === [] ? [] : ['resource' => $resources]),
        ];
    }
}
