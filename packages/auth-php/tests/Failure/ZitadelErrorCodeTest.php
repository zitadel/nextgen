<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Failure;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelTemporaryException;
use Zitadel\Auth\Tests\Vectors;

final class ZitadelErrorCodeTest extends TestCase
{
    public function testHoldsExactlyTheSharedCodeList(): void
    {
        self::assertSame(
            [
                'assurance_required',
                'callback_invalid',
                'config_invalid',
                'credential_failed',
                'issuer_mismatch',
                'issuer_not_allowed',
                'login_refused',
                'login_required',
                'permission_missing',
                'proof_invalid',
                'proof_repeated',
                'renewal_refused',
                'server_refused',
                'server_unavailable',
                'session_too_large',
                'store_unavailable',
                'token_expired',
                'token_invalid',
                'try_again',
                'webhook_invalid',
            ],
            array_column(ZitadelErrorCode::cases(), 'value'),
        );
    }

    public function testGivesTheStatusOfGo(): void
    {
        self::assertSame(400, ZitadelErrorCode::CallbackInvalid->httpStatus());
        self::assertSame(403, ZitadelErrorCode::LoginRefused->httpStatus());
        self::assertSame(502, ZitadelErrorCode::ServerRefused->httpStatus());
        self::assertSame(500, ZitadelErrorCode::ConfigInvalid->httpStatus());
    }

    public function testHasTheCodesAndStatusOfEveryLibrary(): void
    {
        $codes = [];
        foreach (Vectors::cases('errors', 'codes') as [$case]) {
            $code = ZitadelErrorCode::from(Vectors::text($case['code']));
            $codes[] = $code;
            self::assertSame($case['httpStatus'], $code->httpStatus(), $code->value);
            $class = 'Zitadel\\Auth\\Failure\\Zitadel' . $code->name . 'Exception';
            self::assertTrue(class_exists($class), $class);
            self::assertSame($case['temporary'], is_subclass_of($class, ZitadelTemporaryException::class), $code->value);
        }

        self::assertEqualsCanonicalizing(ZitadelErrorCode::cases(), $codes);
    }
}
