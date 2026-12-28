<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Proof;

use Nyholm\Psr7\Request;
use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\Attributes\TestWith;
use PHPUnit\Framework\TestCase;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelProofLimitReachedException;
use Zitadel\Auth\Failure\ZitadelProofRepeatedException;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
use Zitadel\Auth\Internal\Dpop;
use Zitadel\Auth\Internal\ProofHeaders;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Jose\ZitadelJwt;
use Zitadel\Auth\Port\ZitadelAddOutcome;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Port\ZitadelQuota;
use Zitadel\Auth\Proof\ZitadelDPoPChecker;
use Zitadel\Auth\Proof\ZitadelDPoPSender;
use Zitadel\Auth\Proof\ZitadelReplayGuard;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Tests\DpopKeys;
use Zitadel\Auth\Tests\TestKeys;

final class DpopTest extends TestCase
{
    /** @return array{ath: string, description: string, publicKey: array<string, string>, thumbprint: string, token: string, window: int, cases: list<array{name: string, by?: string, now: int, method: string, url: string, token: string, jkt: string, proof: string, result: string}>, targets: list<array{address: string, htu: string}>} */
    private static function dpop(): array
    {
        return [
            'ath' => 'SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0',
            'cases' => [
                [
                    'name' => 'a valid proof',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::jws('ed', '{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}', '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}'),
                    'result' => 'ok',
                ],
                [
                    'name' => 'an ES256 proof',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ec'),
                    'proof' => TestKeys::jws('ec', '{"alg":"ES256","jwk":{jwk:ec},"typ":"dpop+jwt"}', '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}'),
                    'result' => 'ok',
                ],
                [
                    'name' => 'iat at the start of the window',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::jws('ed', '{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}', '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1699999700,"jti":"id-1"}'),
                    'result' => 'ok',
                ],
                [
                    'name' => 'iat at the end of the window',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::jws('ed', '{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}', '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000300,"jti":"id-1"}'),
                    'result' => 'ok',
                ],
                [
                    'name' => 'iat too old',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::jws('ed', '{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}', '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1699999699,"jti":"id-1"}'),
                    'result' => 'invalid_dpop_proof',
                ],
                [
                    'name' => 'iat too far ahead',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::jws('ed', '{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}', '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000301,"jti":"id-1"}'),
                    'result' => 'invalid_dpop_proof',
                ],
                [
                    'name' => 'no iat',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::jws('ed', '{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}', '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","jti":"id-1"}'),
                    'result' => 'invalid_dpop_proof',
                ],
                [
                    'name' => 'iat is text',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::jws('ed', '{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}', '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":"1700000000","jti":"id-1"}'),
                    'result' => 'invalid_dpop_proof',
                ],
                [
                    'name' => 'no jti',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::jws('ed', '{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}', '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000}'),
                    'result' => 'invalid_dpop_proof',
                ],
                [
                    'name' => 'another method',
                    'now' => 1700000000,
                    'method' => 'DELETE',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::jws('ed', '{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}', '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}'),
                    'result' => 'invalid_dpop_proof',
                ],
                [
                    'name' => 'htm in lower case',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::jws('ed', '{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}', '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"get","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}'),
                    'result' => 'invalid_dpop_proof',
                ],
                [
                    'name' => 'another path',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/other',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::jws('ed', '{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}', '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}'),
                    'result' => 'invalid_dpop_proof',
                ],
                [
                    'name' => 'another host',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::jws('ed', '{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}', '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://evil.example.com/orders","iat":1700000000,"jti":"id-1"}'),
                    'result' => 'invalid_dpop_proof',
                ],
                [
                    'name' => 'another scheme',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::jws('ed', '{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}', '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"http://api.example.com/orders","iat":1700000000,"jti":"id-1"}'),
                    'result' => 'invalid_dpop_proof',
                ],
                [
                    'name' => 'htu with user info',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::jws('ed', '{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}', '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://a@api.example.com/orders","iat":1700000000,"jti":"id-1"}'),
                    'result' => 'invalid_dpop_proof',
                ],
                [
                    'name' => 'htu with query, fragment, default port and capitals',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::jws('ed', '{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}', '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"HTTPS://API.example.com:443/orders?x=1#y","iat":1700000000,"jti":"id-1"}'),
                    'result' => 'ok',
                ],
                [
                    'name' => 'the query of the request is ignored',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders?page=2',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::jws('ed', '{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}', '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}'),
                    'result' => 'ok',
                ],
                [
                    'name' => 'an escaped slash is not a slash',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/a/b',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::jws('ed', '{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}', '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/a%2Fb","iat":1700000000,"jti":"id-1"}'),
                    'result' => 'invalid_dpop_proof',
                ],
                [
                    'name' => 'an unreserved character can be escaped',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::jws('ed', '{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}', '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/%6Frders","iat":1700000000,"jti":"id-1"}'),
                    'result' => 'ok',
                ],
                [
                    'name' => 'no ath',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::jws('ed', '{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}', '{"htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}'),
                    'result' => 'invalid_dpop_proof',
                ],
                [
                    'name' => 'the ath of another token',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::jws('ed', '{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}', '{"ath":"2SmKENGwc1g33EvYXaxkGw887yekfl1TpU8vP1svz_o","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}'),
                    'result' => 'invalid_dpop_proof',
                ],
                [
                    'name' => 'another token with this proof',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'stolen',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::jws('ed', '{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}', '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}'),
                    'result' => 'invalid_dpop_proof',
                ],
                [
                    'name' => 'a key that the token is not bound to',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::jws('other-ed', '{"alg":"EdDSA","jwk":{jwk:other-ed},"typ":"dpop+jwt"}', '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}'),
                    'result' => 'invalid_token',
                ],
                [
                    'name' => 'a token that is bound to no key',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'at-1.example.token',
                    'jkt' => '',
                    'proof' => TestKeys::jws('ed', '{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}', '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}'),
                    'result' => 'invalid_token',
                ],
                [
                    'name' => 'signed by another key than the jwk',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::jws('other-ed', '{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}', '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}'),
                    'result' => 'invalid_dpop_proof',
                ],
                [
                    'name' => 'typ JWT',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::jws('ed', '{"alg":"EdDSA","jwk":{jwk:ed},"typ":"JWT"}', '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}'),
                    'result' => 'invalid_dpop_proof',
                ],
                [
                    'name' => 'no typ',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::jws('ed', '{"alg":"EdDSA","jwk":{jwk:ed}}', '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}'),
                    'result' => 'invalid_dpop_proof',
                ],
                [
                    'name' => 'no jwk',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::jws('ed', '{"alg":"EdDSA","typ":"dpop+jwt"}', '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}'),
                    'result' => 'invalid_dpop_proof',
                ],
                [
                    'name' => 'a jwk with the private key',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::jws('ed', str_replace('{x}', TestKeys::jwk('ed')['x'], '{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"{x}","d":"{private:ed}"},"typ":"dpop+jwt"}'), '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}'),
                    'result' => 'invalid_dpop_proof',
                ],
                [
                    'name' => 'a critical header',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::jws('ed', '{"alg":"EdDSA","crit":["exp"],"jwk":{jwk:ed},"typ":"dpop+jwt"}', '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}'),
                    'result' => 'invalid_dpop_proof',
                ],
                [
                    'name' => 'alg none',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::unsigned('{"alg":"none","typ":"dpop+jwt","jwk":{jwk:ed}}', '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}'),
                    'result' => 'invalid_dpop_proof',
                ],
                [
                    'name' => 'alg HS256',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::hmac($secret = TestKeys::encode(random_bytes(32)), str_replace('{secret}', $secret, '{"alg":"HS256","typ":"dpop+jwt","jwk":{"kty":"oct","k":"{secret}"}}'), '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}'),
                    'result' => 'invalid_dpop_proof',
                ],
                [
                    'name' => 'not a JWT',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => 'abc',
                    'result' => 'invalid_dpop_proof',
                ],
                [
                    'name' => 'too long',
                    'now' => 1700000000,
                    'method' => 'GET',
                    'url' => 'https://api.example.com/orders',
                    'token' => 'at-1.example.token',
                    'jkt' => TestKeys::thumbprint('ed'),
                    'proof' => TestKeys::jws('ed', '{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}', '{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"' . str_repeat('a', 5000) . '"}'),
                    'result' => 'invalid_dpop_proof',
                ],
                [
                    'name' => "RFC 9449 \u{A7}7.1, call with a token",
                    'by' => "RFC 9449 \u{A7}7.1, call with a token",
                    'now' => 1562262618,
                    'method' => 'GET',
                    'url' => 'https://resource.example.org/protectedresource',
                    'token' => 'Kz~8mXK1EalYznwH-LC-1fBAo.4Ljp~zsPE_NeO.gxU',
                    'jkt' => '0ZcOCORZNYy-DWpqq30jZyJGHTN0d2HglBV3uiguA4I',
                    'proof' => 'eyJ0eXAiOiJkcG9wK2p3dCIsImFsZyI6IkVTMjU2IiwiandrIjp7Imt0eSI6IkVDIiwieCI6Imw4dEZyaHgtMzR0VjNoUklDUkRZOXpDa0RscEJoRjQyVVFVZldWQVdCRnMiLCJ5IjoiOVZFNGpmX09rX282NHpiVFRsY3VOSmFqSG10NnY5VERWclUwQ2R2R1JEQSIsImNydiI6IlAtMjU2In19.eyJqdGkiOiJlMWozVl9iS2ljOC1MQUVCIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9yZXNvdXJjZS5leGFtcGxlLm9yZy9wcm90ZWN0ZWRyZXNvdXJjZSIsImlhdCI6MTU2MjI2MjYxOCwiYXRoIjoiZlVIeU8ycjJaM0RaNTNFc05yV0JiMHhXWG9hTnk1OUlpS0NBcWtzbVFFbyJ9.2oW9RP35yRqzhrtNP86L-Ey71EOptxRimPPToA1plemAgR6pxHF8y6-yqyVnmcw6Fy1dqd-jfxSYoMxhAJpLjA',
                    'result' => 'ok',
                ],
                [
                    'name' => 'oauth4webapi 3.8.9 ES256',
                    'by' => 'oauth4webapi 3.8.9 ES256',
                    'now' => 1797918984,
                    'method' => 'POST',
                    'url' => 'https://api.example.com/mcp',
                    'token' => 'at-1.example.token',
                    'jkt' => 'YVNDZbdRmOtjacnTBydkO41dAfJzpHR-5eVY3XNSdhI',
                    'proof' => 'eyJhbGciOiJFUzI1NiIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6IkVDIiwieCI6IjhSOGZhNHRXZ3pRcUo4YUdfclZpdk5MS3hDeGtNVV9kV0YtY0J1ODhrRVEiLCJ5IjoiUksxSi15S21yX3czN0FKZG5nY0wwUkpYS19GVFk0b0Q4WTVFek8tS2h6ayIsImNydiI6IlAtMjU2In19.eyJpYXQiOjE3OTc5MTg5ODQsImp0aSI6IjFMNV95bXZzNTl5dlVTbnNSTXBVNlZkSHpzQlU3S2Y5RS13TmZ4dTlVQUUiLCJodG0iOiJQT1NUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vbWNwIiwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2tsMCJ9.SOUYgv1o6Ujww5Hd6aJBYywRiRAzt5NYUNoGiRH8k8n2m1I5-pAhnIdl_PeFB5yKnKym1_UsSHaCH6irOD0K1A',
                    'result' => 'ok',
                ],
                [
                    'name' => '@modelcontextprotocol/client 2.6.0 ES256',
                    'by' => '@modelcontextprotocol/client 2.6.0 ES256',
                    'now' => 1797918984,
                    'method' => 'POST',
                    'url' => 'https://api.example.com/mcp',
                    'token' => 'at-1.example.token',
                    'jkt' => 'MWL0J8RlOxFRf7bzIAxFyvCtPSMaIjrry_yEGs3E2vU',
                    'proof' => 'eyJhbGciOiJFUzI1NiIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6IkVDIiwieCI6IjJDUExIM2NVanZKd0ttbFRjc2YyZ2tqcS1WcXo5VkRpZlJkM2ZxYjhhR2siLCJ5IjoiY05Ta1NLbGdMRHJkWno4eFo5T2RkVmFlRWlLV3NYQ0Z1NHdMRjRRajQ1ZyIsImNydiI6IlAtMjU2In19.eyJqdGkiOiJrRTVUX1ZlUVg2Q1c4RVA5b3hPcjhBIiwiaHRtIjoiUE9TVCIsImh0dSI6Imh0dHBzOi8vYXBpLmV4YW1wbGUuY29tL21jcCIsImlhdCI6MTc5NzkxODk4NCwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2tsMCJ9.g8uILIDnr_hVnGwsHSW5aeYNrK3bSKbucy2hyUk_q20HvBn6K0i23qU6cjYHw8mMyALDznv10ncFzxaMpsUH7Q',
                    'result' => 'ok',
                ],
                [
                    'name' => '@modelcontextprotocol/client 2.6.0 EdDSA',
                    'by' => '@modelcontextprotocol/client 2.6.0 EdDSA',
                    'now' => 1797918984,
                    'method' => 'POST',
                    'url' => 'https://api.example.com/mcp',
                    'token' => 'at-1.example.token',
                    'jkt' => 'KlX80rnSzkUUA_d-3Zs4Zwerz4dt1PMl2lkZ5YiQ1cI',
                    'proof' => 'eyJhbGciOiJFZERTQSIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6Ik9LUCIsImNydiI6IkVkMjU1MTkiLCJ4IjoicnBGcHllQ3QybFpHQUZyOEdLYWJKLUNBVmZpUEpMajNOdjd0OFhDNXZGcyJ9fQ.eyJqdGkiOiJkTmtJVTBrLTNFTEgzSHFyWUMtTVp3IiwiaHRtIjoiUE9TVCIsImh0dSI6Imh0dHBzOi8vYXBpLmV4YW1wbGUuY29tL21jcCIsImlhdCI6MTc5NzkxODk4NCwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2tsMCJ9.0feNVp-ltyzK5gijfgN9OoUCQd3Gnkz_2ksUP78g0XCm8HrB3Uxa8r4GkiTMzESz0xLkJA893i7OTJLupPEyDQ',
                    'result' => 'ok',
                ],
            ],
            'description' => 'DPoP proofs (RFC 9449). A checker with a window of 300 seconds, no nonce and a fresh replay guard gives result for each case: ok, or the error name of the challenge. jkt is cnf.jkt of the token, empty for a token without cnf. the key of publicKey signs the valid cases; a sender with it and the clock at now writes a header with typ and jwk, and the claims htm, htu, iat, jti, ath.',
            'publicKey' => TestKeys::jwk('ed'),
            'targets' => [
                [
                    'address' => 'https://api.example.com',
                    'htu' => 'https://api.example.com/',
                ],
                [
                    'address' => 'HTTPS://API.Example.com:443/a?b=1#c',
                    'htu' => 'https://api.example.com/a',
                ],
                [
                    'address' => 'http://localhost:80/a',
                    'htu' => 'http://localhost/a',
                ],
                [
                    'address' => 'http://localhost:8080/a/',
                    'htu' => 'http://localhost:8080/a/',
                ],
                [
                    'address' => 'https://api.example.com/a%2Fb/%7e%20x',
                    'htu' => 'https://api.example.com/a%2Fb/~%20x',
                ],
            ],
            'thumbprint' => TestKeys::thumbprint('ed'),
            'token' => 'at-1.example.token',
            'window' => 300,
        ];
    }

    private const string API = 'https://api.example.com/orders';

    #[DataProvider('vectorCases')]
    public function testDPoPVectors(string $name): void
    {
        foreach (self::dpop()['cases'] as $case) {
            if ($case['name'] !== $name) {
                continue;
            }
            $clock = self::at($case['now']);
            $request = new ServerRequest($case['method'], $case['url'], [
                'Authorization' => 'DPoP ' . $case['token'],
                'DPoP' => $case['proof'],
            ]);
            $jkt = $case['jkt'];

            self::assertSame($case['result'], self::outcome(self::checker($clock), $request, self::bound($jkt)));
        }
    }

    /** @return iterable<string, array{string}> */
    public static function vectorCases(): iterable
    {
        foreach (self::dpop()['cases'] as $case) {
            yield $case['name'] => [$case['name']];
        }
    }

    public function testDPoPSender(): void
    {
        $vectors = self::dpop();
        $sender = new ZitadelDPoPSender(DpopKeys::vector(), self::at(1_700_000_000));
        self::assertSame($vectors['thumbprint'], $sender->thumbprint);
        self::assertSame('EdDSA', $sender->algorithm);
        $token = new ZitadelAccessToken($vectors['token']);
        $request = new Request('POST', 'https://API.example.com:443/orders?page=1#x');

        $proven = $sender->prove($request, $token, 'n-1');

        self::assertSame('', $request->getHeaderLine('DPoP'));
        self::assertSame('DPoP ' . $vectors['token'], $proven->getHeaderLine('Authorization'));
        $signed = ZitadelJwt::parse($proven->getHeaderLine('DPoP'));
        $jwk = $signed->header['jwk'] ?? null;
        self::assertIsArray($jwk);
        self::assertSame(['typ', 'alg', 'jwk'], array_keys($signed->header));
        self::assertSame('dpop+jwt', $signed->header['typ']);
        self::assertSame(['kty', 'crv', 'x'], array_keys($jwk));
        self::assertSame(
            ['htm' => 'POST', 'htu' => 'https://api.example.com/orders', 'ath' => $vectors['ath'], 'nonce' => 'n-1'],
            ['htm' => $signed->claims->get('htm'), 'htu' => $signed->claims->get('htu'), 'ath' => $signed->claims->get('ath'), 'nonce' => $signed->claims->get('nonce')],
        );
        // A token request has no token, and each proof has its own ID.
        $again = $sender->prove($request, null);
        $next = ZitadelJwt::parse($again->getHeaderLine('DPoP'))->claims;
        self::assertSame('', $again->getHeaderLine('Authorization'));
        self::assertNull($next->get('ath'));
        self::assertNull($next->get('nonce'));
        self::assertNotSame($signed->claims->get('jti'), $next->get('jti'));
    }

    public function testDPoPTargets(): void
    {
        $sender = new ZitadelDPoPSender(DpopKeys::vector());
        foreach (self::dpop()['targets'] as $target) {
            $proven = $sender->prove(new Request('GET', $target['address']), null);

            self::assertSame($target['htu'], ZitadelJwt::parse($proven->getHeaderLine('DPoP'))->claims->get('htu'));
        }
    }

    #[TestWith(['https://api.test/x/%2E%2e/a/./b', 'https://api.test/a/b'], 'dot segments')]
    #[TestWith(['https://api.test/a/..', 'https://api.test/'], 'a final dot segment')]
    #[TestWith(['https://api.test/%zz', 'https://api.test/%zz'], 'a broken escape')]
    public function testATargetInItsOneForm(string $address, string $htu): void
    {
        self::assertSame($htu, Dpop::target($address));
    }

    public function testDPoPCheckerContract(): void
    {
        $sender = new ZitadelDPoPSender(DpopKeys::es256());
        $checker = self::checker(new ZitadelFixedClock(time()));

        self::assertSame('ok', self::outcome($checker, self::proven($sender), self::bound($sender->thumbprint)));
        self::assertNotSame('ok', self::outcome($checker, new ServerRequest('GET', self::API), self::bound($sender->thumbprint)));
    }

    public function testAProofWorksOnce(): void
    {
        $clock = self::at(1_700_000_000);
        // The client is ahead by the whole window, so the proof stays fresh for two windows.
        $ahead = new ZitadelDPoPSender(DpopKeys::es256(), self::at(1_700_000_300));
        $claims = self::bound($ahead->thumbprint);
        $checker = self::checker($clock);
        $request = self::proven($ahead);
        self::assertNotSame('ok', self::outcome($checker, $request->withMethod('PUT'), $claims));
        // A refused proof is not used up.
        self::assertSame('ok', self::outcome($checker, $request, $claims));

        foreach (['PT0S', 'PT10M'] as $later) {
            $clock->advance(new \DateInterval($later));
            try {
                $checker->check($request, $claims);
                self::fail('A proof passed twice.');
            } catch (ZitadelProofRepeatedException $e) {
                self::assertSame('invalid_dpop_proof', $e->serverError);
            }
        }
        $broken = self::createStub(ZitadelCacheInterface::class);
        $broken->method('addWithinLimit')->willThrowException(ZitadelStoreUnavailableException::because(new \RuntimeException()));
        $down = new ZitadelDPoPChecker(new ZitadelReplayGuard($broken), self::at(1_700_000_300));
        $this->expectException(ZitadelStoreUnavailableException::class);
        $down->check(self::proven($ahead), $claims);
    }

    public function testAUserHoldsALimitedNumberOfProofsRefusesTheNextProofOfThatUserAndClientOnly(): void
    {
        $sender = new ZitadelDPoPSender(DpopKeys::es256());
        $clock = new ZitadelFixedClock(time());
        $checker = new ZitadelDPoPChecker(self::replay($clock), $clock, maxProofsPerUser: 1);
        $alice = self::user($sender->thumbprint, 'alice', 'web');
        $used = self::proven($sender);
        $checker->check($used, $alice);

        try {
            $checker->check(self::proven($sender), $alice);
            self::fail('A proof over the limit passed.');
        } catch (ZitadelProofLimitReachedException $e) {
            self::assertSame(429, $e->errorCode->httpStatus());
        }
        self::assertSame('invalid_dpop_proof', self::outcome($checker, $used, $alice));
        self::assertSame('ok', self::outcome($checker, self::proven($sender), self::user($sender->thumbprint, 'bob', 'web')));
        self::assertSame('ok', self::outcome($checker, self::proven($sender), self::user($sender->thumbprint, 'alice', 'cli')));
    }

    public function testAUserHoldsALimitedNumberOfProofsCountsTokensWithoutASubjectAgainstTheirKey(): void
    {
        $sender = new ZitadelDPoPSender(DpopKeys::es256());
        $clock = new ZitadelFixedClock(time());
        $checker = new ZitadelDPoPChecker(self::replay($clock), $clock, maxProofsPerUser: 1);
        $checker->check(self::proven($sender), self::bound($sender->thumbprint));
        self::assertSame('ok', self::outcome($checker, self::proven($sender), self::user($sender->thumbprint, 'alice', 'web')));

        $this->expectException(ZitadelProofLimitReachedException::class);
        $checker->check(self::proven($sender), self::bound($sender->thumbprint));
    }

    public function testAUserHoldsALimitedNumberOfProofsKeepsASeparateLimitForEachIssuer(): void
    {
        $sender = new ZitadelDPoPSender(DpopKeys::es256());
        $clock = new ZitadelFixedClock(time());
        $checker = new ZitadelDPoPChecker(self::replay($clock), $clock, maxProofsPerUser: 1);
        $alice = self::user($sender->thumbprint, 'alice', 'web');
        $none = new ZitadelClaims(['cnf' => ['jkt' => $sender->thumbprint]]);
        foreach ([$alice, $none] as $claims) {
            $one = self::issued('https://a.example', $claims);
            self::assertSame('ok', self::outcome($checker, self::proven($sender), $one));
            self::assertNotSame('ok', self::outcome($checker, self::proven($sender), $one));
            self::assertSame('ok', self::outcome($checker, self::proven($sender), self::issued('https://b.example', $claims)));
        }
    }

    private static function issued(string $issuer, ZitadelClaims $claims): ZitadelClaims
    {
        return new ZitadelClaims(['iss' => $issuer] + $claims->all());
    }

    public function testAUserHoldsALimitedNumberOfProofsDoesNotCountARefusedProof(): void
    {
        $sender = new ZitadelDPoPSender(DpopKeys::es256());
        $clock = new ZitadelFixedClock(time());
        $checker = new ZitadelDPoPChecker(self::replay($clock), $clock, maxProofsPerUser: 1);
        $alice = self::user($sender->thumbprint, 'alice', 'web');

        self::assertNotSame('ok', self::outcome($checker, self::proven($sender)->withMethod('PUT'), $alice));
        self::assertSame('ok', self::outcome($checker, self::proven($sender), $alice));
    }

    public function testAUserHoldsALimitedNumberOfProofsStoresOnlyTheHashOfTheOwner(): void
    {
        $sender = new ZitadelDPoPSender(DpopKeys::es256());
        $owner = '';
        $cache = self::createStub(ZitadelCacheInterface::class);
        $cache->method('addWithinLimit')->willReturnCallback(
            static function (string $key, int $life, ZitadelQuota $quota) use (&$owner): ZitadelAddOutcome {
                $owner = $quota->owner;

                return ZitadelAddOutcome::Added;
            },
        );
        $checker = new ZitadelDPoPChecker(new ZitadelReplayGuard($cache), new ZitadelFixedClock(time()));
        $user = self::user($sender->thumbprint, "<a>&/é\u{2028}\x08\x01\"\\", '');
        $checker->check(self::proven($sender), self::issued('https://a.example/<é>&"', $user));

        $raw = "[\"sub\",\"https://a.example/<é>&\\\"\",\"<a>&/é\u{2028}\\b\\u0001\\\"\\\\\",\"\"]";
        self::assertSame('zitadel:replay:owner:' . rtrim(strtr(base64_encode(hash('sha256', $raw, true)), '+/', '-_'), '='), $owner);
    }

    public function testAUserHoldsALimitedNumberOfProofsFreesRoomWhenAProofExpires(): void
    {
        $clock = self::at(1_700_000_000);
        $sender = new ZitadelDPoPSender(DpopKeys::es256(), $clock);
        $checker = new ZitadelDPoPChecker(self::replay($clock), $clock, maxProofsPerUser: 1);
        $alice = self::user($sender->thumbprint, 'alice', 'web');
        $checker->check(self::proven($sender), $alice);
        $clock->advance(new \DateInterval('PT301S'));

        self::assertSame('ok', self::outcome($checker, self::proven($sender), $alice));
    }

    public function testAUserHoldsALimitedNumberOfProofsHolds5000ProofsByDefault(): void
    {
        $clock = self::at(1_700_000_000);

        self::assertSame(5000, self::checker($clock)->maxProofsPerUser);
        self::assertSame(7, new ZitadelDPoPChecker(self::replay($clock), $clock, maxProofsPerUser: 7)->maxProofsPerUser);
    }

    public function testDPoPNonce(): void
    {
        $clock = self::at(1_700_000_000);
        $sealer = new ZitadelSealer([new ZitadelSecret('0123456789abcdef0123456789abcdef')]);
        $sender = new ZitadelDPoPSender(DpopKeys::es256(), $clock);
        $claims = self::bound($sender->thumbprint);
        $checker = new ZitadelDPoPChecker(self::replay($clock), $clock, nonce: $sealer);
        $ask = static function (string $nonce) use ($checker, $sender, $claims): array {
            try {
                $headers = $checker->check(self::proven($sender, $nonce), $claims);

                return [$headers['DPoP-Nonce'] ?? '', 'ok'];
            } catch (ZitadelAuthException $e) {
                $previous = $e->getPrevious();
                self::assertInstanceOf(ProofHeaders::class, $previous);

                return [$previous->headers['DPoP-Nonce'] ?? '', $e->serverError];
            }
        };

        [$fresh, $name] = $ask('');
        self::assertSame('use_dpop_nonce', $name);
        self::assertNotSame('', $fresh);
        self::assertSame(['', 'ok'], $ask($fresh));
        self::assertSame('use_dpop_nonce', $ask('forged')[1]);
        // An old nonce still passes, and the answer brings the next one.
        $clock->advance(new \DateInterval('PT3M'));
        [$next, $name] = $ask($fresh);
        self::assertSame('ok', $name);
        self::assertNotSame('', $next);
        $clock->advance(new \DateInterval('PT3M'));
        [$next, $name] = $ask($fresh);
        self::assertSame('use_dpop_nonce', $name);
        self::assertNotSame('', $next);
    }

    public function testAProofNeedsOneTokenOfTheDPoPScheme(): void
    {
        $sender = new ZitadelDPoPSender(DpopKeys::es256());
        $claims = self::bound($sender->thumbprint);
        $checker = self::checker(new ZitadelFixedClock(time()));
        $request = self::proven($sender);
        $changed = [
            'two proofs' => $request->withAddedHeader('DPoP', $request->getHeaderLine('DPoP')),
            'bearer' => $request->withHeader('Authorization', 'Bearer at'),
            'no token' => $request->withoutHeader('Authorization'),
            'two tokens' => $request->withAddedHeader('Authorization', 'DPoP at'),
            'no host' => $request->withUri($request->getUri()->withHost(''), true),
        ];
        foreach ($changed as $name => $one) {
            self::assertNotSame('ok', self::outcome($checker, $one, $claims), $name);
        }
        self::assertNotSame('ok', self::outcome($checker, $request, new ZitadelClaims(['cnf' => 'x'])));
    }

    public function testDPoPConfiguration(): void
    {
        $clock = new ZitadelFixedClock(time());
        $replay = self::replay($clock);
        $refused = function (\Closure $job, string $name): void {
            try {
                $job();
                self::fail($name);
            } catch (ZitadelConfigInvalidException) {
                $this->addToAssertionCount(1);
            }
        };
        $refused(static fn() => new ZitadelDPoPChecker($replay, $clock, window: new \DateInterval('PT6M')), 'wide window');
        $refused(static fn() => new ZitadelDPoPChecker($replay, $clock, maxProofsPerUser: 0), 'a limit of no proofs');
        $refused(static fn() => new ZitadelDPoPChecker($replay, $clock, maxProofsPerUser: -1), 'a negative limit');
        $refused(static fn() => new ZitadelDPoPChecker($replay, $clock, window: new \DateInterval('PT0S')), 'no window');
        foreach ([['none'], ['HS256'], []] as $algorithms) {
            $refused(static fn() => new ZitadelDPoPChecker($replay, $clock, $algorithms), 'algorithms');
        }
        $checker = new ZitadelDPoPChecker($replay, $clock, ['ES256'], allowBearer: true);
        self::assertTrue($checker->allowsBearer());
        self::assertTrue($checker->bindsKey());
        self::assertSame(['ES256'], $checker->algorithms());
        // The key of the vectors signs with EdDSA.
        $sender = new ZitadelDPoPSender(DpopKeys::vector(), $clock);
        self::assertNotSame('ok', self::outcome($checker, self::proven($sender), self::bound($sender->thumbprint)));
        $refused(static fn() => new ZitadelDPoPSender(DpopKeys::ec('secp384r1', 'ES384')), 'ES384');
        $refused(static fn() => new ZitadelDPoPSender(DpopKeys::ec('secp384r1', 'ES256')), 'wrong curve');
    }

    /** `ok`, or the error name that a challenge would carry. */
    private static function outcome(ZitadelDPoPChecker $checker, ServerRequestInterface $request, ZitadelClaims $claims): ?string
    {
        try {
            $checker->check($request, $claims);

            return 'ok';
        } catch (ZitadelAuthException $e) {
            return $e->serverError;
        }
    }

    private static function at(int $time): ZitadelFixedClock
    {
        return new ZitadelFixedClock($time);
    }

    private static function replay(ZitadelFixedClock $clock): ZitadelReplayGuard
    {
        return new ZitadelReplayGuard(new ZitadelMemoryCache(clock: $clock));
    }

    private static function checker(ZitadelFixedClock $clock): ZitadelDPoPChecker
    {
        return new ZitadelDPoPChecker(self::replay($clock), $clock);
    }

    private static function bound(string $jkt): ZitadelClaims
    {
        return new ZitadelClaims($jkt === '' ? [] : ['cnf' => ['jkt' => $jkt]]);
    }

    private static function user(string $jkt, string $subject, string $client): ZitadelClaims
    {
        return new ZitadelClaims(['cnf' => ['jkt' => $jkt], 'sub' => $subject, 'client_id' => $client]);
    }

    /** A request with a fresh proof. */
    private static function proven(ZitadelDPoPSender $sender, ?string $nonce = null): ServerRequestInterface
    {
        $proven = $sender->prove(new ServerRequest('GET', self::API), new ZitadelAccessToken('at'), $nonce);
        self::assertInstanceOf(ServerRequestInterface::class, $proven);

        return $proven;
    }
}
