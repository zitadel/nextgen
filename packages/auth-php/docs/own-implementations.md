# Own implementations

Every part that talks to the outside is an interface. Pass yours through `ZitadelAuthOptions` or a constructor, and extend the matching contract of the testkit in your PHPUnit tests.

| Interface | Where to pass it | Contract |
| --- | --- | --- |
| `ZitadelCacheInterface` | `ZitadelAuth` constructor | `ZitadelCacheContract` |
| `ZitadelLockerInterface` | `locker` option | `ZitadelLockerContract` |
| `ZitadelUserSessionSourceInterface` | `sessionSource` option | `ZitadelUserSessionSourceContract` |
| `ZitadelUserSessionStoreInterface` | `ZitadelStoredSession` | `ZitadelUserSessionStoreContract` |
| `ZitadelSessionIndexInterface` | the store | `ZitadelSessionIndexContract` |
| `ZitadelCredentialInterface` | `credential` option | `ZitadelCredentialContract` |
| `ZitadelSignerInterface` | a signed credential or a grant | `ZitadelSignerContract` |
| `ZitadelAlgorithmInterface` | `algorithms` option | `ZitadelAlgorithmContract` |
| `ZitadelTokenVerifierInterface` | `resource()` or `tokenVerifier` | `ZitadelTokenVerifierContract` |
| `ZitadelDialectInterface` | `dialect` option | `ZitadelDialectContract` |
| `ZitadelDeciderInterface` | `decider` option | `ZitadelDeciderContract` |
| `ZitadelGuardInterface` | `ZitadelGuardMiddleware` | `ZitadelGuardContract` |
| `ZitadelLoginHookInterface` | `loginHooks` option | `ZitadelLoginHookContract` |
| `ZitadelAuthorizeStepInterface` | `authorizeSteps` option | `ZitadelAuthorizeStepContract` |
| `ZitadelGrantInterface` | `ZitadelTokenClient::send` | `ZitadelGrantContract` |
| `ZitadelTokenSourceInterface` | `ZitadelAuthorizedClient` | `ZitadelTokenSourceContract` |
| `ZitadelLogoutReceiverInterface` | `ZitadelRouteHandler` | `ZitadelLogoutReceiverContract` |
| `ZitadelProofSenderInterface`, `ZitadelProofCheckerInterface` | clients and `proofs` | `ZitadelProofSenderContract`, `ZitadelProofCheckerContract` |
| `ZitadelRegistrationInterface` | `ZitadelMcpClient` | `ZitadelRegistrationContract` |
| `ZitadelTokenStoreInterface` | `ZitadelMcpClient` | `ZitadelTokenStoreContract` |

A `ZitadelProofCheckerInterface` returns `true` from `bindsKey()` only if it refuses a token whose `cnf` does not name the key that signed the request. A token that is bound to a key is accepted only with such a checker.

The network, the clock and the random source are PSR-18, PSR-17, PSR-20 and `Random\CryptoSafeEngine`.

## A cache

A cache has `addWithinLimit($key, $lifeSeconds, $quota)`. It answers `Added`, `Present` or `OverLimit`. A shared store must remove expired keys of the owner, look for the key, count and add in one atomic step, for example in one script or one transaction. A key that is present answers `Present`, also at the limit. Never remove an unexpired key to make room.

```php
use Zitadel\Auth\Port\ZitadelAddOutcome;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelQuota;
use Zitadel\Auth\Testkit\ZitadelCacheContract;

final class FileCache implements ZitadelCacheInterface
{
    public function __construct(private readonly string $directory) {}

    public function get(string $key): ?string
    {
        return $this->locked($key, static function ($file): ?string {
            [$until, $value] = explode("\n", (string) stream_get_contents($file), 2) + [1 => ''];

            return (int) $until > time() ? $value : null;
        });
    }

    public function put(string $key, string $value, int $lifeSeconds): void
    {
        $this->locked($key, function ($file) use ($value, $lifeSeconds): void {
            $this->write($file, $value, $lifeSeconds);
        });
    }

    public function addIfAbsent(string $key, int $lifeSeconds): bool
    {
        // The check and the write happen under one lock, so only one process gets `true`.
        return $this->locked($key, function ($file) use ($lifeSeconds): bool {
            if ((int) fgets($file) > time()) {
                return false;
            }
            $this->write($file, '', $lifeSeconds);

            return true;
        });
    }

    public function addWithinLimit(string $key, int $lifeSeconds, ZitadelQuota $quota): ZitadelAddOutcome
    {
        // The file of the owner holds one line for each key. Its lock makes this one step.
        return $this->locked($quota->owner, function ($file) use ($key, $lifeSeconds, $quota): ZitadelAddOutcome {
            if ($this->get($key) !== null) {
                return ZitadelAddOutcome::Present;
            }
            $ends = array_filter(explode("\n", (string) stream_get_contents($file)), static fn(string $end): bool => (int) $end > time());
            if (count($ends) >= $quota->limit) {
                return ZitadelAddOutcome::OverLimit;
            }
            if (!$this->addIfAbsent($key, $lifeSeconds)) {
                return ZitadelAddOutcome::Present;
            }
            $ends[] = (string) (time() + $lifeSeconds);
            ftruncate($file, 0);
            rewind($file);
            fwrite($file, implode("\n", $ends));

            return ZitadelAddOutcome::Added;
        });
    }

    /**
     * The file is never deleted, because a lock on a deleted file protects nothing.
     *
     * @template T
     * @param \Closure(resource): T $use
     * @return T
     */
    private function locked(string $key, \Closure $use): mixed
    {
        $file = fopen($this->directory . '/' . hash('sha256', $key), 'c+');
        if ($file === false || !flock($file, LOCK_EX)) {
            throw new \RuntimeException('The cache cannot be used.');
        }
        try {
            return $use($file);
        } finally {
            fclose($file);
        }
    }

    /** @param resource $file */
    private function write($file, string $value, int $lifeSeconds): void
    {
        ftruncate($file, 0);
        rewind($file);
        fwrite($file, (time() + $lifeSeconds) . "\n" . $value);
    }
}

final class FileCacheTest extends ZitadelCacheContract
{
    protected function createCache(): ZitadelCacheInterface
    {
        $directory = sys_get_temp_dir() . '/cache-' . bin2hex(random_bytes(8));
        mkdir($directory);

        return new FileCache($directory);
    }
}
```

## Another transport

`ZitadelHttpClient` takes any PSR-18 client, such as one with a proxy or your own certificates. Set HTTP/2 on the PSR-18 client you pass in, because the library does not set the protocol version: `'version' => 2.0` in Guzzle (its default is `1.1`, and libcurl then falls back to HTTP/1.1 when the server lacks HTTP/2), or leave Symfony HttpClient's `http_version` unset, which negotiates HTTP/2 on `https` when libcurl supports it, and use `'http_version' => '2.0'` only when the server must speak it, since that needs libcurl 8.10 or newer.

```php
use Psr\Http\Client\ClientInterface;
use Psr\Http\Message\RequestFactoryInterface;
use Psr\Http\Message\ResponseFactoryInterface;
use Psr\Http\Message\StreamFactoryInterface;
use Psr\Http\Message\UriFactoryInterface;
use Zitadel\Auth\Port\ZitadelHttpClient;

function http(
    ClientInterface $client,
    RequestFactoryInterface $requests,
    ResponseFactoryInterface $responses,
    StreamFactoryInterface $streams,
    UriFactoryInterface $uris,
): ZitadelHttpClient {
    return new ZitadelHttpClient($client, $requests, $responses, $streams, $uris);
}
```
