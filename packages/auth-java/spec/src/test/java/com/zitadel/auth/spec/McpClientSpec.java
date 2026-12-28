package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.client.ZitadelMcpClient;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.mcp.ZitadelMcpHttpClient;
import com.zitadel.auth.port.ZitadelHttpRequest;
import java.util.List;

class McpClientSpec {
    @Test
    void anAgentLogsInBeforeItCallsAnMcpServer() {
        App a = app("zitadel", ZitadelAuthOptions.builder().allowedPrivateHosts(List.of("localhost")));
        var address = ZitadelResourceUrl.of(McpServerSpec.serve(a));
        var client = new ZitadelMcpClient(a.auth, new ZitadelMcpClient.Options().appClientServers(a.url));
        var refused = assertThrows(ZitadelAuthException.class,
                () -> McpServerSpec.call(a, ZitadelMcpHttpClient.transport(client, address, "ada")));
        assertNotNull(refused.loginUrl());
        String callback = a.send("GET", refused.loginUrl().toString(), null, null).header("location");
        var connected = client.finish(ZitadelHttpRequest.get(callback), "ada");
        McpServerSpec.call(a, ZitadelMcpHttpClient.transport(client, connected, "ada"));
    }

    @Test
    void anAgentDoesNotCallALoginServerOnAPrivateAddress() {
        App a = app("zitadel");
        var address = ZitadelResourceUrl.of(McpServerSpec.serve(a));
        var client = new ZitadelMcpClient(a.auth, new ZitadelMcpClient.Options().appClientServers(a.url));
        var error = assertThrows(RuntimeException.class,
                () -> McpServerSpec.call(a, ZitadelMcpHttpClient.transport(client, address, "ada")));
        assertFalse(error instanceof ZitadelAuthException refused && refused.loginUrl() != null);
    }
}
