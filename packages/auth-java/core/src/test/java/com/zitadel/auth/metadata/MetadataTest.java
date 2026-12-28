package com.zitadel.auth.metadata;

import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.Vectors;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.failure.ZitadelAuthException;

class MetadataTest {
    @Test
    void readsTheSharedDocuments() {
        for (var c : Vectors.list(Vectors.file("metadata").get("cases"))) {
            String issuer = Vectors.text(c.get("issuer"));
            if (c.get("error") == null) {
                assertDoesNotThrow(() -> ZitadelServerMetadata.parse(c.get("document"), issuer),
                        Vectors.text(c.get("name")));
            } else {
                var thrown = assertThrows(ZitadelAuthException.class,
                        () -> ZitadelServerMetadata.parse(c.get("document"), issuer), Vectors.text(c.get("name")));
                assertEquals(c.get("error"), thrown.code().wire(), Vectors.text(c.get("name")));
            }
        }
    }
}
