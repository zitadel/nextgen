<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Psr\Clock\ClockInterface;
use Zitadel\Auth\Config\ZitadelLifetime;
use Zitadel\Auth\Grant\ZitadelTokenSet;
use Zitadel\Auth\Identifier\ZitadelProjectId;
use Zitadel\Auth\Identifier\ZitadelServerSessionId;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Session\ZitadelUserSession;

/**
 * The JSON form of a session, equal in all Zitadel auth libraries, and its limits.
 *
 * @internal
 */
final class SessionCodec
{
    public static function encode(ZitadelUserSession $session): string
    {
        $resources = [];
        foreach ($session->resources as $address => $set) {
            $project = $session->resourceProjects[$address] ?? null;
            // An API without a token and without a project is an empty object, not a list.
            $resources[$address] = (object) [...($set?->toArray() ?? []), ...($project === null ? [] : ['project' => $project->value])];
        }

        return Json::encode(array_filter([
            'id' => $session->id->value,
            'user_id' => $session->userId->value,
            'server_session_id' => $session->serverSessionId?->value,
            'team' => $session->team?->value,
            'auth_time' => $session->authTime,
            'acr' => $session->acr,
            'amr' => $session->amr === [] ? null : $session->amr,
            'actor' => $session->actor?->value,
            'claims' => $session->claims->all() === [] ? null : $session->claims->all(),
            'tokens' => $session->tokens->toArray(),
            'resources' => $resources === [] ? null : $resources,
            'created_at' => $session->createdAt,
            'last_used' => $session->lastUsed,
        ], static fn(mixed $value): bool => $value !== null));
    }

    /** Null when the text is not a session or a limit has passed. */
    public static function decode(string $json, ZitadelLifetime $lifetime, ClockInterface $clock): ?ZitadelUserSession
    {
        $data = Json::object($json);
        if ($data === null) {
            return null;
        }
        $claims = new ZitadelClaims($data);
        $id = $claims->string('id');
        $user = $claims->string('user_id');
        $tokens = ZitadelTokenSet::fromArray($claims->map('tokens') ?? []);
        $created = $claims->time('created_at');
        $used = $claims->time('last_used');
        if ($id === null || $user === null || $tokens === null || $created === null || $used === null) {
            return null;
        }
        $now = $clock->now();
        if ($now >= self::after($created, $lifetime->max) || $now >= self::after($used, $lifetime->idle)) {
            return null;
        }
        $resources = [];
        $projects = [];
        foreach ($claims->map('resources') ?? [] as $address => $entry) {
            if (is_array($entry)) {
                $resources[$address] = ZitadelTokenSet::fromArray($entry);
                $project = $entry['project'] ?? null;
                if (is_string($project) && $project !== '') {
                    $projects[$address] = new ZitadelProjectId($project);
                }
            }
        }
        $server = $claims->string('server_session_id');
        $team = $claims->string('team');
        $actor = $claims->string('actor');

        return new ZitadelUserSession(
            id: new ZitadelSessionId($id),
            userId: new ZitadelUserId($user),
            tokens: $tokens,
            createdAt: $created,
            lastUsed: $used,
            clock: $clock,
            serverSessionId: $server === null ? null : new ZitadelServerSessionId($server),
            team: $team === null ? null : new ZitadelTeamId($team),
            authTime: $claims->time('auth_time'),
            acr: $claims->string('acr'),
            amr: $claims->strings('amr'),
            actor: $actor === null ? null : new ZitadelUserId($actor),
            claims: new ZitadelClaims($claims->map('claims') ?? []),
            resources: $resources,
            resourceProjects: $projects,
        );
    }

    /** The moment at which the maximum life of a session ends, in seconds. */
    public static function endOfLife(ZitadelUserSession $session, ZitadelLifetime $lifetime): int
    {
        return self::after($session->createdAt, $lifetime->max)->getTimestamp();
    }

    private static function after(int $moment, \DateInterval $interval): \DateTimeImmutable
    {
        return new \DateTimeImmutable('@' . $moment)->add($interval);
    }
}
