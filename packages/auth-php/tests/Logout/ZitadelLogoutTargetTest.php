<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Logout;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Identifier\ZitadelServerSessionId;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Logout\ZitadelLogoutTarget;
use Zitadel\Auth\Session\ZitadelMemoryStore;
use Zitadel\Auth\Session\ZitadelUserSessionRecord;

final class ZitadelLogoutTargetTest extends TestCase
{
    public function testEndsOnlyTheNamedServerSession(): void
    {
        $store = new ZitadelMemoryStore();
        foreach (['1' => 'a', '2' => 'b'] as $id => $server) {
            $store->create(new ZitadelUserSessionRecord(new ZitadelSessionId((string) $id), new ZitadelUserId('u'), 'd', 9, new ZitadelServerSessionId($server)));
        }

        new ZitadelLogoutTarget(new ZitadelUserId('u'), new ZitadelServerSessionId('a'))->end($store);

        self::assertNull($store->read(new ZitadelSessionId('1')));
        self::assertNotNull($store->read(new ZitadelSessionId('2')));
    }

    public function testRefusesATargetThatNamesNothing(): void
    {
        $this->expectException(ZitadelTokenInvalidException::class);

        new ZitadelLogoutTarget();
    }
}
