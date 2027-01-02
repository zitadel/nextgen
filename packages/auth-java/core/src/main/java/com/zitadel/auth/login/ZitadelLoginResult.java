package com.zitadel.auth.login;

import com.zitadel.auth.session.ZitadelUserSession;
import java.util.List;

public record ZitadelLoginResult(ZitadelUserSession session, List<String> cookies, String returnTo) {
}
