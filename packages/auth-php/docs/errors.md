# Errors

Every exception of the library implements `ZitadelAuthExceptionInterface` and extends `ZitadelAuthException`. It has `errorCode` and `temporary`, the cause in `getPrevious()`, and, when known, `standard`, `serverError` and `serverDescription`. The message never holds a token, and `serverDescription` can repeat input, so never log it.

| Code | Class | Temporary |
| --- | --- | --- |
| `assurance_required` | `ZitadelAssuranceRequiredException` | No |
| `callback_invalid` | `ZitadelCallbackInvalidException` | No |
| `config_invalid` | `ZitadelConfigInvalidException` (with `field`) | No |
| `credential_failed` | `ZitadelCredentialFailedException` | Yes |
| `issuer_mismatch` | `ZitadelIssuerMismatchException` | No |
| `issuer_not_allowed` | `ZitadelIssuerNotAllowedException` | No |
| `login_refused` | `ZitadelLoginRefusedException` | No |
| `login_required` | `ZitadelLoginRequiredException` (with `loginUrl`) | No |
| `permission_missing` | `ZitadelPermissionMissingException` | No |
| `proof_invalid` | `ZitadelProofInvalidException` | No |
| `proof_limit_reached` | `ZitadelProofLimitReachedException` | Yes |
| `proof_repeated` | `ZitadelProofRepeatedException` | No |
| `renewal_refused` | `ZitadelRenewalRefusedException` | No |
| `server_refused` | `ZitadelServerRefusedException` | No |
| `server_unavailable` | `ZitadelServerUnavailableException` | Yes |
| `session_too_large` | `ZitadelSessionTooLargeException` | No |
| `store_unavailable` | `ZitadelStoreUnavailableException` | Yes |
| `token_expired` | `ZitadelTokenExpiredException` | No |
| `token_invalid` | `ZitadelTokenInvalidException` | No |
| `try_again` | `ZitadelTryAgainException` | Yes |
| `webhook_invalid` | `ZitadelWebhookInvalidException` | No |

The four temporary ones extend `ZitadelTemporaryException`, so one `catch` handles them.

```php
use Psr\Http\Message\ResponseFactoryInterface;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Log\LoggerInterface;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelTemporaryException;
use Zitadel\Auth\ZitadelAuth;

function callback(
    ZitadelAuth $auth,
    ServerRequestInterface $request,
    ResponseFactoryInterface $responses,
    LoggerInterface $logger,
): ResponseInterface {
    try {
        $auth->login->finish($request);
    } catch (ZitadelTemporaryException) {
        return $responses->createResponse(503)->withHeader('Retry-After', '5');
    } catch (ZitadelAuthException $e) {
        $logger->warning('Login failed.', ['code' => $e->errorCode->value]);

        return $responses->createResponse(403);
    }

    return $responses->createResponse(302)->withHeader('Location', '/');
}
```

The routes answer with a problem body that holds the `code`. `ZitadelErrorCode::httpStatus()` gives the status: for example 400 for a bad callback, 403 for a refused login and 502 for `server_refused`. Routes, guards and the session middleware answer 503 with `Retry-After` for temporary errors. For `proof_limit_reached`, which means that one user and client sent too many proofs, the answer is 429.

## Error bodies

An API can answer in the form of RFC 9457: set `problemDetails` on `resource()`. In your own handlers, `ZitadelProblem` writes the same form.

```php
use Psr\Http\Message\ResponseFactoryInterface;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\StreamFactoryInterface;
use Zitadel\Auth\Failure\ZitadelProblem;

function notFound(ResponseFactoryInterface $responses, StreamFactoryInterface $streams): ResponseInterface
{
    return new ZitadelProblem(null, 'not_found', 404, 'No such order.')->toResponse($responses, $streams);
}
```

For your own stores and caches, `ZitadelStoreUnavailableException::because($previous)` wraps a failure.
