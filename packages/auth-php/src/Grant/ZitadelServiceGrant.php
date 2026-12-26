<?php

declare(strict_types=1);

namespace Zitadel\Auth\Grant;

use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Internal\Grants;

/**
 * A token for a job that runs without a user (client credentials).
 */
final readonly class ZitadelServiceGrant implements ZitadelGrantInterface
{
    /** @param list<ZitadelScope> $scopes */
    public function __construct(public array $scopes = [], public ?ZitadelResourceUrl $resource = null) {}

    #[\Override]
    public function parameters(): array
    {
        return ['grant_type' => 'client_credentials', ...Grants::optional($this->scopes, $this->resource)];
    }
}
