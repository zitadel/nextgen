<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Testing;

use Nyholm\Psr7\Factory\Psr17Factory;
use Symfony\Bundle\FrameworkBundle\KernelBrowser;
use Symfony\Component\BrowserKit\Cookie;
use Zitadel\Auth\Grant\ZitadelTokenSet;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Testkit\ZitadelFakeIssuer;
use Zitadel\Auth\ZitadelAuth;

/**
 * A logged-in user for the functional tests of an application, without a network call. Use it in
 * a `WebTestCase`. It needs the settings of web login, which can be test values.
 */
trait InteractsWithZitadel
{
    /**
     * The next requests of the browser carry the session cookie of this user.
     *
     * @param list<string> $roles
     * @param list<string> $scopes
     * @param array<string, mixed> $claims further claims of the login
     * @param string|null $team the team of the user, in which the roles count
     */
    public static function loginWithZitadel(
        KernelBrowser $client,
        string $id = 'user',
        array $roles = [],
        array $scopes = [],
        ?string $team = null,
        array $claims = [],
    ): void {
        $auth = $client->getContainer()->get(ZitadelAuth::class);
        if (!$auth instanceof ZitadelAuth) {
            throw new \LogicException('The application has no Zitadel service.');
        }
        $granted = [];
        foreach ($roles as $role) {
            $granted[new ZitadelRole($role)->value] = $team === null ? new \stdClass() : [new ZitadelTeamId($team)->value => $team];
        }
        $claims += array_filter([
            'urn:zitadel:iam:org:project:roles' => $granted,
            'urn:zitadel:iam:user:resourceowner:id' => $team,
            'scope' => implode(' ', array_map(static fn(string $s): string => new ZitadelScope($s)->value, $scopes)),
        ]);
        $factory = new Psr17Factory();
        $issuer = new ZitadelFakeIssuer($factory, $factory, $auth->config->issuer->value);
        $user = $issuer->user($id);
        $now = $auth->services->clock->now()->getTimestamp();
        $session = new ZitadelUserSession(
            id: new ZitadelSessionId(bin2hex(random_bytes(16))),
            userId: $user->id,
            tokens: new ZitadelTokenSet($user->token($auth->config->clientId->value ?? 'app'), $now + 3600),
            createdAt: $now,
            lastUsed: $now,
            clock: $auth->services->clock,
            team: $team === null ? null : new ZitadelTeamId($team),
            claims: new ZitadelClaims($claims),
        );
        foreach ($auth->sessions->save($session) as $cookie) {
            if ($cookie->value !== '') {
                // Not marked secure, so that the test browser also sends it over http.
                $client->getCookieJar()->set(new Cookie($cookie->name, $cookie->value));
            }
        }
    }
}
