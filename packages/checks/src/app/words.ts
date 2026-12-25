/**
 * What a page of an app says about letting somebody in. An app words it as it
 * likes, so this goes by what is common, and what it does not know is not
 * taken for a no.
 */

/**
 * It turned down this attempt and not this person: too many of them, something
 * wrong on its own side, a robot it suspects, or a value it did not like.
 */
const ABOUT_THIS_TRY =
  /too many|rate.?limit|slow down|try (it )?again|a (moment|minute|while)|something went wrong|unexpected|time[d ]? ?out|captcha|robot|human|already|taken|in use|exists|invalid|not valid|required|must|(too|at least|at most) \w+|please (enter|choose|fill|check)/i;

/** What somebody new comes for. */
const JOINING = /\b(sign(ing)?[ -]?ups?|regist\w+|accounts?|users?|members?|customers?)\b/i;
/** That it is not to be had. Not "unavailable": a page that is broken says that too. */
const SHUT =
  /\b(closed|disabled|paused|(turned|switched) off|no longer|no new|approv\w+)\b|(\bnot|n['’]t)( currently| yet| being)* (open|possible|allowed|enabled|accept(ed|ing)|taking)\b/i;
/** Whom an app lets in instead. */
const BY_INVITATION =
  /\binvit\w*[ -](only|required|needed)\b|\b(only|needs?|requires?|must|ask|without|by)\b[^.!?]*\binvit|\bwait(ing)?[ -]?list\b|\bno (sign[ -]?ups?|accounts?|registrations?)\b/i;

/** Whether some sentence of `text` says that nobody new gets in. */
export const saysClosed = (text: string): boolean =>
  text
    .split(/[.!?]+(?:\s|$)|\n/)
    .some(
      (sentence) => (JOINING.test(sentence) && SHUT.test(sentence)) || BY_INVITATION.test(sentence),
    );

/** Whether a refusal says nothing about whether people like them may get in. */
export const isAboutThisTry = (said: string): boolean =>
  ABOUT_THIS_TRY.test(said) && !saysClosed(said);
