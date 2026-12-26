<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Authorize;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Authorize\ZitadelAuthorizeAnswer;
use Zitadel\Auth\Authorize\ZitadelIssuerStep;
use Zitadel\Auth\Failure\ZitadelIssuerMismatchException;
use Zitadel\Auth\Identifier\ZitadelIssuer;

final class ZitadelIssuerStepTest extends TestCase
{
    /** @param array<string, string> $parameters */
    #[DataProvider('refused')]
    public function testRefusesAnotherOrAMissingIssuer(array $parameters, bool $required): void
    {
        $this->expectException(ZitadelIssuerMismatchException::class);

        new ZitadelIssuerStep()->accept(new ZitadelAuthorizeAnswer($parameters, 's', new ZitadelIssuer('https://a.test'), $required));
    }

    /** @return iterable<array{array<string, string>, bool}> */
    public static function refused(): iterable
    {
        yield [['iss' => 'https://evil.test'], false];
        yield [[], true];
    }

    public function testAcceptsTheRightIssuer(): void
    {
        $answer = new ZitadelAuthorizeAnswer(['iss' => 'https://a.test'], 's', new ZitadelIssuer('https://a.test'), true);

        self::assertSame($answer, new ZitadelIssuerStep()->accept($answer));
    }
}
