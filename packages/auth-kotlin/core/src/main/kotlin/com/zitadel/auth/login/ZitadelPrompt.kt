package com.zitadel.auth.login

/**
 * The prompt that a login asks the server to show, as OpenID Connect defines it. [wire] is the
 * value that the authorization request carries in its `prompt` parameter, so each prompt names one
 * step that the user must see during the login.
 */
enum class ZitadelPrompt(private val wireName: String) {
    NONE("none"),
    LOGIN("login"),
    CONSENT("consent"),
    SELECT_ACCOUNT("select_account"),
    CREATE("create");

    /** The value of the `prompt` parameter for this prompt. */
    fun wire(): String = wireName
}
