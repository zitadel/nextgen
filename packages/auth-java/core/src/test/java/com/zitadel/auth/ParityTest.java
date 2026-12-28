package com.zitadel.auth;

import static org.junit.jupiter.api.Assertions.assertEquals;

import com.zitadel.auth.internal.Json;
import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.TreeSet;
import java.util.stream.Stream;
import org.junit.jupiter.api.Test;

/** The public types of the {@code auth} artifact are those of the java section of parity.json. */
class ParityTest {
    @Test
    void publicNamesMatchParityJson() throws IOException {
        var expected = new TreeSet<String>();
        Json.map(Json.object(Files.readString(Path.of("../../auth-testdata/parity.json"))).get("java")).values()
                .forEach(names -> expected.addAll(Json.texts(names)));
        var found = new TreeSet<String>();
        Path root = Path.of("src/main/java/com/zitadel/auth");
        try (Stream<Path> files = Files.walk(root)) {
            for (Path file : files.filter(f -> f.toString().endsWith(".java")).toList()) {
                String name = file.getFileName().toString().replace(".java", "");
                if (name.startsWith("Zitadel") && Files.readString(file)
                        .matches("(?s).*\\bpublic [a-z -]*(class|interface|record|enum) " + name + "\\b.*")) {
                    found.add(name);
                }
            }
        }
        assertEquals(expected, found);
    }
}
