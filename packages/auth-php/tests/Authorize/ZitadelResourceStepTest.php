<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Authorize;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Authorize\ZitadelAuthorizeRequest;
use Zitadel\Auth\Authorize\ZitadelResourceStep;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;

final class ZitadelResourceStepTest extends TestCase
{
    public function testNamesTheApi(): void
    {
        $request = new ZitadelResourceStep(new ZitadelResourceUrl('https://api.test'))->prepare(new ZitadelAuthorizeRequest());

        self::assertSame(['resource' => 'https://api.test'], $request->parameters);
    }
}
