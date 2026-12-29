package com.zitadel.auth.spec;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuth;
import java.io.File;
import java.net.URL;
import java.net.URLClassLoader;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;
import java.util.jar.JarFile;
import java.util.stream.Stream;
import org.junit.jupiter.api.Test;

class PackageSpec {
    private static File built() throws Exception {
        return new File(ZitadelAuth.class.getProtectionDomain().getCodeSource().getLocation().toURI());
    }

    private static List<String> classNames() throws Exception {
        File where = built();
        if (where.isDirectory()) {
            Path root = where.toPath();
            try (Stream<Path> files = Files.walk(root)) {
                return files.map(file -> root.relativize(file).toString().replace(File.separatorChar, '/'))
                        .filter(name -> name.endsWith(".class")).toList();
            }
        }
        try (JarFile jar = new JarFile(where)) {
            return jar.stream().map(entry -> entry.getName()).filter(name -> name.endsWith(".class")).toList();
        }
    }

    @Test
    void theBuiltPackageLoadsOnItsOwn() throws Exception {
        try (URLClassLoader alone = new URLClassLoader(new URL[] {built().toURI().toURL()}, null)) {
            assertNotNull(alone.loadClass(ZitadelAuth.class.getName()));
        }
    }

    @Test
    void theBuiltPackageBundlesNoDependency() throws Exception {
        assertTrue(classNames().stream().allMatch(name -> name.startsWith("com/zitadel/auth/")));
    }
}
