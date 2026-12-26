<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Types;

use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelUserId;

/** Wrong on purpose: PHPStan must refuse to take a user ID as a client ID. */
final class UserIdIsNotClientId
{
    public function mix(ZitadelUserId $user): string
    {
        return $this->read($user);
    }

    private function read(ZitadelClientId $client): string
    {
        return $client->value;
    }
}
