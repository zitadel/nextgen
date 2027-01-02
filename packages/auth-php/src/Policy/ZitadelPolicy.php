<?php

declare(strict_types=1);

namespace Zitadel\Auth\Policy;

use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Internal\Json;

/**
 * The policy of one tool, prompt or resource, as it is kept in its `_meta`.
 */
final readonly class ZitadelPolicy implements \JsonSerializable
{
    /** The `_meta` key of the access rules. */
    public const string KEY = 'com.zitadel/access';

    /**
     * @param list<string> $scopes all of them are needed
     * @param list<string> $roles all of them are needed, in the active team
     * @param bool $public needs no token; no other value can be set with it
     * @param list<ZitadelPrincipalKind> $callers narrows the callers of the endpoint
     * @param bool|null $visibleToEveryone who sees the entry in a list: every caller, or only one
     *                                     who may use it. It allows no call. Null takes the
     *                                     setting of the endpoint
     * @param ZitadelProof|null $proof the proof of possession that the entry needs
     */
    public function __construct(
        public array $scopes = [],
        public array $roles = [],
        public ?ZitadelTeamRule $team = null,
        public ?ZitadelLoginRule $login = null,
        public bool $public = false,
        public array $callers = [],
        public ?bool $visibleToEveryone = null,
        public ?ZitadelProof $proof = null,
    ) {
        if (in_array('', [...$scopes, ...$roles, ...($login->acr ?? [])], true)) {
            throw new ZitadelConfigInvalidException(self::KEY, 'has an empty name');
        }
        if ($login !== null && $login->maxAgeSeconds !== null && $login->maxAgeSeconds < 1) {
            throw new ZitadelConfigInvalidException(self::KEY, 'has an age that is not positive');
        }
        if ($public && ($scopes !== [] || $roles !== [] || $team !== null || $login !== null || $callers !== [] || $visibleToEveryone !== null || $proof !== null)) {
            throw new ZitadelConfigInvalidException(self::KEY, 'is public and also has a rule');
        }
    }

    /**
     * The `_meta` of this policy: the access rules under `KEY`. The key is there only when a rule is set.
     *
     * @return array<string, mixed>
     */
    public function meta(): array
    {
        $meta = [];
        if ($this->jsonSerialize() !== []) {
            $meta[self::KEY] = $this->jsonSerialize();
        }

        return $meta;
    }

    /**
     * Reads the access rules of a `_meta` value strictly, because a mistake must never open an
     * entry.
     *
     * @throws ZitadelConfigInvalidException when the rule is not well formed
     */
    public static function fromMeta(mixed $value): self
    {
        $bad = new ZitadelConfigInvalidException(self::KEY, 'is not well formed');
        $rule = Json::map($value) ?? throw $bad;
        if (array_diff(array_keys($rule), ['public', 'scopes', 'roles', 'team', 'login', 'callers', 'visibleToEveryone', 'proof']) !== []) {
            throw $bad;
        }
        $names = static function (mixed $list) use ($bad): array {
            $strings = Json::strings($list);
            if (!is_array($list) || !array_is_list($list) || count($strings) !== count($list)) {
                throw $bad;
            }

            return $strings;
        };
        $flag = static fn(mixed $v): bool => is_bool($v) ? $v : throw $bad;
        $team = null;
        if (array_key_exists('team', $rule)) {
            $data = Json::map($rule['team']);
            if ($data === null || array_diff(array_keys($data), ['required', 'argument']) !== []) {
                throw $bad;
            }
            $argument = $data['argument'] ?? null;
            if ($argument !== null && (!is_string($argument) || $argument === '')) {
                throw $bad;
            }
            $required = $flag($data['required'] ?? false);
            $team = $required || $argument !== null ? new ZitadelTeamRule($argument, $required) : null;
        }
        $login = null;
        if (array_key_exists('login', $rule)) {
            $data = Json::map($rule['login']);
            if ($data === null || array_diff(array_keys($data), ['mfa', 'maxAgeSeconds', 'acr']) !== []) {
                throw $bad;
            }
            $age = $data['maxAgeSeconds'] ?? null;
            if (array_key_exists('maxAgeSeconds', $data) && !is_int($age)) {
                throw $bad;
            }
            $login = new ZitadelLoginRule($flag($data['mfa'] ?? false), is_int($age) ? $age : null, $names($data['acr'] ?? []));
        }
        $callers = [];
        if (array_key_exists('callers', $rule)) {
            foreach ($names($rule['callers']) as $name) {
                $callers[] = ZitadelPrincipalKind::tryFrom($name) ?? throw $bad;
            }
            if ($callers === []) {
                throw $bad;
            }
        }

        $proof = null;
        if (array_key_exists('proof', $rule)) {
            $proof = is_string($rule['proof']) ? ZitadelProof::tryFrom($rule['proof']) ?? throw $bad : throw $bad;
        }

        return new self(
            $names($rule['scopes'] ?? []),
            $names($rule['roles'] ?? []),
            $team,
            $login,
            $flag($rule['public'] ?? false),
            $callers,
            array_key_exists('visibleToEveryone', $rule) ? $flag($rule['visibleToEveryone']) : null,
            $proof,
        );
    }

    /**
     * The access rules as they are written in `_meta`. Empty when nothing is set.
     *
     * @return array<string, mixed>
     */
    #[\Override]
    public function jsonSerialize(): array
    {
        return [
            ...($this->public ? ['public' => true] : []),
            ...($this->scopes === [] ? [] : ['scopes' => $this->scopes]),
            ...($this->roles === [] ? [] : ['roles' => $this->roles]),
            ...($this->team === null ? [] : ['team' => $this->team->jsonSerialize()]),
            ...($this->login === null ? [] : ['login' => $this->login->jsonSerialize()]),
            ...($this->callers === [] ? [] : ['callers' => array_map(static fn(ZitadelPrincipalKind $k): string => $k->value, $this->callers)]),
            ...($this->visibleToEveryone === null ? [] : ['visibleToEveryone' => $this->visibleToEveryone]),
            ...($this->proof === null ? [] : ['proof' => $this->proof->value]),
        ];
    }
}
