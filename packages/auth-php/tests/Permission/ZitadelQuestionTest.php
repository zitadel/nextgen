<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Permission;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Permission\ZitadelQuestion;

final class ZitadelQuestionTest extends TestCase
{
    public function testHasATypedSubject(): void
    {
        $principal = new ZitadelPrincipal(ZitadelPrincipalKind::User, new ZitadelUserId('u'), new ZitadelClaims([]));
        $question = new ZitadelQuestion($principal, new ZitadelRole('admin'), context: ['a' => 1]);

        self::assertInstanceOf(ZitadelRole::class, $question->subject);
        self::assertSame(['a' => 1], $question->context);
    }
}
