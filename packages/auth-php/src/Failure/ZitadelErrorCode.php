<?php

declare(strict_types=1);

namespace Zitadel\Auth\Failure;

/**
 * The closed list of error codes. The values are equal in every Zitadel auth library.
 */
enum ZitadelErrorCode: string
{
    case AssuranceRequired = 'assurance_required';
    case CallbackInvalid = 'callback_invalid';
    case ConfigInvalid = 'config_invalid';
    case CredentialFailed = 'credential_failed';
    case IssuerMismatch = 'issuer_mismatch';
    case IssuerNotAllowed = 'issuer_not_allowed';
    case LoginRefused = 'login_refused';
    case LoginRequired = 'login_required';
    case PermissionMissing = 'permission_missing';
    case ProofInvalid = 'proof_invalid';
    case ProofLimitReached = 'proof_limit_reached';
    case ProofRepeated = 'proof_repeated';
    case RenewalRefused = 'renewal_refused';
    case ServerRefused = 'server_refused';
    case ServerUnavailable = 'server_unavailable';
    case SessionTooLarge = 'session_too_large';
    case StoreUnavailable = 'store_unavailable';
    case TokenExpired = 'token_expired';
    case TokenInvalid = 'token_invalid';
    case TryAgain = 'try_again';
    case WebhookInvalid = 'webhook_invalid';

    /** The HTTP status of a response that reports the code. */
    public function httpStatus(): int
    {
        return match ($this) {
            self::CallbackInvalid, self::IssuerMismatch => 400,
            self::AssuranceRequired, self::LoginRequired, self::ProofInvalid, self::ProofRepeated,
            self::TokenExpired, self::TokenInvalid, self::WebhookInvalid => 401,
            self::LoginRefused, self::PermissionMissing => 403,
            self::ProofLimitReached => 429,
            self::ServerRefused => 502,
            self::CredentialFailed, self::ServerUnavailable, self::StoreUnavailable, self::TryAgain => 503,
            default => 500,
        };
    }
}
