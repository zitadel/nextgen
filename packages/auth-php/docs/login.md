# Login

The login uses the authorization code with PKCE (`S256`), a fresh `state` and `nonce`, and it checks which server answered (RFC 9207). The record of an attempt lives 10 minutes in a sealed cookie and works once.

## The routes

`routes()` serves `/auth/login`, the callback (the path of the redirect address), `POST /auth/logout`, `/auth/logout/callback` and, when the sessions can be found by user, `/auth/backchannel-logout`. Register the callback as a redirect address in ZITADEL.

```php
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\ZitadelAuth;

function authRoutes(ZitadelAuth $auth, ServerRequestInterface $request): ResponseInterface
{
    // Call this for every path below /auth/.
    return $auth->routes()->handle($request);
}
```

`/auth/login?return_to=/orders` brings the user back to `/orders`. Only paths of your own application are accepted.

## Start a login in code

```php
use Psr\Http\Message\ResponseFactoryInterface;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelIdpId;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Login\ZitadelLoginStartOptions;
use Zitadel\Auth\Login\ZitadelPrompt;
use Zitadel\Auth\ZitadelAuth;

function startLogin(
    ZitadelAuth $auth,
    ServerRequestInterface $request,
    ResponseFactoryInterface $responses,
): ResponseInterface {
    $options = new ZitadelLoginStartOptions(
        returnTo: '/orders',
        scopes: [new ZitadelScope('phone')],
        team: new ZitadelTeamId('98765'),
        loginHint: 'alice@example.com',
        idpHint: new ZitadelIdpId('55555'),
        uiLocales: ['de', 'en'],
        prompt: ZitadelPrompt::Login,
        assurance: new ZitadelAssurance(mfa: true, maxAge: new \DateInterval('PT5M')),
    );

    // Give the request, so that logins in other tabs stay valid.
    return $auth->login->start($options, $request)->toResponse($responses);
}
```

`team` limits the login to one team, `idpHint` sends the user to one identity provider and `assurance` asks for a stronger or newer login (RFC 9470). `resources` names the APIs that the login asks for (RFC 8707). `projects` gives the ZITADEL v4 project of an API, by the address of the API:

```php
use Zitadel\Auth\Identifier\ZitadelProjectId;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Login\ZitadelLoginStartOptions;

$options = new ZitadelLoginStartOptions(
    resources: [new ZitadelResourceUrl('https://api.example.com')],
    projects: ['https://api.example.com' => new ZitadelProjectId('98765')],
);
```

The session gets one entry for each of these APIs, and `accessTokenFor` accepts only them.

The scopes of every login are `openid`, the `scopes` setting of `ZitadelAuthConfig` (by default `offline_access`) and what the ZITADEL version needs. To read the name or the email address of a user, set `scopes` to `profile`, `email` and `offline_access`.

`ZitadelAuthConfig` also has `defaultReturnTo` (the page after login and logout, by default `/`) and `leeway` (the accepted clock difference, by default 60 seconds).

## Finish a login in code

```php
use Psr\Http\Message\ResponseFactoryInterface;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Session\ZitadelCookie;
use Zitadel\Auth\ZitadelAuth;

function callback(
    ZitadelAuth $auth,
    ServerRequestInterface $request,
    ResponseFactoryInterface $responses,
): ResponseInterface {
    $result = $auth->login->finish($request);
    $response = $responses->createResponse(302)->withHeader('Location', $result->returnTo->toString());

    return ZitadelCookie::apply($result->cookies, $response);
}
```

## Own rules after each login

A hook sees the new session and can change it or refuse the login.

```php
use Zitadel\Auth\Failure\ZitadelLoginRefusedException;
use Zitadel\Auth\Login\ZitadelLoginHookInterface;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\ZitadelAuthOptions;

function options(): ZitadelAuthOptions
{
    $hook = new class implements ZitadelLoginHookInterface {
        public function afterLogin(ZitadelUserSession $session): ZitadelUserSession
        {
            if ($session->claims->get('email_verified') !== true) {
                throw ZitadelLoginRefusedException::because('The email address is not verified.');
            }

            return $session;
        }
    };

    return new ZitadelAuthOptions(loginHooks: [$hook]);
}
```

## Add a parameter to the login request

An authorize step adds to the request and checks the answer. It cannot change the protocol parameters such as `state`, `scope` or `redirect_uri`.

```php
use Zitadel\Auth\Authorize\ZitadelAuthorizeAnswer;
use Zitadel\Auth\Authorize\ZitadelAuthorizeRequest;
use Zitadel\Auth\Authorize\ZitadelAuthorizeStepInterface;
use Zitadel\Auth\ZitadelAuthOptions;

function options(): ZitadelAuthOptions
{
    $step = new class implements ZitadelAuthorizeStepInterface {
        public function prepare(ZitadelAuthorizeRequest $request): ZitadelAuthorizeRequest
        {
            return $request->withParameter('display', 'popup');
        }

        public function accept(ZitadelAuthorizeAnswer $answer): ZitadelAuthorizeAnswer
        {
            return $answer;
        }
    };

    return new ZitadelAuthOptions(authorizeSteps: [$step]);
}
```

## Login from a command-line tool

`ZitadelLoopbackLogin` opens a one-time listener on `127.0.0.1` (RFC 8252). The tool is a public client, so it needs only the issuer and the client ID. Register `http://127.0.0.1/callback` for the application.

```php
use Zitadel\Auth\Grant\ZitadelTokenSet;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Login\ZitadelLoginStartOptions;
use Zitadel\Auth\Login\ZitadelLoopbackLogin;
use Zitadel\Auth\ZitadelAuth;

function toolLogin(ZitadelAuth $auth): ZitadelTokenSet
{
    return new ZitadelLoopbackLogin($auth->login)->login(
        static function (\Uri\Rfc3986\Uri $address): void {
            fwrite(STDERR, 'Open ' . $address->toString() . PHP_EOL);
        },
        new ZitadelLoginStartOptions(scopes: [new ZitadelScope('offline_access')]),
        new \DateInterval('PT2M'),
    );
}
```

The tool stores the tokens itself.
