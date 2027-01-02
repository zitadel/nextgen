<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Security;

use Symfony\Component\HttpKernel\Exception\ServiceUnavailableHttpException;
use Symfony\Component\Security\Core\Authentication\Token\TokenInterface;
use Symfony\Component\Security\Core\Authorization\Voter\Vote;
use Symfony\Component\Security\Core\Authorization\Voter\Voter;

/**
 * Answers `is_granted()`, `#[IsGranted]` and `access_control` for the `zitadel.` permissions of
 * `ZitadelPermissions`. A decision point that cannot answer gives 503 and never allows.
 *
 * @extends Voter<string, mixed>
 */
final class ZitadelVoter extends Voter
{
    public function __construct(private readonly ZitadelPermissions $permissions) {}

    #[\Override]
    public function supportsAttribute(string $attribute): bool
    {
        return str_starts_with($attribute, ZitadelPermissions::PREFIX);
    }

    #[\Override]
    protected function supports(string $attribute, mixed $subject): bool
    {
        return $this->supportsAttribute($attribute);
    }

    #[\Override]
    protected function voteOnAttribute(string $attribute, mixed $subject, TokenInterface $token, ?Vote $vote = null): bool
    {
        $principal = ZitadelToken::principal($token);
        if ($principal === null) {
            return false;
        }
        $refusal = $this->permissions->refusal($principal, $attribute, $subject);
        if ($refusal !== null && $refusal->status >= 500) {
            throw new ServiceUnavailableHttpException(5, 'The permission cannot be checked.', $refusal->previous);
        }

        return $refusal === null;
    }
}
