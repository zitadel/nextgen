package com.zitadel.auth.authorize;

public interface ZitadelAuthorizeStep {
    default ZitadelAuthorizeRequest prepare(ZitadelAuthorizeRequest request) {
        return request;
    }

    default ZitadelAuthorizeAnswer accept(ZitadelAuthorizeAnswer answer) {
        return answer;
    }
}
