<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Zitadel\Auth\Port\ZitadelServices;

/**
 * Bounds the MCP sessions that were opened with a token, per owner. One record in the shared
 * cache holds the sessions of one owner, and it changes under the lock, so the bound holds across
 * the workers that share the cache. When an owner opens one more session than the limit, its
 * oldest session is dropped, and no other owner loses one.
 *
 * @internal
 */
final readonly class OwnedSessions
{
    private const int LIMIT = 100;
    private const int LOCK_SECONDS = 10;
    private const int RECORD_SECONDS = 86_400;

    public function __construct(private ZitadelServices $services) {}

    /**
     * Records a session that an owner opened. The oldest sessions of the owner past the limit are
     * returned, so that the caller can end them in the server.
     *
     * @param string $session the key of the session in the cache
     * @param string $raw the session ID of the server, to end the session when it is dropped
     * @return list<string> the session IDs of the server that were dropped
     */
    public function add(string $owner, string $session, string $raw): array
    {
        $name = 'zitadel:mcp:owned:' . hash('sha256', $owner);

        return $this->services->locker->withLock($name, self::LOCK_SECONDS, self::LOCK_SECONDS, function () use ($name, $session, $raw): array {
            $sessions = [];
            foreach (Json::object($this->services->cache->get($name) ?? '{}') ?? [] as $id => $rawId) {
                if (is_string($rawId)) {
                    $sessions[$id] = $rawId;
                }
            }
            unset($sessions[$session]);
            $sessions[$session] = $raw;
            $excess = max(0, count($sessions) - self::LIMIT);
            $dropped = array_values(array_slice($sessions, 0, $excess, true));
            $sessions = array_slice($sessions, $excess, null, true);
            $this->services->cache->put($name, Json::encode($sessions), self::RECORD_SECONDS);

            return $dropped;
        });
    }
}
