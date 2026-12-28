<?php

declare(strict_types=1);

namespace Zitadel\Auth\Guard;

use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Internal\Caller;
use Zitadel\Auth\Internal\RefuseAll;
use Zitadel\Auth\Login\ZitadelRedirect;
use Zitadel\Auth\Session\ZitadelUserSession;

/**
 * Every guard must let the request pass, in order, and all of them for one caller. Later guards see
 * the principal of earlier ones, and a guard that finds another one refuses with 403.
 */
final readonly class ZitadelAllGuards implements ZitadelGuardInterface
{
    /** @var array<ZitadelGuardInterface> */
    private array $guards;

    public function __construct(ZitadelGuardInterface ...$guards)
    {
        $this->guards = $guards;
    }

    #[\Override]
    public function decide(ServerRequestInterface $request): ZitadelProceed|ZitadelRedirect|ZitadelRefuse
    {
        // Without a guard nothing was checked, so nothing passes.
        if ($this->guards === []) {
            return new RefuseAll()->decide($request);
        }
        $principal = null;
        $session = null;
        $cookies = [];
        $headers = [];
        foreach ($this->guards as $guard) {
            $result = $guard->decide($request);
            // A renewed session of an earlier guard must reach the browser with the redirect.
            if ($result instanceof ZitadelRedirect) {
                return new ZitadelRedirect($result->location, [...$cookies, ...$result->cookies]);
            }
            if ($result instanceof ZitadelRefuse) {
                return new ZitadelRefuse($result->status, $result->errorCode, $result->challenge, $result->problem, self::merged($headers, $result->headers), $result->previous, [...$cookies, ...$result->cookies], $result->alternatives);
            }
            if ($result->principal !== null) {
                if ($principal !== null && !Caller::same($principal, $result->principal)) {
                    return new ZitadelRefuse(403, ZitadelErrorCode::PermissionMissing, headers: self::merged($headers, $result->headers), cookies: [...$cookies, ...$result->cookies]);
                }
                $principal = $result->principal;
                $request = $request->withAttribute(ZitadelPrincipal::class, $principal);
                // A caller of a token is not the user of a session cookie.
                if ($result->session === null) {
                    $session = null;
                    $request = $request->withoutAttribute(ZitadelUserSession::class);
                }
            }
            if ($result->session !== null) {
                $session = $result->session;
                $request = $request->withAttribute(ZitadelUserSession::class, $session);
            }
            $cookies = [...$cookies, ...$result->cookies];
            $headers = self::merged($headers, $result->headers);
        }

        return new ZitadelProceed($principal, $session, $cookies, $headers);
    }

    /**
     * Every value of every guard is kept.
     *
     * @param array<string, string|list<string>> $headers
     * @param array<string, string|list<string>> $added
     * @return array<string, string|list<string>>
     */
    private static function merged(array $headers, array $added): array
    {
        foreach ($added as $name => $value) {
            $headers[$name] = isset($headers[$name]) ? [...(array) $headers[$name], ...(array) $value] : $value;
        }

        return $headers;
    }
}
