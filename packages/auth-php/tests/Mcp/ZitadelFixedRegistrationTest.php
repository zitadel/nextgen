<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Mcp;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Mcp\ZitadelFixedRegistration;
use Zitadel\Auth\Metadata\ZitadelServerMetadata;

final class ZitadelFixedRegistrationTest extends TestCase
{
    public function testAppliesToItsLoginServerOnly(): void
    {
        $registration = new ZitadelFixedRegistration(new ZitadelIssuer('https://a.test'), new ZitadelClientId('c'));
        $metadata = static fn(string $i): ZitadelServerMetadata => ZitadelServerMetadata::fromArray(new ZitadelIssuer($i), ['issuer' => $i]);

        self::assertSame('c', $registration->client($metadata('https://a.test'))?->clientId->value);
        self::assertNull($registration->client($metadata('https://b.test')));
    }
}
