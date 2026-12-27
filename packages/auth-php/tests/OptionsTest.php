<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests;

use PHPUnit\Framework\Attributes\TestWith;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Logout\ZitadelLogoutReceiverInterface;
use Zitadel\Auth\ZitadelAuthOptions;

final class OptionsTest extends AuthTestCase
{
    /** @param list<string> $paths */
    #[TestWith([['own', '/own/']], 'one path twice')]
    #[TestWith([['']], 'an empty path')]
    #[TestWith([['/']], 'the root path')]
    public function testMissingPartsAreRefused(array $paths): void
    {
        $receiver = self::createStub(ZitadelLogoutReceiverInterface::class);
        try {
            $this->auth(new ZitadelAuthOptions(logoutReceivers: array_fill_keys($paths, $receiver)))->routes();
            self::fail('Accepted the receivers.');
        } catch (ZitadelConfigInvalidException $error) {
            self::assertSame('logoutReceivers', $error->field);
        }
    }
}
