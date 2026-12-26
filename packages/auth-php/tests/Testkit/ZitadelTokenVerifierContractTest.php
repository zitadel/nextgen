<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use Nyholm\Psr7\Factory\Psr17Factory;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Dialect\ZitadelExpectation;
use Zitadel\Auth\Dialect\ZitadelTokenVerifierInterface;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Port\ZitadelHttp;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Testkit\ZitadelFakeIssuer;
use Zitadel\Auth\Testkit\ZitadelTokenVerifierContract;
use Zitadel\Auth\ZitadelAuth;

final class ZitadelTokenVerifierContractTest extends ZitadelTokenVerifierContract
{
    private ?ZitadelFakeIssuer $issuer = null;

    #[\Override]
    protected function createVerifier(): ZitadelTokenVerifierInterface
    {
        $issuer = $this->issuer();

        return new ZitadelAuth($issuer->config(), ZitadelHttp::from($issuer->httpClient(), new Psr17Factory()), new ZitadelMemoryCache())->verifiers->local();
    }

    #[\Override]
    protected function createExpectation(): ZitadelExpectation
    {
        return new ZitadelExpectation($this->issuer()->issuer, [new ZitadelAudience('api')]);
    }

    #[\Override]
    protected function createToken(): ZitadelAccessToken
    {
        return $this->issuer()->user('u')->token('api');
    }

    private function issuer(): ZitadelFakeIssuer
    {
        return $this->issuer ??= ZitadelFakeIssuer::create();
    }
}
