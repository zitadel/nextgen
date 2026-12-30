/**
 * What a page of an app says about letting somebody in. An app words it as it
 * likes, so this goes by what is common, and what it does not know is not
 * taken for a no.
 */

/** What somebody new comes for. "Your account" is one there is already. */
const JOINING =
  /\b(sign(ing)?[ -]?ups?|regist\w+|creation|(?<!\byour )accounts?|users?|members?|customers?)\b/i;
/** That it is not to be had. Not "unavailable": a page that is broken says that too. */
const SHUT =
  /\b(closed|disabled|paused|(turned|switched) off|no longer|no new)\b|(\bnot|n['’]t)( currently| yet| being)* (open|possible|allowed|enabled|accept(ed|ing)|taking)\b/i;
/** Whom an app lets in instead: who is invited, or approved. */
const BY_INVITATION =
  /\binvit\w*[ -](only|required|needed)\b|\b(only|needs?|requires?|must|ask|without|by)\b[^.!?]*\binvit|\bwait(ing)?[ -]?list\b|\bno (sign[ -]?ups?|accounts|registrations?)\b|\bapprov\w+\b[^.!?]*\baccounts?\b|\baccounts?\b[^.!?]*\bapprov/i;

/** The words in the codes a page may show as they are: `error.user_not_found`. */
const spelledOut = (text: string): string => text.replace(/[._](?=[a-z])/g, " ");

/** Whether some sentence of `text` says that nobody new gets in. */
export const saysClosed = (text: string): boolean =>
  spelledOut(text)
    .split(/[.!?]+(?:\s|$)|\n/)
    .some(
      (sentence) => (JOINING.test(sentence) && SHUT.test(sentence)) || BY_INVITATION.test(sentence),
    );

/**
 * It turned down this attempt and not this person: too many of them, something
 * wrong on its own side, or a robot it suspects.
 */
const ABOUT_THIS_TRY =
  /too many|rate.?limit|slow down|\b(a (moment|minute|while)|right now|at the moment|later)\b|temporar|something went wrong|unexpected|unavailable|maintenance|time[d ]? ?out|captcha|robot|human/i;

/** The ways a page tells somebody who wants to sign in that they may not. */
const TURNS_AWAY: readonly RegExp[] = [
  // What they gave is not what it has: "That email or password is not right."
  /\b(passwords?|passkeys?|credentials?|log-?in|details)\b.*\b(wrong|incorrect|invalid|(not|n['’]t) (right|correct|valid|match|recogni[sz]ed))\b/i,
  /\b(wrong|incorrect|invalid)\b.*\b(passwords?|passkeys?|credentials?|log-?in|details)\b/i,
  // It does not know them: "We have no account with that address."
  /\bno (such |matching )?(accounts?|users?)\b|\b(accounts?|users?)\b.*\b((not|n['’]t) (found|exist|known|registered)|unknown)\b/i,
  /\b(do not|don['’]t|did not|didn['’]t|cannot|can['’]t|could not|couldn['’]t) (know|find|recogni[sz]e)\b/i,
  // It shut them out: "Your account is disabled."
  /\b(accounts?|users?|you|you['’]re|access)\b.*\b(disabled|deactivated|blocked|banned|suspended|locked|closed|denied|revoked|refused|forbidden)\b/i,
  /\b(not|n['’]t|no longer) (allowed|permitted|authori[sz]ed|entitled)\b|\byou (cannot|can['’]t|may not|can no longer|may no longer) (sign|log|get) ?in\b/i,
  // It takes nobody this way: "Password sign-in is turned off."
  /\b(passwords?|passkeys?|sign(ing)?[ -]?ins?|log(ging)?[ -]?ins?)\b.*\b(disabled|(turned|switched) off|no longer|(not|n['’]t) (accepted|enabled|supported))\b/i,
  /\bsign in refused\b|\bunmet \w+ requirements\b/i,
  // It wants what they do not have: "You need a second way to prove it is you."
  /\b(needs?|requires?d?|must|have to|set up|without)\b.*\b(passkeys?|security keys?|authenticators?|second|two|2fa|mfa|multi-?factor)\b/i,
  /\b(passkeys?|security keys?|authenticators?|second \w+|two[ -]\w+|2fa|mfa|multi-?factor( \w+)?)\b.*\b(needed|required|missing)\b/i,
];

/**
 * Whether a page that somebody got no further on says that people like them
 * may not get in. One that says nothing of the kind may be broken, may not
 * like what they typed or may have sent them an email, and shows nothing.
 *
 * @param signsIn - Whether they are where people with an account sign in. On
 *   a sign-up, only one that is closed turns away who they are.
 */
export const turnsAway = (said: string, signsIn: boolean): boolean =>
  saysClosed(said) ||
  (signsIn && !ABOUT_THIS_TRY.test(said) && TURNS_AWAY.some((way) => way.test(spelledOut(said))));
