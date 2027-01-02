<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Credential;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\Attributes\TestWith;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;

final class SealerTest extends TestCase
{
    private const array COOKIE = [
        'cases' => [
            [
                'plaintext' => '{"sub":"ada"}',
                'purpose' => 'session',
                'sealed' => 'AUxfJC7N6y0tYWgcSb3-CcspwFhbIwjiGeFetuN_5oAxc0kdjppI1R66',
            ],
            [
                'plaintext' => '',
                'purpose' => 'attempt',
                'sealed' => 'AWZaYLthVHMP27S74jkmp2JMc15BfIuhVG2GCFo',
            ],
        ],
        'secret' => '0123456789abcdef0123456789abcdef',
        'names' => [
            'session' => '__Host-zitadel-session',
            'chunk' => '__Host-zitadel-session.{1..9}',
            'attempt' => '__Host-zitadel-attempt',
            'logout' => '__Host-zitadel-logout',
        ],
        'chunkSize' => 4000,
        'maxChunks' => 9,
        'loopbackDropsPrefix' => true,
        'purposes' => [
            'session',
            'session-id',
            'attempt',
            'logout',
            'renewal',
            'service-token',
            'mcp-question',
            'mcp-client',
            'dpop-nonce',
        ],
        'payloads' => [
            [
                'name' => 'session',
                'purpose' => 'session',
                'now' => 1700000000,
                'sealed' => 'AYnhwmiAynDDpC3TNcsLVpq0RgtqWdrZGPNhlOTGM4OCbvrJ_I57qF6WuitYL4DEm_0jUXjWUANpkWC41R7fbQH1CwDXyxgdM77USQxfE4C08ZM1Y1SwDhGTi2NDdizXScfFNlVtUXsBVf20dlvjdMa9RrswJeRgU0hlC-iI5vatDcjGvwRrLoeUVi2DU3SrjT5Nf0px34dngMOQcNHzsyyvWc94BRBLJV5D85V4TYRH50npnQM7jbIlYyyQEihoF_AnmnjUNzzFcVMyIwy1UKMcE1HcpIUMmNo8U2AXaPLnFiswUE_BRjuYDAkJYoAcu5nykWXtDBCPR5wMK8LFC80mWVwWPkRcVdGW-PDSySguDHrYhcxUq59fsJuFMS5tsVHAyFYGykKhWt-xEKSUBlc8kd-d8cvlNj40r0UCXt1e1xfUwbGiajCrj0dslIr3FY8gok7KZx5XwfUx84pRugvUe1h6lGm_Gic8h18iEq6YZMb7euHJn3Qe0O_GljlECo6C6Xsj1LKb_3uNloGBmqx733IU9T3Mo0gLfoDWx_gSlconfseiiycOluhvTp76gLWsVn5u5Q6zNm0g50YRM-r1_xR-AmwK1u3lB1xNlIfV',
                'json' => [
                    'id' => 's1',
                    'user_id' => 'ada',
                    'server_session_id' => 'z1',
                    'team' => 'acme',
                    'auth_time' => 1700000000,
                    'acr' => 'mfa',
                    'amr' => [
                        'pwd',
                        'mfa',
                    ],
                    'claims' => [
                        'sub' => 'ada',
                    ],
                    'tokens' => [
                        'access_token' => 'access-1',
                        'expires_at' => 1700003600,
                        'refresh_token' => 'refresh-1',
                        'id_token' => 'id-1',
                    ],
                    'resources' => [
                        'https://api.example.com' => [
                            'access_token' => 'access-1',
                            'expires_at' => 1700003600,
                            'refresh_token' => 'refresh-1',
                            'id_token' => 'id-1',
                        ],
                    ],
                    'created_at' => 1700000000,
                    'last_used' => 1700000000,
                ],
            ],
            [
                'name' => 'login attempts',
                'purpose' => 'attempt',
                'now' => 1700000000,
                'sealed' => 'ATP4Vf3MobtzuxuSgz8KgEaUItiCIr8heDT2QtC-oSMqt1P_jFy5H_CQ3MPkUqcSq3AeGwYW_ZsDIUOrcpHwq6FFw4EaiDN2Xlu6kMFKU8wdaHti32TWxKfZce96n9_tH4rUrhwSOJS0Nfkl8ABODUzfeuBbUtEcQ6I7Un9qiS0ReiAPd6Gfq_W_nJr2K_XGMwu0sxDUPI0x-6-bOTpkIuQLYTQD1I-vQyrlP0iCyrDrW_VY7oRdU2XblKhIpp40seWWUauJcC5rihyl4hPr_dlB-8DYJzhbuxGWP1MPrFr1q49JUYu_lFtMgej9mVyi0RoN6ZtEM3iojsZX',
                'json' => [
                    [
                        'state' => 'state-1',
                        'nonce' => 'nonce-1',
                        'verifier' => 'verifier-1',
                        'return_to' => '/home',
                        'scopes' => [
                            'openid',
                            'offline_access',
                        ],
                        'created_at' => 1700000000,
                        'team' => 'acme',
                        'assurance' => [
                            'mfa' => true,
                            'maxAgeSeconds' => 300,
                            'acrValues' => [
                                'mfa',
                            ],
                        ],
                    ],
                ],
            ],
        ],
    ];

    #[DataProvider('sealed')]
    public function testSealerRotationAndPurpose(string $case): void
    {
        $old = new ZitadelSecret(str_repeat('a', 32));
        $new = new ZitadelSecret(str_repeat('b', 32));
        $sealed = new ZitadelSealer([$old])->seal('session', 'data');
        $rotated = new ZitadelSealer([$new, $old]);
        $middle = intdiv(strlen($sealed), 2);
        $tampered = substr_replace($sealed, $sealed[$middle] === 'A' ? 'B' : 'A', $middle, 1);
        if ($case === 'opens what it sealed, also after a new first secret') {
            self::assertSame('data', $rotated->open('session', $sealed));

            return;
        }
        if ($case === 'each seal differs') {
            self::assertNotSame($sealed, new ZitadelSealer([$old])->seal('session', 'data'));

            return;
        }
        [$sealer, $purpose, $value] = match ($case) {
            'another purpose' => [$rotated, 'attempt', $sealed],
            'a dropped secret' => [new ZitadelSealer([$new]), 'session', $sealed],
            'a changed middle' => [$rotated, 'session', $tampered],
            'a changed end' => [$rotated, 'session', substr($sealed, 0, -2) . 'xx'],
            'an empty value' => [$rotated, 'session', ''],
            'not base64' => [$rotated, 'session', '!!'],
            'too short' => [$rotated, 'session', 'AQ'],
            default => self::fail('No such case: ' . $case),
        };

        $this->expectException(ZitadelTokenInvalidException::class);
        $sealer->open($purpose, $value);
    }

    /** @return iterable<string, array{string}> */
    public static function sealed(): iterable
    {
        foreach (['opens what it sealed, also after a new first secret', 'each seal differs', 'another purpose', 'a dropped secret', 'a changed middle', 'a changed end', 'an empty value', 'not base64', 'too short'] as $case) {
            yield $case => [$case];
        }
    }

    /** @param list<string> $secrets */
    #[TestWith([[]], 'refuses the secrets none')]
    #[TestWith([['short']], 'refuses the secrets a short one')]
    public function testSealerNeedsLongSecrets(array $secrets): void
    {
        try {
            new ZitadelSealer(array_map(static fn(string $secret): ZitadelSecret => new ZitadelSecret($secret), $secrets));
            self::fail('The secrets were accepted.');
        } catch (ZitadelConfigInvalidException $error) {
            self::assertSame('secrets', $error->field);
        }
    }

    public function testRefusesAChangeAnotherPurposeAnotherSecretAndJunk(): void
    {
        $sealer = new ZitadelSealer([new ZitadelSecret(str_repeat('a', 32))]);
        $value = $sealer->seal('session', 'text');
        $changed = substr($value, 0, -2) . (str_ends_with($value, 'AA') ? 'BB' : 'AA');
        $others = [
            [$sealer, 'session', $changed],
            [$sealer, 'attempt', $value],
            [new ZitadelSealer([new ZitadelSecret(str_repeat('c', 32))]), 'session', $value],
            [$sealer, 'session', '%%'],
        ];
        foreach ($others as [$candidate, $purpose, $sealed]) {
            try {
                $candidate->open($purpose, $sealed);
                self::fail('A refused value was opened.');
            } catch (ZitadelTokenInvalidException) {
                $this->addToAssertionCount(1);
            }
        }
    }

    #[DataProvider('cookies')]
    public function testOpenSharedVectors(string $secret, string $purpose, string $sealed, mixed $plaintext): void
    {
        self::assertSame($plaintext, new ZitadelSealer([new ZitadelSecret($secret)])->open($purpose, $sealed));
    }

    /** @return iterable<string, array{string, string, string, mixed}> */
    public static function cookies(): iterable
    {
        foreach (self::COOKIE['cases'] as $name => $case) {
            yield 'opens the value sealed for ' . $case['purpose'] => [self::COOKIE['secret'], $case['purpose'], $case['sealed'], $case['plaintext']];
        }
    }
}
