<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Spec;

use Psr\Http\Message\ServerRequestInterface;
use Symfony\Component\Clock\NativeClock;
use Zitadel\Auth\Identifier\ZitadelKeyId;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Jose\ZitadelPemSigner;
use Zitadel\Auth\Proof\ZitadelHttpSignatureChecker;
use Zitadel\Auth\Proof\ZitadelProofCheckerInterface;
use Zitadel\Auth\Proof\ZitadelReplayGuard;

/** The signature check of an application, built with the replay guard of the bundle. */
final readonly class SpecSignatures implements ZitadelProofCheckerInterface
{
    private ZitadelHttpSignatureChecker $checker;

    public function __construct(ZitadelReplayGuard $guard)
    {
        $this->checker = new ZitadelHttpSignatureChecker([self::signer()->publicKey()], new NativeClock(), $guard);
    }

    /** The signer of the client, with one key for the process. */
    public static function signer(): ZitadelPemSigner
    {
        static $signer = null;
        if (!$signer instanceof ZitadelPemSigner) {
            $key = openssl_pkey_new(['private_key_type' => OPENSSL_KEYTYPE_RSA, 'private_key_bits' => 2048]);
            if ($key === false || !openssl_pkey_export($key, $pem) || !is_string($pem)) {
                throw new \RuntimeException('No key could be made.');
            }
            $signer = ZitadelPemSigner::fromPem($pem, 'RS256', new ZitadelKeyId('agent'));
        }

        return $signer;
    }

    #[\Override]
    public function bindsKey(): bool
    {
        return $this->checker->bindsKey();
    }

    #[\Override]
    public function check(ServerRequestInterface $request, ZitadelClaims $claims): array
    {
        return $this->checker->check($request, $claims);
    }
}
