<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Proof;

use Nyholm\Psr7\Request;
use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelProofRepeatedException;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
use Zitadel\Auth\Internal\ProofHeaders;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Jose\ZitadelJwt;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Proof\ZitadelDPoPChecker;
use Zitadel\Auth\Proof\ZitadelDPoPSender;
use Zitadel\Auth\Proof\ZitadelReplayGuard;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Tests\DpopKeys;

final class DpopTest extends TestCase
{
    private const array DPOP = [
        'ath' => 'SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0',
        'cases' => [
            [
                'name' => 'a valid proof',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg',
                'result' => 'ok',
            ],
            [
                'name' => 'an ES256 proof',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders',
                'token' => 'at-1.example.token',
                'jkt' => 'm-TMNIgoJKPdmD_emc8_MI0w6-XG02GMSLu193zVNLE',
                'proof' => 'eyJhbGciOiJFUzI1NiIsImp3ayI6eyJrdHkiOiJFQyIsImNydiI6IlAtMjU2IiwieCI6IkRWMWpNck12T0wySHktQ3lnWWJRMjlXTmFYVDVRSkZZVWVKYTVwZEJiZ0UiLCJ5IjoiWDg1dmZJWVFua2xuWmNTUGE4d0RGMFdaSWJLcW5UQTk2T1RIUm5FNTYySSJ9LCJ0eXAiOiJkcG9wK2p3dCJ9.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.A67jmgURU2Xqgt-14tyGt7OwJmOm5t8iZ2NDmUqj-75cRTavnxnRl8O6luuKWW4eoSHCZrLKUsVSpDRRvTKM1g',
                'result' => 'ok',
            ],
            [
                'name' => 'iat at the start of the window',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNjk5OTk5NzAwLCJqdGkiOiJpZC0xIn0.-x4Z8_72jFjooxUTM7-V87VUjA9QzfsV7q6zPQjhB25r6B40QWjhD-NgSRl7NxCyMbJmfF3-_jZQYXaRPlXNBQ',
                'result' => 'ok',
            ],
            [
                'name' => 'iat at the end of the window',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMzAwLCJqdGkiOiJpZC0xIn0.DIUxJ-y80UNom0Hy87avEziWCGkg2cJSD9j73x5HEFoL2WZRy_NCTXYv5cs2U72zeq7OXXCQrdTeLUtPztSXAg',
                'result' => 'ok',
            ],
            [
                'name' => 'iat too old',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNjk5OTk5Njk5LCJqdGkiOiJpZC0xIn0.FtyecDcJ4pzTXuGtudKDXZZXzZ7lXbxNE5OVVzfHDmMmX1MMhZMGMnUcDdZ5cqiFCRC__R5NzHnKHPI0ruLkBQ',
                'result' => 'invalid_dpop_proof',
            ],
            [
                'name' => 'iat too far ahead',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMzAxLCJqdGkiOiJpZC0xIn0.gs0D6ghvmzm2NV23JT8d7wBv5qCcpSivZ_MtQVN7wJOabXuVYUzlTrT_S7I7JxDz57WHsFo-8N8imwB-eJ_YBQ',
                'result' => 'invalid_dpop_proof',
            ],
            [
                'name' => 'no iat',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwianRpIjoiaWQtMSJ9.5I0-uvvILCEnjQCIFFJkP1sK_qyw7hSkR5N-Vh7okyPUI--2hTykgos-cExwFSHPIbq24PBFiIxd23ApldNUDA',
                'result' => 'invalid_dpop_proof',
            ],
            [
                'name' => 'iat is text',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoiMTcwMDAwMDAwMCIsImp0aSI6ImlkLTEifQ.npFd5P5DM2ZSnaC9dWQxf-zF6acDbmL-0A0uD3ckDzzUjeKbIgJK60H1Fs2ThmwBipv95E8FqdGCIvfzgpCMBQ',
                'result' => 'invalid_dpop_proof',
            ],
            [
                'name' => 'no jti',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwfQ._CrZ2QVOhziK0ZXoAlN_DOsHYiP9B4uDbYr_PF_HANwBeKJVO7l6TeBDnd9uz6mCY7qavPprvDoJWzNIQN77Bg',
                'result' => 'invalid_dpop_proof',
            ],
            [
                'name' => 'another method',
                'now' => 1700000000,
                'method' => 'DELETE',
                'url' => 'https://api.example.com/orders',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg',
                'result' => 'invalid_dpop_proof',
            ],
            [
                'name' => 'htm in lower case',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiZ2V0IiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0._Dj_AdJE7tqcPj209HgVvG563pBzjrOehloKqkDDE5W-KaQrhCymhcFNiWjbMkhOY-RYjGinQqPdZ859ijZECQ',
                'result' => 'invalid_dpop_proof',
            ],
            [
                'name' => 'another path',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/other',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg',
                'result' => 'invalid_dpop_proof',
            ],
            [
                'name' => 'another host',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9ldmlsLmV4YW1wbGUuY29tL29yZGVycyIsImlhdCI6MTcwMDAwMDAwMCwianRpIjoiaWQtMSJ9.ZC7B7UwHhomY6tM8hqjvwrRpbuu5X4Yn47zliI1qGeADMXuIgafEBb3uZQ6VaOUjT4R6IpkzihgJ64p1QBIwBw',
                'result' => 'invalid_dpop_proof',
            ],
            [
                'name' => 'another scheme',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cDovL2FwaS5leGFtcGxlLmNvbS9vcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ.vpSG4yunb4HRYNybJfayZZPI0GyLRDmqC7v3tiwQsUI50sBgWBNH_SRIUWMpGQEkeYO8aRHed_7eMdZEDBz6AQ',
                'result' => 'invalid_dpop_proof',
            ],
            [
                'name' => 'htu with user info',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hQGFwaS5leGFtcGxlLmNvbS9vcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ.MyA1auvJqx1kraJnKhdFiTbVrU5A3R6K-0SsNMFeil8RSpvtOslATy6h0_b2LjHHsCVnZSj79PMC-dB9cbnRDg',
                'result' => 'invalid_dpop_proof',
            ],
            [
                'name' => 'htu with query, fragment, default port and capitals',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiSFRUUFM6Ly9BUEkuZXhhbXBsZS5jb206NDQzL29yZGVycz94PTEjeSIsImlhdCI6MTcwMDAwMDAwMCwianRpIjoiaWQtMSJ9.cLoEwAX3qAwYCxReEL6WcYDin_xDzIkLtfCTZDLrQxOczLzaaOxbBIXMCmVaG7jPR7i5WJG6Xx08iBXUe-P3Dw',
                'result' => 'ok',
            ],
            [
                'name' => 'the query of the request is ignored',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders?page=2',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg',
                'result' => 'ok',
            ],
            [
                'name' => 'an escaped slash is not a slash',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/a/b',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vYSUyRmIiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ._iGxbjBnwnQzGe6sm0EkeyqlCpm2moVTcHKxG9uJD8nuhqQpCYpCgy1BYwqNrDO3k3_jEJzZiamare0oCrvYBg',
                'result' => 'invalid_dpop_proof',
            ],
            [
                'name' => 'an unreserved character can be escaped',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vJTZGcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ.QirmRoC8GElUOsXTABgzWk-b5qM3f5nO2b9eXwMznR4hrMJrqlfUsq9JKzvBIDHTdc9R3HLWPVFGBndDiqzgBA',
                'result' => 'ok',
            ],
            [
                'name' => 'no ath',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJodG0iOiJHRVQiLCJodHUiOiJodHRwczovL2FwaS5leGFtcGxlLmNvbS9vcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ.AUj3A8H4aedtkr97ri5B4OsRZX_3lm5ZxfgCvAbAdFDU4URvPpuVAcjmjwMbXbZ9jQ1bkyrbNA0rYLsJzaEyBg',
                'result' => 'invalid_dpop_proof',
            ],
            [
                'name' => 'the ath of another token',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiIyU21LRU5Hd2MxZzMzRXZZWGF4a0d3ODg3eWVrZmwxVHBVOHZQMXN2el9vIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.FU1aNP6vR1ia0Y8avBTxFkLLNa9s85q2YfCU5vjzdLVPCXxisY7reqkzEhEvT5vX82OAg5fCOC5HaPo854cYBw',
                'result' => 'invalid_dpop_proof',
            ],
            [
                'name' => 'another token with this proof',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders',
                'token' => 'stolen',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg',
                'result' => 'invalid_dpop_proof',
            ],
            [
                'name' => 'a key that the token is not bound to',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6IlBXSkZ6VElBOTBlRlB2WGRXaVZOUlYwMkkwMnU3aUxCcjhiVUNNYUQ3dTgifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.akEBURLfBUKhbgCfGoso_90ee9oV1nrQnQbnVC6VOmnZA91UQozMrOB5BEJys9tZFbngEtWgzVqdUlwSYYGTCw',
                'result' => 'invalid_token',
            ],
            [
                'name' => 'a token that is bound to no key',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders',
                'token' => 'at-1.example.token',
                'jkt' => '',
                'proof' => 'eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg',
                'result' => 'invalid_token',
            ],
            [
                'name' => 'signed by another key than the jwk',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.Ywpk2OwVZc3lauTS9z4ksj9tOL846QRanRJMj-Yc_B9uRf3AB6Zp08Vfk0OWHubQrj6MRdzNOAnaFYDnPG_zCw',
                'result' => 'invalid_dpop_proof',
            ],
            [
                'name' => 'typ JWT',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiSldUIn0.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.drfcdcLBV1bnpK72JxheIScl8XQADqbeElkjNzQivn7k8D6jKRtk1HYygIYPCaUAdIIJB_Vzy20W3qgSmZRJBQ',
                'result' => 'invalid_dpop_proof',
            ],
            [
                'name' => 'no typ',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifX0.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.iGok-XjgIiDl9Xqxa8swLmMVJrUNZD1tEJKklFuV2vO-4tKT8EI7e8EyQfNbYpqyCExDxNOB74KJq630WJ6CDw',
                'result' => 'invalid_dpop_proof',
            ],
            [
                'name' => 'no jwk',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJFZERTQSIsInR5cCI6ImRwb3Arand0In0.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.hccYNd4wvs7Tsrkutpjt_QoSY4OkAJE28on3cSzMmf_M1kEoTriG1-jIFsTFLZwJQy6qF30sWA8LXbAGOo_VCw',
                'result' => 'invalid_dpop_proof',
            ],
            [
                'name' => 'a jwk with the private key',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQiLCJkIjoiUWpNZ2JqeGhlVXByb3BJX0F6M3MzUHlwVTFQOVd3cjhWOEZqYUdyQzBFSSJ9LCJ0eXAiOiJkcG9wK2p3dCJ9.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.NBJVS-Tljloj6d4wHlg8JZMtVe4X3F09nkmjLX1szKaTVJ2lmuxGKiTTBAIKt73m7MdLBnrQiv6WwXMcV-H7DQ',
                'result' => 'invalid_dpop_proof',
            ],
            [
                'name' => 'a critical header',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJFZERTQSIsImNyaXQiOlsiZXhwIl0sImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.Dh9PZnXADTTxP_Ds08Ggxgf2s0OejqtzN1y6l8BxRB-zVgJGixbwumGu6s5egcG65kYBosHUbYil8tskgSEVAA',
                'result' => 'invalid_dpop_proof',
            ],
            [
                'name' => 'alg none',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJub25lIiwidHlwIjoiZHBvcCtqd3QiLCJqd2siOnsia3R5IjoiT0tQIiwiY3J2IjoiRWQyNTUxOSIsIngiOiJuUUY0Z24zV0R3ajNzRDhnX3NrRG4yWEh4RUI3WldTaWx1MmlERkJGdVk0In19.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.',
                'result' => 'invalid_dpop_proof',
            ],
            [
                'name' => 'alg HS256',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJIUzI1NiIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6Im9jdCIsImsiOiJjMlZqY21WMCJ9fQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.c2ln',
                'result' => 'invalid_dpop_proof',
            ],
            [
                'name' => 'not a JWT',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'abc',
                'result' => 'invalid_dpop_proof',
            ],
            [
                'name' => 'too long',
                'now' => 1700000000,
                'method' => 'GET',
                'url' => 'https://api.example.com/orders',
                'token' => 'at-1.example.token',
                'jkt' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
                'proof' => 'eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYSJ9.LjPIymTh9P3EN8PNsT_7IGRLqKh29Y_WFH0b2NGa1pyHHqFrv4iMNCRzE2uIhbiC5U9fKOeVJmpaCAtR9YfoAw',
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
        'description' => 'DPoP proofs (RFC 9449). A checker with a window of 300 seconds, no nonce and a fresh replay guard gives result for each case: ok, or the error name of the challenge. jkt is cnf.jkt of the token, empty for a token without cnf. privateKey signs the valid cases; a sender with it and the clock at now writes a header with typ and jwk, and the claims htm, htu, iat, jti, ath.',
        'privateKey' => [
            'kty' => 'OKP',
            'crv' => 'Ed25519',
            'x' => 'nQF4gn3WDwj3sD8g_skDn2XHxEB7ZWSilu2iDFBFuY4',
            'd' => 'QjMgbjxheUpropI_Az3s3PypU1P9Wwr8V8FjaGrC0EI',
        ],
        'publicKey' => [
            'kty' => 'OKP',
            'crv' => 'Ed25519',
            'x' => 'nQF4gn3WDwj3sD8g_skDn2XHxEB7ZWSilu2iDFBFuY4',
        ],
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
        'thumbprint' => 'DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU',
        'token' => 'at-1.example.token',
        'window' => 300,
    ];

    private const string API = 'https://api.example.com/orders';

    #[DataProvider('vectorCases')]
    public function testDPoPVectors(string $name): void
    {
        foreach (self::DPOP['cases'] as $case) {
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
        foreach (self::DPOP['cases'] as $case) {
            yield $case['name'] => [$case['name']];
        }
    }

    public function testDPoPSender(): void
    {
        $vectors = self::DPOP;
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
        foreach (self::DPOP['targets'] as $target) {
            $proven = $sender->prove(new Request('GET', $target['address']), null);

            self::assertSame($target['htu'], ZitadelJwt::parse($proven->getHeaderLine('DPoP'))->claims->get('htu'));
        }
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
        $broken->method('addIfAbsent')->willThrowException(ZitadelStoreUnavailableException::because(new \RuntimeException()));
        $down = new ZitadelDPoPChecker(new ZitadelReplayGuard($broken), self::at(1_700_000_300));
        $this->expectException(ZitadelStoreUnavailableException::class);
        $down->check(self::proven($ahead), $claims);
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

    /** A request with a fresh proof. */
    private static function proven(ZitadelDPoPSender $sender, ?string $nonce = null): ServerRequestInterface
    {
        $proven = $sender->prove(new ServerRequest('GET', self::API), new ZitadelAccessToken('at'), $nonce);
        self::assertInstanceOf(ServerRequestInterface::class, $proven);

        return $proven;
    }
}
