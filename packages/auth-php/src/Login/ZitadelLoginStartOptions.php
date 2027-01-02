<?php

declare(strict_types=1);

namespace Zitadel\Auth\Login;

use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Identifier\ZitadelIdpId;
use Zitadel\Auth\Identifier\ZitadelProjectId;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelTeamId;

/**
 * What one login asks for.
 */
final readonly class ZitadelLoginStartOptions
{
    /**
     * @param string|null $returnTo a path of the application that the user sees after the login
     * @param list<ZitadelScope> $scopes
     * @param list<string> $uiLocales
     * @param list<ZitadelResourceUrl> $resources the APIs that the tokens are for (RFC 8707);
     *                                           `tokens->accessTokenFor()` gives tokens only for these
     * @param array<string, ZitadelProjectId> $projects the ZITADEL v4 project of a resource, by its address
     */
    public function __construct(
        public ?string $returnTo = null,
        public array $scopes = [],
        public ?ZitadelTeamId $team = null,
        public ?string $loginHint = null,
        public ?ZitadelIdpId $idpHint = null,
        public array $uiLocales = [],
        public ?ZitadelPrompt $prompt = null,
        public ?ZitadelAssurance $assurance = null,
        public array $resources = [],
        public array $projects = [],
    ) {}
}
