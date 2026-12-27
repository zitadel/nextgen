<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel\Testing;

use GuzzleHttp\Psr7\HttpFactory;
use Illuminate\Contracts\Config\Repository;
use Illuminate\Support\Facades\Auth;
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
 * A logged-in user for the feature tests of an application, without a network call. Use it in a
 * test case of Laravel. It needs no settings: what is missing gets a test value.
 */
trait InteractsWithZitadel
{
    /** The login server in memory that answers every call after `actingAsZitadel()`. */
    protected ?ZitadelFakeIssuer $zitadelIssuer = null;

    /**
     * The next requests carry the session cookie of this user.
     *
     * @param list<string> $roles
     * @param list<string> $scopes
     * @param array<string, mixed> $claims further claims of the login
     * @param string|null $team the team of the user, in which the roles count
     */
    public function actingAsZitadel(
        string $id = 'user',
        array $roles = [],
        array $scopes = [],
        ?string $team = null,
        array $claims = [],
    ): static {
        $auth = $this->fakeZitadel();
        $granted = [];
        foreach ($roles as $role) {
            $granted[new ZitadelRole($role)->value] = $team === null ? new \stdClass() : [new ZitadelTeamId($team)->value => $team];
        }
        $claims += array_filter([
            'urn:zitadel:iam:org:project:roles' => $granted,
            'urn:zitadel:iam:user:resourceowner:id' => $team,
            'scope' => implode(' ', array_map(static fn(string $s): string => new ZitadelScope($s)->value, $scopes)),
        ]);
        $user = $this->fakeIssuer()->user($id);
        foreach ($roles as $role) {
            $user = $user->withRole(new ZitadelRole($role));
        }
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
                $this->withUnencryptedCookie($cookie->name, $cookie->value);
            }
        }

        // JSON test requests send cookies only when asked to.
        return $this->withCredentials();
    }

    private function fakeIssuer(): ZitadelFakeIssuer
    {
        return $this->zitadelIssuer ?? throw new \LogicException('The fake issuer has not started.');
    }

    private function fakeZitadel(): ZitadelAuth
    {
        $app = $this->app ?? throw new \LogicException('The application of the test has not started.');
        $config = $app->make(Repository::class);
        $defaults = [
            'zitadel.issuer' => 'https://issuer.example.com',
            'zitadel.client_id' => 'app',
            'zitadel.redirect_url' => 'http://localhost/auth/callback',
            'zitadel.secret' => 'a-secret-for-tests-only-32-bytes',
            'zitadel.session_idle' => 3600,
            'zitadel.session_max' => 86400,
        ];
        foreach ($defaults as $key => $value) {
            if ($config->get($key) === null) {
                $config->set($key, $value);
            }
        }
        $issuer = $config->get('zitadel.issuer');
        $factory = new HttpFactory();
        $this->zitadelIssuer ??= new ZitadelFakeIssuer($factory, $factory, is_string($issuer) ? $issuer : '');
        $app->instance('zitadel.client', $this->zitadelIssuer);
        $app->forgetInstance(ZitadelAuth::class);
        Auth::forgetGuards();

        return $app->make(ZitadelAuth::class);
    }
}
