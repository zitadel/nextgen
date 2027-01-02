<?php

declare(strict_types=1);

namespace Zitadel\Auth\Config;

use Zitadel\Auth\Failure\ZitadelConfigInvalidException;

/**
 * What goes on the login page of the hosted mode.
 */
final readonly class ZitadelSignInOptions
{
    private const array PURPOSES = ['login', 'register', 'recovery', 'profiling', 'reauth', 'link_account'];

    /**
     * @param string|null $accountName prefills the account
     * @param string|null $flowPurpose one of login, register, recovery, profiling, reauth and link_account
     * @param string|null $teamId signs in to this team
     * @throws ZitadelConfigInvalidException when a value is not accepted
     */
    public function __construct(
        public ?string $accountName = null,
        public ?string $flowPurpose = null,
        public ?string $teamId = null,
    ) {
        if ($flowPurpose !== null && $flowPurpose !== '' && !in_array($flowPurpose, self::PURPOSES, true)) {
            throw new ZitadelConfigInvalidException('flowPurpose', 'is not a purpose of a flow');
        }
        self::plain('accountName', $accountName, 254);
        self::plain('teamId', $teamId, 128);
    }

    private static function plain(string $name, ?string $value, int $limit): void
    {
        // At most `limit` characters, none of them a control or a bidirectional control.
        $pattern = '/^[^\\p{Cc}\\x{061C}\\x{200E}\\x{200F}\\x{202A}-\\x{202E}\\x{2066}-\\x{2069}]{0,' . $limit . '}$/uD';
        if ($value !== null && preg_match($pattern, $value) !== 1) {
            throw new ZitadelConfigInvalidException($name, 'is too long or holds a control character');
        }
    }
}
