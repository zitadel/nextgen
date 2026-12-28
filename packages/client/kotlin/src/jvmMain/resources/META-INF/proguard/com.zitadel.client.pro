# Rules for R8 and ProGuard. The Android Gradle plugin reads them from the jar, so an app that uses
# this SDK declares none of its own.

# The serializer reads these members of a model by name. Without them a shrunk build loses the
# additional properties of a model, and no error says so.
-keepclassmembers class com.zitadel.client.model.** {
    public *** getActualInstance();
    public *** getMatchedInstances();
    public *** getAdditionalProperties();
    public static *** ADDITIONAL_PROPERTIES_NULLABLE;
    public *** getValue();
    public *** component*();
}

# An enum is written by the value it stands for, also one an operation declares for its server.
-keepclassmembers enum com.zitadel.client.** {
    public *** getValue();
}

# The type of the additional properties is read from the signature of their getter.
-keepattributes Signature

# The optional codecs are found by name when an app has them on its class path.
-keep class org.brotli.dec.BrotliInputStream {
    public <init>(java.io.InputStream);
}
# The native library of zstd-jni finds its classes, methods and fields by name.
-keep class com.github.luben.zstd.** {
    *;
}

# OpenTelemetry is optional, and the SDK works without it.
-dontwarn io.opentelemetry.**
