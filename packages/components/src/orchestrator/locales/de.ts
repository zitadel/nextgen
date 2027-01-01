/**
 * German locale dictionary.
 *
 * Structure mirrors {@link en} — same keys, translated values.
 *
 * The login makes its text keys from the names of its steps (`sign-in-driver.ts`):
 *   - Step titles:       `<step>.title`
 *   - Step descriptions: `<step>.description`, or `<step>.description.sso`
 *     when the step offers sign-in providers and `.providers` when it offers
 *     nothing else (both fall back to the plain key).
 *     The client asks for `<step>.description.custom_identifier` instead when
 *     the identifier the step collects is not an email (`stepTexts`, liquid.ts)
 *   - Field labels:      `<step>.field.<field>`
 *   - Action labels:     `<step>.action.<action>`
 */
import type { Locale } from "./en.js";

export const de: Locale = {
  // ═══════════════════════════════════════════════════════════════════════════
  // Step: identifier (E-Mail-Eingabe — erster Bildschirm)
  // ═══════════════════════════════════════════════════════════════════════════
  "identifier.title": "Anmelden",
  "identifier.description": "Gib deine E-Mail-Adresse ein, um fortzufahren",
  // When the sign-in answers an OAuth client's authorization request: the
  // application the visitor signs in to. The page fills in `{client}`.
  "identifier.description.client": "Weiter zu {client}",
  "identifier.description.providers": "Wähle, wie du fortfahren möchtest",
  "identifier.description.custom_identifier": "Gib deine Daten ein, um fortzufahren",
  "identifier.field.email": "E-Mail",
  "identifier.field.email.placeholder": "du@beispiel.de",
  "identifier.field.password": "Passwort",
  "identifier.action.submit": "Anmelden",
  "identifier.action.continue": "Weiter",
  "identifier.action.passkey": "Mit Passkey anmelden",
  "identifier.action.register.lead": "Noch kein Konto? ",
  "identifier.action.register.link": "Registrieren",

  // ═══════════════════════════════════════════════════════════════════════════
  // Step: register-password (Passwort-Eingabe — Registrierungspfad)
  // ═══════════════════════════════════════════════════════════════════════════
  "register-password.title": "Passwort erstellen",
  "register-password.description": "Wähle ein sicheres Passwort für dein Konto",
  "register-password.field.password": "Passwort",
  "register-password.action.submit": "Registrieren",
  "register-password.action.back": "Zurück",

  // ═══════════════════════════════════════════════════════════════════════════
  // Step: passkey-enroll (Passkey-Zeremonie — Passkey-only-Pfad)
  // ═══════════════════════════════════════════════════════════════════════════
  "passkey-enroll.title": "Passkey einrichten",
  "passkey-enroll.description":
    "Verwende Face ID, Touch ID oder die Geräte-PIN, um einen Passkey zu erstellen.",
  "passkey-enroll.action.passkey_register": "Passkey einrichten",

  // ═══════════════════════════════════════════════════════════════════════════
  // Step: done (Terminal — Anmeldebestätigung)
  // ═══════════════════════════════════════════════════════════════════════════
  "done.title": "Du bist angemeldet",
  "done.description": "",

  // ═══════════════════════════════════════════════════════════════════════════
  // Step: consent (inserted by the server before it answers an OAuth client
  // that is not the project's own). `{client}` is the client's name, which the
  // page fills in whatever a template passes to the title. A scope's line
  // is `consent.scope.<scope>`, and its group's name `consent.group.<group>`;
  // without one the scope or the group itself is shown. Each API defines its
  // own scopes, so their lines come from the app that asks for consent to it
  // (its `locales`), not from here.
  // ═══════════════════════════════════════════════════════════════════════════
  "consent.title": "{client} autorisieren",
  "consent.description":
    "Diese App möchte in deinem Namen handeln. Prüfe, wer anfragt, bevor du zustimmst.",
  "consent.client": "App",
  "consent.document": "Name veröffentlicht von",
  "consent.redirect": "Leitet dich zurück zu",
  "consent.loopback_warning":
    "Das geht an ein Programm auf deinem Gerät. Jedes Programm darauf kann den Namen dieser App verwenden. Erlaube es nur, wenn du diese Anmeldung selbst gestartet hast.",
  "consent.resource": "Fragt Zugriff an auf",
  "consent.scopes": "Berechtigungen",
  "consent.no_scopes": "Nichts außer dich anzumelden.",
  "consent.access.read": "Ansehen",
  "consent.access.change": "Erstellen und ändern",
  "consent.access.delete": "Löschen",
  "consent.count": "{granted} von {requested}",
  "consent.details": "Details anzeigen",
  "consent.required": "Wähle mindestens eine Berechtigung, um zu erlauben, oder lehne ab.",
  "consent.offline_hint":
    "Entferne das Häkchen, um dich jedes Mal neu anzumelden, wenn der Zugriff abläuft.",
  "consent.scope.offline_access": "Verbunden bleiben, bis deine Sitzung endet",
  "consent.action.accept": "Zulassen",
  "consent.action.deny": "Ablehnen",
  // The server refused an allow that grants none of the API's scopes; the
  // consent step stays.
  "error.consent_scopes_invalid":
    "Die App braucht mindestens eine der Berechtigungen, um die sie bittet. Wähle eine aus oder lehne ab.",
  // The page was opened for an OAuth request that has ended or belongs to
  // another browser.
  "error.auth_request_invalid":
    "Diese Anmeldeanfrage ist abgelaufen oder wurde in einem anderen Browser geöffnet. Geh zurück zur App und starte erneut.",

  // --- Steps: password und register ---
  "password.title": "Anmelden",
  "password.description": "Gib dein Passwort ein",
  "password.description.sso": "Gib dein Passwort ein oder fahre mit deinem Anmeldeanbieter fort",
  "password.field.password": "Passwort",
  "password.action.signin": "Anmelden",
  "password.action.passkey": "Mit Passkey anmelden",
  "password.action.back": "Zurück",

  "register.title": "Konto erstellen",
  // Leer per Design — die Registrierungskarte hat keine Unterzeile.
  "register.description": "Gib deine Daten ein, um loszulegen",
  "register.description.client": "Weiter zu {client}",
  "register.description.providers": "Wähle, wie du fortfahren möchtest",
  "register.field.email": "E-Mail",
  "register.field.email.placeholder": "du@beispiel.de",
  "register.field.password": "Passwort",
  "register.field.givenName": "Vorname",
  "register.field.familyName": "Nachname",
  "register.field.companyName": "Firmenname",
  // Natives <input type="date"> lokalisiert sein Anzeigeformat anhand der Sprache
  // des Nutzers und übermittelt ISO YYYY-MM-DD – kein Platzhalter-/Format-Hinweis nötig.
  "register.field.dateOfBirth": "Geburtsdatum",
  "register.field.country": "Land",
  "register.field.country.placeholder": "Land auswählen",
  "register.field.terms": "Ich stimme den Nutzungsbedingungen zu",
  "register.action.password": "Mit Passwort fortfahren",
  "register.action.passkey": "Weiter mit Passkey",
  "register.action.submit": "Registrieren",
  "register.action.sign_in.lead": "Bereits ein Konto? ",
  "register.action.sign_in.link": "Anmelden",

  // --- Step: passkey-first (erster Schritt, wenn zuerst ein Passkey angeboten wird) ---
  "passkey-first.title": "Anmelden",
  "passkey-first.description": "Verwende deinen Passkey, um fortzufahren",
  "passkey-first.action.passkey": "Weiter mit Passkey",
  "passkey-first.action.email_fallback": "Auf andere Weise anmelden",

  // --- Step: passkey (Passkey einer bekannten Person: zweiter Faktor oder erneute Bestätigung) ---
  "passkey.title": "Weiter mit Passkey",
  "passkey.description": "Verwende deinen Passkey, um fortzufahren",
  "passkey.action.passkey": "Passkey verwenden",

  // --- Step: register-passkey (nach dem Passwort bei der Registrierung) ---
  "register-passkey.title": "Passkey einrichten",
  "register-passkey.description":
    "Melde dich nächstes Mal schneller mit einem Passkey auf diesem Gerät an",
  "register-passkey.action.passkey_register": "Passkey erstellen",
  "register-passkey.action.skip": "Jetzt überspringen",

  // --- Gemeinsame Aktionen ---
  "submit.continue": "Weiter",
  "submit.signin": "Anmelden",
  "action.forgot_password": "Passwort vergessen?",
  "action.show_password": "Passwort anzeigen",
  "action.cancel": "Abbrechen",
  // Für einen Schritt ohne eigenen `<step>.action.back`-Schlüssel (`backFallback`,
  // liquid.ts).
  "action.back": "Zurück",
  "action.use_another_account": "Anderes Konto verwenden",
  "action.back_to_sign_in": "Zurück zur Anmeldung",

  // --- SSO ---
  "sso.continue_with": "Weiter mit {name}",
  "sso.divider": "oder",
  "register-sso.title": "Konto fertig einrichten",
  "register-sso.description": "Wir brauchen noch ein paar Angaben",
  "register-sso.field.email": "E-Mail",
  "register-sso.action.submit": "Konto erstellen",
  "sso-conflict.title": "Sie haben bereits ein Konto",
  "sso-conflict.description": "Melden Sie sich wie gewohnt an, um fortzufahren",
  "sso-conflict.field.password": "Passwort",
  "sso-conflict.action.submit": "Anmelden",
  "sso-conflict.action.passkey": "Passkey verwenden",
  "sso-again.title": "Bestätigen Sie, dass Sie es sind",
  "sso-again.description": "Melden Sie sich erneut bei Ihrem Anbieter an, um fortzufahren",
  "sso.redirect.title": "Weiterleitung zum Anbieter…",

  // --- Passkey-Vorgang ---
  "passkey.pending.status": "Warten auf deinen Passkey…",

  // --- Passkey-Fehler ---
  "error.passkey_cancelled": "Passkey-Authentifizierung fehlgeschlagen.",
  "error.passkey_timeout": "Die Passkey-Anfrage hat zu lange gedauert. Bitte versuche es erneut.",
  "error.passkey_setup_failed":
    "Passkey-Registrierung wurde nicht abgeschlossen. Bitte versuche es erneut.",
  "error.passkey_unsupported": "Dieses Gerät unterstützt keine Passkeys",
  "error.passkey_failed": "Etwas ist schiefgelaufen. Bitte versuche es erneut.",
  "error.passkey_invalid":
    "Dieser Passkey konnte nicht bestätigt werden. Bitte versuche es erneut.",
  "error.sso_creation_disabled":
    "Für diese Anmeldung gibt es kein Konto, und mit diesem Anbieter können keine neuen Konten erstellt werden.",
  "error.restart_required":
    "Ihre Anmeldung konnte nicht fortgesetzt werden. Bitte beginnen Sie erneut.",
  "error.sign_in_cookie_missing":
    "Ihre Anmeldung konnte nicht fortgesetzt werden, weil dieser Browser das Anmelde-Cookie nicht gesendet hat. Laden Sie die Seite neu oder öffnen Sie die Anmeldeseite in einem eigenen Tab. Wenn das weiterhin passiert, erlauben Sie Cookies für diese Website.",
  "error.sso_user_schema_mismatch":
    "Dieses Konto kann sich nicht mit diesem Anbieter anmelden. Bitte versuche eine andere Anmeldeart oder wende dich an deine Administration.",
  "error.sso_account_mismatch":
    "Du hast bei deinem Anmeldeanbieter ein anderes Konto gewählt. Melde dich erneut mit dem Konto an, das du zuvor verwendet hast.",
  "error.sso_verified_unique_value_changed":
    "Dein Anmeldeanbieter hat diesen Wert bestätigt, daher kann er hier nicht geändert werden.",
  "error.sso_user_cannot_be_created":
    "Mit dieser Anmeldemethode können wir dein Konto nicht erstellen. Bitte wende dich an den Support.",
  "error.user_already_exists": "Ein Konto mit diesen Angaben existiert bereits.",
  "error.sign_up_closed":
    "Neue Konten können hier nicht erstellt werden. Melde dich an, wenn du schon eins hast.",
  "error.unmet_authentication_requirements":
    "Zum Fortfahren ist eine weitere Bestätigung nötig. Verwende eine andere Methode oder einen Passkey mit PIN oder biometrischer Prüfung.",
  "error.signup_check_failed": "Wir konnten dein Konto nicht erstellen. Bitte versuche es erneut.",
  "error.signup_rate_limited":
    "Zu viele Versuche. Bitte warte eine Minute und versuche es dann erneut.",
  "error.signup_secure_connection":
    "Für ein neues Konto ist eine sichere Verbindung nötig. Öffne diese Seite mit https://.",

  // --- Hinweise: warum die Registrierung von selbst zur Anmeldung wechselt ---
  "notice.user_already_exists":
    "Ein Konto mit diesen Angaben existiert bereits. Melde dich an, um fortzufahren.",

  // --- Feld- / Formularfehler ---
  "error.email_required": "Bitte gib eine E-Mail-Adresse ein",
  "error.email_invalid": "Bitte gib eine gültige E-Mail-Adresse ein",
  "error.password_required": "Bitte gib ein Passwort ein",
  "error.password_incorrect": "Falsches Passwort.",
  "error.sign_in_refused": "Diese Angaben passen zu keinem Konto. Bitte versuche es erneut.",
  "error.password_history_depth":
    "Dieses Passwort hast du schon einmal verwendet. Bitte wähle ein anderes.",
  "error.required": "Dieses Feld ist erforderlich.",

  // --- Generische Feldregel-Fallbacks ({0} = Feldbezeichnung) ---
  "error.field_required": "{0} ist erforderlich.",
  "error.field_format": "Bitte gib einen gültigen Wert für {0} ein.",
  "error.field_min_length": "{0} ist zu kurz.",
  "error.field_max_length": "{0} ist zu lang.",
  "error.field_min_length_value": "{0} muss mindestens {1} Zeichen lang sein.",
  "error.field_min_length_value.one": "{0} muss mindestens {1} Zeichen lang sein.",
  "error.field_max_length_value": "{0} darf höchstens {1} Zeichen lang sein.",
  "error.field_max_length_value.one": "{0} darf höchstens {1} Zeichen lang sein.",
  "error.field_invalid": "Bitte überprüfe {0}.",

  // --- Feldhinweise aus Validierungsregeln ({0} = Grenzwert der Regel) ---
  "hint.field_min_length": "Mindestens {0} Zeichen.",
  "hint.field_min_length.one": "Mindestens {0} Zeichen.",
  "hint.field_max_length": "Höchstens {0} Zeichen.",
  "hint.field_max_length.one": "Höchstens {0} Zeichen.",

  // --- Formular-Alerts ---
  "error.sign_in_server.title": "Anmeldung konnte nicht abgeschlossen werden.",
  "error.sign_in_server.body": "Bitte versuche es in einigen Minuten erneut",
  "error.sso_cancelled.title": "Anmeldung abgebrochen",
  "error.sso_cancelled.body":
    "Du hast die Anmeldung beim Anbieter abgebrochen, oder er hat die Anfrage abgelehnt. Versuche es erneut oder nutze eine andere Methode.",
  "error.sso_failed.title": "Anmeldung fehlgeschlagen",
  "error.sso_failed.body":
    "Die Anmeldung konnte nicht abgeschlossen werden. Bitte versuche es erneut.",
  "error.more_info": "Weitere Informationen",
};
