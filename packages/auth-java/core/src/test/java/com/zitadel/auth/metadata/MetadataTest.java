package com.zitadel.auth.metadata;

import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.Vectors;
import org.junit.jupiter.api.Test;
import java.util.Map;
import com.zitadel.auth.failure.ZitadelAuthException;

class MetadataTest {
    @Test
    void readsTheSharedDocuments() {
        for (var one : com.zitadel.auth.Vectors.cases("metadata", "cases")) {
            Map<String, Object> c = one.map();
            String issuer = Vectors.text(c.get("issuer"));
            if (c.get("error") == null) {
                assertDoesNotThrow(() -> ZitadelServerMetadata.parse(c.get("document"), issuer),
                        Vectors.text(c.get("name")));
            } else {
                var thrown = assertThrows(ZitadelAuthException.class,
                        () -> ZitadelServerMetadata.parse(c.get("document"), issuer), Vectors.text(c.get("name")));
                assertEquals(c.get("error"), thrown.code().wire(), Vectors.text(c.get("name")));
            }
            one.passed();
        }
    }
}
