<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel\Auth;

use Illuminate\Contracts\Auth\Authenticatable;
use Zitadel\Auth\Dialect\ZitadelPrincipal;

/**
 * The user of an application without an own user model. ZITADEL holds the password, and there
 * is no "remember me" token.
 */
final readonly class ZitadelUser implements Authenticatable
{
    public function __construct(public ZitadelPrincipal $principal) {}

    #[\Override]
    public function getAuthIdentifierName(): string
    {
        return 'id';
    }

    #[\Override]
    public function getAuthIdentifier(): string
    {
        return $this->principal->id->value;
    }

    #[\Override]
    public function getAuthPasswordName(): string
    {
        return 'password';
    }

    #[\Override]
    public function getAuthPassword(): string
    {
        return '';
    }

    #[\Override]
    public function getRememberToken(): string
    {
        return '';
    }

    /** @param string $value */
    #[\Override]
    public function setRememberToken($value): void {}

    #[\Override]
    public function getRememberTokenName(): string
    {
        return '';
    }
}
