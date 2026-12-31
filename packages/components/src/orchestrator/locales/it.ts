/**
 * Italian locale dictionary.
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

export const it: Locale = {
  // ═══════════════════════════════════════════════════════════════════════════
  // Step: identifier (inserimento e-mail — prima schermata)
  // ═══════════════════════════════════════════════════════════════════════════
  "identifier.title": "Accedi",
  "identifier.description": "Inserisci la tua e-mail per continuare",
  // When the sign-in answers an OAuth client's authorization request: the
  // application the visitor signs in to. The page fills in `{client}`.
  "identifier.description.client": "Continua su {client}",
  "identifier.description.providers": "Scegli come continuare",
  "identifier.description.custom_identifier": "Inserisci i tuoi dati per continuare",
  "identifier.field.email": "E-mail",
  "identifier.field.email.placeholder": "tu@esempio.com",
  "identifier.field.password": "Password",
  "identifier.action.submit": "Accedi",
  "identifier.action.continue": "Continua",
  "identifier.action.passkey": "Accedi con passkey",
  "identifier.action.register.lead": "Non hai un account? ",
  "identifier.action.register.link": "Registrati",

  // ═══════════════════════════════════════════════════════════════════════════
  // Step: register-password (inserimento password — percorso di registrazione)
  // ═══════════════════════════════════════════════════════════════════════════
  "register-password.title": "Crea la tua password",
  "register-password.description": "Scegli una password sicura per il tuo account",
  "register-password.field.password": "Password",
  "register-password.action.submit": "Registrati",
  "register-password.action.back": "Indietro",

  // ═══════════════════════════════════════════════════════════════════════════
  // Step: passkey-enroll (cerimonia passkey — percorso solo passkey)
  // ═══════════════════════════════════════════════════════════════════════════
  "passkey-enroll.title": "Configura la tua passkey",
  "passkey-enroll.description":
    "Usa Face ID, Touch ID o il PIN del dispositivo per creare una passkey.",
  "passkey-enroll.action.passkey_register": "Configura passkey",

  // ═══════════════════════════════════════════════════════════════════════════
  // Step: done (terminale — conferma accesso)
  // ═══════════════════════════════════════════════════════════════════════════
  "done.title": "Sei connesso",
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
  "consent.title": "Autorizza {client}",
  "consent.description":
    "Questa app chiede di agire per tuo conto. Controlla chi lo chiede prima di consentire.",
  "consent.client": "App",
  "consent.document": "Nome pubblicato da",
  "consent.redirect": "Ti riporta a",
  "consent.loopback_warning":
    "La risposta va a un programma sul tuo dispositivo. Qualsiasi programma può usare il nome di questa app: consenti solo se hai avviato tu questo accesso.",
  "consent.resource": "Chiede l'accesso a",
  "consent.scopes": "Autorizzazioni",
  "consent.no_scopes": "Nient'altro che farti accedere.",
  "consent.access.read": "Vedere",
  "consent.access.change": "Creare e modificare",
  "consent.access.delete": "Eliminare",
  "consent.count": "{granted} di {requested}",
  "consent.details": "Mostra dettagli",
  "consent.required": "Seleziona almeno un permesso per consentire, oppure rifiuta.",
  "consent.offline_hint": "Togli la spunta per accedere di nuovo ogni volta che l'accesso scade.",
  "consent.scope.offline_access": "Restare connesso fino al termine della sessione",
  "consent.action.accept": "Consenti",
  "consent.action.deny": "Nega",
  // The server refused an allow that grants none of the API's scopes; the
  // consent step stays.
  "error.consent_scopes_invalid":
    "L'app ha bisogno di almeno uno dei permessi che chiede. Scegline uno oppure rifiuta.",
  // The page was opened for an OAuth request that has ended or belongs to
  // another browser.
  "error.auth_request_invalid":
    "Questa richiesta di accesso è scaduta o è stata aperta in un altro browser. Torna all'app e ricomincia.",

  // --- Step: password e register ---
  "password.title": "Accedi",
  "password.description": "Inserisci la tua password",
  "password.description.sso": "Inserisci la tua password o continua con il tuo provider di accesso",
  "password.field.password": "Password",
  "password.action.signin": "Accedi",
  "password.action.passkey": "Accedi con passkey",
  "password.action.back": "Indietro",

  "register.title": "Crea il tuo account",
  // Vuoto per design — la scheda di registrazione non ha sottotitolo.
  "register.description": "Inserisci i tuoi dati per iniziare",
  "register.description.client": "Continua su {client}",
  "register.description.providers": "Scegli come continuare",
  "register.field.email": "E-mail",
  "register.field.email.placeholder": "tu@esempio.com",
  "register.field.password": "Password",
  "register.field.givenName": "Nome",
  "register.field.familyName": "Cognome",
  "register.field.companyName": "Nome azienda",
  // L'<input type="date"> nativo localizza il proprio formato di visualizzazione in base
  // alla lingua dell'utente e invia ISO YYYY-MM-DD — nessun segnaposto/suggerimento di formato necessario.
  "register.field.dateOfBirth": "Data di nascita",
  "register.field.country": "Paese",
  "register.field.country.placeholder": "Seleziona il tuo paese",
  "register.field.terms": "Accetto i termini di servizio",
  "register.action.password": "Continua con password",
  "register.action.passkey": "Continua con passkey",
  "register.action.submit": "Registrati",
  "register.action.sign_in.lead": "Hai già un account? ",
  "register.action.sign_in.link": "Accedi",

  // --- Step: passkey-first (primo passo quando la passkey è proposta per prima) ---
  "passkey-first.title": "Accedi",
  "passkey-first.description": "Usa la tua passkey per continuare",
  "passkey-first.action.passkey": "Continua con passkey",
  "passkey-first.action.email_fallback": "Accedi in un altro modo",

  // --- Step: passkey (passkey di una persona già nota: secondo fattore o nuova conferma) ---
  "passkey.title": "Continua con una passkey",
  "passkey.description": "Usa la tua passkey per continuare",
  "passkey.action.passkey": "Usa una passkey",

  // --- Step: register-passkey (dopo la password alla registrazione) ---
  "register-passkey.title": "Configura una passkey",
  "register-passkey.description":
    "Accedi più velocemente la prossima volta con una passkey su questo dispositivo",
  "register-passkey.action.passkey_register": "Crea una passkey",
  "register-passkey.action.skip": "Salta per ora",

  // --- Azioni condivise ---
  "submit.continue": "Continua",
  "submit.signin": "Accedi",
  "action.forgot_password": "Password dimenticata?",
  "action.show_password": "Mostra password",
  "action.cancel": "Annulla",
  // Per un passo senza una propria chiave `<step>.action.back` (`backFallback`,
  // liquid.ts).
  "action.back": "Indietro",
  "action.use_another_account": "Usa un altro account",
  "action.back_to_sign_in": "Torna all'accesso",

  // --- SSO ---
  "sso.continue_with": "Continua con {name}",
  "sso.divider": "oppure",
  "register-sso.title": "Completa la creazione del tuo account",
  "register-sso.description": "Ci servono ancora pochi dati",
  "register-sso.field.email": "Email",
  "register-sso.action.submit": "Crea account",
  "sso-conflict.title": "Hai già un account",
  "sso-conflict.description": "Accedi come fai di solito per continuare",
  "sso-conflict.field.password": "Password",
  "sso-conflict.action.submit": "Accedi",
  "sso-conflict.action.passkey": "Usa una passkey",
  "sso-again.title": "Conferma che sei tu",
  "sso-again.description": "Accedi di nuovo con il tuo provider per continuare",
  "sso.redirect.title": "Reindirizzamento al provider…",

  // --- Cerimonia passkey ---
  "passkey.pending.status": "In attesa della tua passkey…",

  // --- Errori passkey ---
  "error.passkey_cancelled": "Autenticazione con passkey non riuscita.",
  "error.passkey_timeout": "La richiesta della passkey è scaduta. Riprova.",
  "error.passkey_setup_failed": "La registrazione della passkey non è stata completata. Riprova.",
  "error.passkey_unsupported": "Questo dispositivo non supporta le passkey",
  "error.passkey_failed": "Qualcosa è andato storto. Riprova.",
  "error.passkey_invalid": "Non è stato possibile verificare questa passkey. Riprova.",
  "error.sso_creation_disabled":
    "Non esiste un account per questo accesso e con questo provider non è possibile creare nuovi account.",
  "error.restart_required": "Non è stato possibile proseguire l'accesso. Ricomincia da capo.",
  "error.sign_in_cookie_missing":
    "Non è stato possibile proseguire l'accesso perché questo browser non ha inviato il cookie di accesso. Ricarica la pagina oppure apri la pagina di accesso in una scheda a parte. Se continua a succedere, consenti i cookie per questo sito.",
  "error.sso_user_schema_mismatch":
    "Questo account non può accedere con questo provider. Prova un altro metodo di accesso o contatta l'amministratore.",
  "error.sso_account_mismatch":
    "Hai scelto un account diverso presso il tuo provider di accesso. Accedi di nuovo con l'account che hai usato prima.",
  "error.sso_verified_unique_value_changed":
    "Il tuo provider di accesso ha confermato questo valore, quindi non può essere modificato qui.",
  "error.sso_user_cannot_be_created":
    "Non possiamo creare il tuo account con questo metodo di accesso. Contatta l'assistenza.",
  "error.user_already_exists": "Esiste già un account con questi dati.",
  "error.sign_up_closed": "Qui non è possibile creare nuovi account. Accedi se ne hai già uno.",
  "error.unmet_authentication_requirements":
    "Per continuare serve un'ulteriore verifica. Usa un altro metodo, oppure una passkey con PIN o controllo biometrico.",
  "error.signup_check_failed": "Non è stato possibile creare il tuo account. Riprova.",
  "error.signup_rate_limited": "Troppi tentativi. Attendi un minuto e riprova.",
  "error.signup_secure_connection":
    "Per creare un account serve una connessione sicura. Apri questa pagina con https://.",

  // --- Avvisi: perché la registrazione passa da sola all'accesso ---
  "notice.user_already_exists": "Esiste già un account con questi dati. Accedi per continuare.",

  // --- Errori campo / modulo ---
  "error.email_required": "Inserisci un indirizzo e-mail",
  "error.email_invalid": "Inserisci un indirizzo e-mail valido",
  "error.password_required": "Inserisci una password",
  "error.password_incorrect": "Password errata.",
  "error.sign_in_refused": "Questi dati non corrispondono a nessun account. Riprova.",
  "error.password_history_depth": "Hai già usato questa password. Scegline un'altra.",
  "error.required": "Questo campo è obbligatorio.",

  // --- Fallback generici per regole di campo ({0} = etichetta del campo) ---
  "error.field_required": "{0} è obbligatorio.",
  "error.field_format": "Inserisci un valore valido per {0}.",
  "error.field_min_length": "{0} è troppo corto.",
  "error.field_max_length": "{0} è troppo lungo.",
  "error.field_min_length_value": "{0} deve contenere almeno {1} caratteri.",
  "error.field_min_length_value.one": "{0} deve contenere almeno {1} carattere.",
  "error.field_max_length_value": "{0} può contenere al massimo {1} caratteri.",
  "error.field_max_length_value.one": "{0} può contenere al massimo {1} carattere.",
  "error.field_invalid": "Controlla {0}.",

  // --- Suggerimenti dalle regole di validazione ({0} = limite della regola) ---
  "hint.field_min_length": "Almeno {0} caratteri.",
  "hint.field_min_length.one": "Almeno {0} carattere.",
  "hint.field_max_length": "Al massimo {0} caratteri.",
  "hint.field_max_length.one": "Al massimo {0} carattere.",

  // --- Alert a livello di modulo ---
  "error.sign_in_server.title": "Non è stato possibile completare l'accesso.",
  "error.sign_in_server.body": "Riprova tra qualche minuto",
  "error.sso_cancelled.title": "Accesso annullato",
  "error.sso_cancelled.body":
    "Hai annullato l'accesso con il provider, oppure la richiesta è stata rifiutata. Riprova o usa un altro metodo.",
  "error.sso_failed.title": "Accesso non riuscito",
  "error.sso_failed.body": "Non è stato possibile completare l'accesso. Riprova.",
  "error.more_info": "Maggiori informazioni",
};
