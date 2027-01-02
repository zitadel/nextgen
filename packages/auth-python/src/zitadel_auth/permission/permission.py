"""Who may do what: roles, scopes and the actions that a decider answers."""

from __future__ import annotations

from collections.abc import Sequence
from dataclasses import dataclass
from typing import Protocol

from zitadel_auth.dialect.dialect import ZitadelPrincipal
from zitadel_auth.failure.failure import ZitadelAuthError, config_invalid
from zitadel_auth.identifier.identifier import ZitadelRole, ZitadelScope


@dataclass(frozen=True)
class ZitadelAction:
    value: str

    @classmethod
    def from_string(cls, value: str) -> ZitadelAction:
        if value == "":
            raise config_invalid("action")
        return cls(value)

    def __str__(self) -> str:
        return self.value


@dataclass(frozen=True)
class ZitadelObjectRef:
    type: str
    id: str

    def __post_init__(self) -> None:
        if not self.type or not self.id:
            raise config_invalid("object")


ZitadelSubject = ZitadelRole | ZitadelScope | ZitadelAction


def subject_kind(subject: ZitadelSubject) -> str:
    if isinstance(subject, ZitadelRole):
        return "role"
    return "scope" if isinstance(subject, ZitadelScope) else "action"


@dataclass(frozen=True)
class ZitadelQuestion:
    principal: ZitadelPrincipal
    subject: ZitadelSubject
    object: ZitadelObjectRef | None = None
    team: str | None = None


@dataclass(frozen=True)
class ZitadelAnswer:
    allowed: bool
    reason: str | None = None

    def __bool__(self) -> bool:
        # So that `if auth.can(...)` never passes a denial.
        return self.allowed is True


class ZitadelDecider(Protocol):
    """``answers`` names the kinds of subject that it decides; ``action`` without it."""

    def decide(self, questions: Sequence[ZitadelQuestion]) -> Sequence[ZitadelAnswer]: ...


class ZitadelRoleDecider:
    answers: tuple[str, ...] = ("role",)

    def decide(self, questions: Sequence[ZitadelQuestion]) -> list[ZitadelAnswer]:
        found = []
        for question in questions:
            if not isinstance(question.subject, ZitadelRole):
                raise config_invalid("decider")
            allowed = question.principal.holds(question.subject, question.team)
            found.append(ZitadelAnswer(allowed, None if allowed else "role missing"))
        return found


class ZitadelScopeDecider:
    answers: tuple[str, ...] = ("scope",)

    def decide(self, questions: Sequence[ZitadelQuestion]) -> list[ZitadelAnswer]:
        found = []
        for question in questions:
            if not isinstance(question.subject, ZitadelScope):
                raise config_invalid("decider")
            allowed = question.principal.has_scope(question.subject)
            found.append(ZitadelAnswer(allowed, None if allowed else "scope missing"))
        return found


class ZitadelPermissions:
    """Gives each question to the decider of its kind. Only a true ``allowed`` allows."""

    def __init__(self, deciders: Sequence[ZitadelDecider] | None = None) -> None:
        self._deciders: tuple[ZitadelDecider, ...] = (
            (ZitadelRoleDecider(), ZitadelScopeDecider()) if deciders is None else tuple(deciders)
        )

    def can_answer(self, kind: str) -> bool:
        return self._find(kind) is not None

    def reads_team(self, kind: str) -> bool:
        """False if the decider of this kind ignores the team of a question."""
        return not isinstance(self._find(kind), ZitadelScopeDecider)

    def decide(self, questions: Sequence[ZitadelQuestion]) -> list[ZitadelAnswer]:
        groups: list[tuple[ZitadelDecider, list[int]]] = []
        for index, question in enumerate(questions):
            kind = subject_kind(question.subject)
            decider = self._find(kind)
            if decider is None or (question.object is not None and kind != "action"):
                raise config_invalid("decider")
            group = next((g for g in groups if g[0] is decider), None)
            if group is None:
                groups.append((decider, [index]))
            else:
                group[1].append(index)
        answers = [ZitadelAnswer(False, "no answer") for _ in questions]
        for decider, indexes in groups:
            found = decider.decide([questions[i] for i in indexes])
            if len(found) != len(indexes):
                raise ZitadelAuthError("server_refused")
            for index, answer in zip(indexes, found, strict=True):
                # Only a true `allowed` allows, so an odd answer denies.
                if getattr(answer, "allowed", None) is True:
                    answers[index] = answer
                else:
                    reason = getattr(answer, "reason", None) or "no answer"
                    answers[index] = ZitadelAnswer(False, reason)
        return answers

    def answers_custom(self, kind: str) -> bool:
        decider = self._find(kind)
        return decider is not None and not isinstance(
            decider, (ZitadelRoleDecider, ZitadelScopeDecider)
        )

    def _find(self, kind: str) -> ZitadelDecider | None:
        return next((d for d in self._deciders if kind in getattr(d, "answers", ("action",))), None)
