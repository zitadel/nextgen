<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Credential;

use PHPUnit\Framework\Attributes\DataProvider;
use Zitadel\Auth\Credential\ZitadelPublicCredential;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Credential\ZitadelSecretCredential;
use Zitadel\Auth\Credential\ZitadelSignedCredential;
use Zitadel\Auth\Credential\ZitadelTokenRequest;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Jose\ZitadelJwt;
use Zitadel\Auth\Jose\ZitadelStandardAlgorithms;
use Zitadel\Auth\Tests\AuthTestCase;

final class CredentialTest extends AuthTestCase
{
    /** @param \Closure(self): void $case */
    #[DataProvider('publicCases')]
    public function testPublicCredential(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function publicCases(): iterable
    {
        yield 'the client id' => [static function (self $t): void {
            $signed = new ZitadelPublicCredential(new ZitadelClientId('app'))->authenticate($t->tokenRequest());
            self::assertSame(['client_id' => 'app'], $signed->parameters);
        }];
        yield 'no headers' => [static function (self $t): void {
            $signed = new ZitadelPublicCredential(new ZitadelClientId('app'))->authenticate($t->tokenRequest());
            self::assertSame([], $signed->headers);
        }];
        yield 'the request is not changed' => [static function (self $t): void {
            $request = $t->tokenRequest();
            new ZitadelPublicCredential(new ZitadelClientId('app'))->authenticate($request);
            self::assertSame([], $request->parameters);
        }];
        yield 'a changed request keeps the first parameters' => [static function (self $t): void {
            $first = new ZitadelTokenRequest($t->tokenRequest()->endpoint, ['a' => '1']);
            $second = $first->withParameter('b', '2')->withHeader('X-One', 'y');
            self::assertSame(['a' => '1'], $first->parameters);
        }];
        yield 'a changed request keeps the first headers' => [static function (self $t): void {
            $first = new ZitadelTokenRequest($t->tokenRequest()->endpoint, ['a' => '1']);
            $second = $first->withParameter('b', '2')->withHeader('X-One', 'y');
            self::assertSame([], $first->headers);
        }];
        yield 'the changed request adds a parameter' => [static function (self $t): void {
            $first = new ZitadelTokenRequest($t->tokenRequest()->endpoint, ['a' => '1']);
            $second = $first->withParameter('b', '2')->withHeader('X-One', 'y');
            self::assertSame(['a' => '1', 'b' => '2'], $second->parameters);
        }];
        yield 'the changed request adds a header' => [static function (self $t): void {
            $first = new ZitadelTokenRequest($t->tokenRequest()->endpoint, ['a' => '1']);
            $second = $first->withParameter('b', '2')->withHeader('X-One', 'y');
            self::assertSame(['X-One' => 'y'], $second->headers);
        }];
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('secretCases')]
    public function testSecretCredential(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function secretCases(): iterable
    {
        yield 'basic authorization' => [static function (self $t): void {
            $header = new ZitadelSecretCredential(new ZitadelClientId('a:b'), new ZitadelSecret('p@ss word'))->authenticate($t->tokenRequest());
            self::assertSame(['Authorization' => 'Basic ' . base64_encode('a%3Ab:p%40ss+word')], $header->headers);
        }];
        yield 'no parameters with basic authorization' => [static function (self $t): void {
            $header = new ZitadelSecretCredential(new ZitadelClientId('a:b'), new ZitadelSecret('p@ss word'))->authenticate($t->tokenRequest());
            self::assertSame([], $header->parameters);
        }];
        yield 'the secret in the body' => [static function (self $t): void {
            $body = new ZitadelSecretCredential(new ZitadelClientId('job'), new ZitadelSecret('p w:d'), true)->authenticate($t->tokenRequest());
            self::assertSame(['client_id' => 'job', 'client_secret' => 'p w:d'], $body->parameters);
        }];
        yield 'no header with the secret in the body' => [static function (self $t): void {
            $body = new ZitadelSecretCredential(new ZitadelClientId('job'), new ZitadelSecret('p w:d'), true)->authenticate($t->tokenRequest());
            self::assertSame([], $body->headers);
        }];
        yield 'an empty secret cannot be built' => [static function (self $t): void {
            $t->expectException(ZitadelConfigInvalidException::class);
            new ZitadelSecret('');
        }];
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('signedCases')]
    public function testSignedCredential(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function signedCases(): iterable
    {
        yield 'refused without a client ID' => [static function (self $t): void {
            $t->expectException(ZitadelConfigInvalidException::class);
            new ZitadelSignedCredential($t->issuer->signer)->authenticate($t->tokenRequest());
        }];
        yield 'the subject' => [static function (self $t): void {
            $jwt = $t->assertion();
            self::assertSame('app', $jwt->claims->string('sub'));
        }];
        yield 'the audience' => [static function (self $t): void {
            $jwt = $t->assertion();
            self::assertSame($t->issuer->issuer->value, $jwt->claims->string('aud'));
        }];
        yield 'an id' => [static function (self $t): void {
            $jwt = $t->assertion();
            self::assertNotEmpty($jwt->claims->string('jti'));
        }];
        yield 'one minute of life' => [static function (self $t): void {
            $jwt = $t->assertion();
            self::assertSame($t->clock->now()->getTimestamp() + 60, $jwt->claims->time('exp'));
        }];
    }

    /** The signed assertion that a signed credential sends. */
    private function assertion(): ZitadelJwt
    {
        $credential = new ZitadelSignedCredential($this->issuer->signer, new ZitadelClientId('app'), $this->issuer->issuer, $this->clock);
        $request = $credential->authenticate($this->tokenRequest());
        $jwt = ZitadelJwt::parse(Json::strings([$request->parameters['client_assertion'] ?? ''])[0] ?? '');
        $jwt->verify($this->issuer->signer->publicKey(), ZitadelStandardAlgorithms::all());

        return $jwt;
    }

    private function tokenRequest(): ZitadelTokenRequest
    {
        return new ZitadelTokenRequest(new \Uri\Rfc3986\Uri('https://z.example.com/token'));
    }
}
