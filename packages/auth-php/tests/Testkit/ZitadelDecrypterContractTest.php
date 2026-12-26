<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use Zitadel\Auth\Jose\ZitadelDecrypterInterface;
use Zitadel\Auth\Jose\ZitadelPemDecrypter;
use Zitadel\Auth\Testkit\ZitadelDecrypterContract;

final class ZitadelDecrypterContractTest extends ZitadelDecrypterContract
{
    #[\Override]
    protected function createDecrypter(): ZitadelDecrypterInterface
    {
        return ZitadelPemDecrypter::fromPem($this->vectors()['pem']);
    }

    #[\Override]
    protected function token(): string
    {
        return $this->vectors()['token'];
    }

    #[\Override]
    protected function plaintext(): string
    {
        return 'hello';
    }

    /** @return array{pem: string, token: string} */
    private function vectors(): array
    {
        $file = json_decode((string) file_get_contents(__DIR__ . '/../../../auth-testdata/vectors/jwe.json'), true, flags: JSON_THROW_ON_ERROR);
        \assert(is_array($file) && is_array($file['cases']) && is_array($file['cases'][0]));
        $pem = $file['privateKeyPem'];
        $token = $file['cases'][0]['token'];
        \assert(is_string($pem) && is_string($token));

        return ['pem' => $pem, 'token' => $token];
    }
}
