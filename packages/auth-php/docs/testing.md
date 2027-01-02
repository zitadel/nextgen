# Testing

The testkit in `Zitadel\Auth\Testkit` needs `phpunit/phpunit` for the contracts and `nyholm/psr7` for `ZitadelFakeIssuer::create`.

## Test routes without a login server

`ZitadelFakeIssuer` is a login server in memory with real signatures. The token of `user()` counts as a person. When you sign your own claims, add `auth_time` for a person.

```php
use Nyholm\Psr7\Factory\Psr17Factory;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Guard\ZitadelProceed;
use Zitadel\Auth\Guard\ZitadelRefuse;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Testkit\ZitadelFakeIssuer;
use Zitadel\Auth\ZitadelAuth;

final class OrdersTest extends TestCase
{
    public function testLetsAUserIn(): void
    {
        $factory = new Psr17Factory();
        $issuer = ZitadelFakeIssuer::create();
        $auth = new ZitadelAuth(
            $issuer->config(),
            ZitadelHttpClient::from($issuer->httpClient(), $factory),
            new ZitadelMemoryCache(),
        );
        $api = $auth->resource(new ZitadelResourceUrl('https://api.example.com'));
        $now = time();
        $token = $issuer->sign(['sub' => 'alice', 'aud' => 'https://api.example.com', 'auth_time' => $now], $now);

        $result = $api->decide(
            $factory->createServerRequest('GET', 'https://api.example.com/orders')
                ->withHeader('Authorization', 'Bearer ' . $token),
        );

        self::assertInstanceOf(ZitadelProceed::class, $result);
    }

    public function testRefusesACallerWithoutToken(): void
    {
        $factory = new Psr17Factory();
        $issuer = ZitadelFakeIssuer::create();
        $auth = new ZitadelAuth(
            $issuer->config(),
            ZitadelHttpClient::from($issuer->httpClient(), $factory),
            new ZitadelMemoryCache(),
        );
        $api = $auth->resource(new ZitadelResourceUrl('https://api.example.com'));

        $result = $api->decide($factory->createServerRequest('GET', 'https://api.example.com/orders'));

        self::assertInstanceOf(ZitadelRefuse::class, $result);
        self::assertSame(401, $result->status);
    }
}
```

`$issuer->user('batch')->withRole(new ZitadelRole('admin'))->request($factory, 'GET', $url)` builds a request with a token whose audience is `$url`, so the resource must have the same address. The request of a user also has the session that the guards read. `inTeam()` and `withScope()` set the team and the scopes. `asService()` makes the caller a service, which has no session, so the resource must list `ZitadelPrincipalKind::Service`. `answer()` sets the reply of one path, and `lastForm()` shows what was sent.

## Time, randomness and the network

```php
use Psr\Http\Client\ClientInterface;
use Zitadel\Auth\Testkit\ZitadelFixedRandom;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Testkit\ZitadelScriptedTransport;
use Zitadel\Auth\ZitadelAuthOptions;

function deterministic(): ZitadelAuthOptions
{
    return new ZitadelAuthOptions(clock: new ZitadelFixedClock(), random: new ZitadelFixedRandom());
}

function outage(ClientInterface $server): ClientInterface
{
    $transport = new ZitadelScriptedTransport($server);
    $transport->failNext(1);

    return $transport;
}
```

`ZitadelFixedClock::advance` moves the time. `ZitadelMemoryStore` and `ZitadelMemoryCache` keep state in the process.

## Contracts

Extend a contract to test your own implementation, see [own implementations](own-implementations.md).
