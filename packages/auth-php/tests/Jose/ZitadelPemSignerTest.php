<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Jose;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Jose\ZitadelPemSigner;

final class ZitadelPemSignerTest extends TestCase
{
    public function testRefusesAKeyThatDoesNotFit(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelPemSigner(new ZitadelSecret('not a key'));
    }
}
