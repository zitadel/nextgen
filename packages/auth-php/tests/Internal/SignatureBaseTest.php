<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Internal;

use Nyholm\Psr7\Request;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Internal\SignatureBase;

final class SignatureBaseTest extends TestCase
{
    public function testBuildsTheLinesOfRfc9421(): void
    {
        $request = new Request('POST', 'https://Example.com/foo?x=1', ['X-A' => ' v ']);

        self::assertSame(
            "\"@method\": POST\n\"@authority\": example.com\n\"@path\": /foo\n\"@query\": ?x=1\n\"x-a\": v\n\"@signature-params\": p",
            SignatureBase::build($request, ['@method', '@authority', '@path', '@query', 'x-a'], 'p'),
        );
        self::assertNull(SignatureBase::build($request, ['@status'], 'p'));
    }
}
