<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Session;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Session\ZitadelUserSessionRecord;

final class ZitadelUserSessionRecordTest extends TestCase
{
    public function testKeepsItsValues(): void
    {
        $record = new ZitadelUserSessionRecord(new ZitadelSessionId('s'), new ZitadelUserId('u'), 'sealed', 9);

        self::assertSame(['s', 'u', 'sealed', 9, null], [$record->id->value, $record->userId->value, $record->data, $record->expiresAt, $record->serverSessionId]);
    }
}
