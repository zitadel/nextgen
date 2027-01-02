<?php

declare(strict_types=1);

namespace Zitadel\Auth\Jose;

use Zitadel\Auth\Failure\ZitadelTokenInvalidException;

/**
 * Opens an encrypted webhook body from ZITADEL (RFC 7516). The private key can stay in an external
 * key service.
 */
interface ZitadelDecrypterInterface
{
    /**
     * @return string the content of the compact JWE
     * @throws ZitadelTokenInvalidException when the token cannot be opened
     */
    public function decrypt(#[\SensitiveParameter] string $token): string;
}
