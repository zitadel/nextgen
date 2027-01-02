<?php

declare(strict_types=1);

namespace Zitadel\Auth\Session;

use Psr\Clock\ClockInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Config\ZitadelLifetime;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Internal\SessionCodec;

/**
 * Keeps sessions in an own store. The cookie holds only the sealed session ID.
 */
final readonly class ZitadelStoredSession implements ZitadelUserSessionSourceInterface
{
    private const string PURPOSE = 'session';
    private const string ID_PURPOSE = 'session-id';

    private string $name;

    public function __construct(
        /** @internal */
        public ZitadelUserSessionStoreInterface $store,
        private ZitadelSealer $sealer,
        private ZitadelLifetime $lifetime,
        private ClockInterface $clock,
        private bool $secure = true,
    ) {
        $this->name = ($secure ? '__Host-' : '') . 'zitadel-session';
    }

    #[\Override]
    public function load(ServerRequestInterface $request): ?ZitadelUserSession
    {
        $value = ZitadelCookie::read($request, $this->name);
        if ($value === null) {
            return null;
        }
        try {
            $id = $this->sealer->open(self::ID_PURPOSE, $value);
        } catch (ZitadelTokenInvalidException) {
            return null;
        }

        return $id === '' ? null : $this->reload(new ZitadelSessionId($id));
    }

    /**
     * Reads the session from the store again.
     *
     * @internal
     */
    public function reload(ZitadelSessionId $id): ?ZitadelUserSession
    {
        $record = $this->store->read($id);
        if ($record === null) {
            return null;
        }
        try {
            $json = $this->sealer->open(self::PURPOSE, $record->data);
        } catch (ZitadelTokenInvalidException) {
            return null;
        }
        $session = SessionCodec::decode($json, $this->lifetime, $this->clock);

        // The record must belong to the ID, so that a mix-up in the store ends the session.
        return $session !== null && hash_equals($id->value, $session->id->value) ? $session->withStored() : null;
    }

    /**
     * @throws ZitadelLoginRequiredException when the store no longer holds a loaded session
     */
    #[\Override]
    public function save(ZitadelUserSession $session): array
    {
        $end = SessionCodec::endOfLife($session, $this->lifetime);
        $record = new ZitadelUserSessionRecord(
            $session->id,
            $session->userId,
            $this->sealer->seal(self::PURPOSE, SessionCodec::encode($session)),
            $end,
            $session->serverSessionId,
        );
        if (!$session->stored) {
            $this->store->create($record);
        } elseif (!$this->store->updateIfPresent($record)) {
            throw new ZitadelLoginRequiredException();
        }
        $age = max(1, $end - $this->clock->now()->getTimestamp());

        return [new ZitadelCookie($this->name, $this->sealer->seal(self::ID_PURPOSE, $session->id->value), $age, $this->secure)];
    }

    #[\Override]
    public function end(ZitadelUserSession $session): array
    {
        $this->store->delete($session->id);

        return $this->cleared();
    }

    /**
     * The cookie that clears a session which the cookie holds, sealed by this library, but which the
     * store no longer holds or holds past its life. The record is deleted too. Empty otherwise.
     *
     * @internal
     * @return list<ZitadelCookie>
     */
    public function lapsed(ServerRequestInterface $request): array
    {
        $value = ZitadelCookie::read($request, $this->name);
        if ($value === null) {
            return [];
        }
        try {
            $id = $this->sealer->open(self::ID_PURPOSE, $value);
        } catch (ZitadelTokenInvalidException) {
            return [];
        }
        if ($id === '' || $this->reload(new ZitadelSessionId($id)) !== null) {
            return [];
        }
        $this->store->delete(new ZitadelSessionId($id));

        return $this->cleared();
    }

    /** @return list<ZitadelCookie> */
    private function cleared(): array
    {
        return [new ZitadelCookie($this->name, '', 0, $this->secure)];
    }
}
