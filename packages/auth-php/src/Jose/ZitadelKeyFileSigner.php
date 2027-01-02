<?php

declare(strict_types=1);

namespace Zitadel\Auth\Jose;

use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelKeyId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Internal\Json;

/**
 * Signs with the key file of a ZITADEL service account.
 */
final readonly class ZitadelKeyFileSigner implements ZitadelSignerInterface
{
    public ZitadelUserId $userId;

    private ZitadelPemSigner $signer;

    /**
     * @throws ZitadelConfigInvalidException when the file is not a service account key
     */
    public function __construct(ZitadelSecret $keyFile)
    {
        $data = Json::object($keyFile->reveal()) ?? [];
        $key = $data['key'] ?? null;
        $keyId = $data['keyId'] ?? null;
        // An application key has no user, so its client ID is the subject.
        $userId = $data['userId'] ?? $data['clientId'] ?? null;
        if (
            !is_string($key) || $key === '' || !is_string($keyId) || $keyId === ''
            || !is_string($userId) || $userId === ''
        ) {
            throw new ZitadelConfigInvalidException('keyFile', 'is not a service account key');
        }
        $this->userId = new ZitadelUserId($userId);
        $this->signer = new ZitadelPemSigner(new ZitadelSecret($key), 'RS256', new ZitadelKeyId($keyId));
    }

    public static function open(string $path): self
    {
        $content = is_file($path) ? file_get_contents($path) : false;
        if ($content === false || $content === '') {
            throw new ZitadelConfigInvalidException('keyFile', 'cannot be read from the file');
        }

        return new self(new ZitadelSecret($content));
    }

    /** The user of the key, the `iss` and `sub` of its assertions. */
    public function subject(): string
    {
        return $this->userId->value;
    }

    #[\Override]
    public function sign(string $data): string
    {
        return $this->signer->sign($data);
    }

    #[\Override]
    public function publicKey(): ZitadelPublicKey
    {
        return $this->signer->publicKey();
    }
}
