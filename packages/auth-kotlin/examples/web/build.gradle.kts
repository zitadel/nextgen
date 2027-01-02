plugins {
    application
}

application {
    mainClass.set("com.zitadel.auth.example.WebAppKt")
}

dependencies {
    implementation(project(":core"))
    implementation("io.ktor:ktor-server-core:3.6.1")
    implementation("io.ktor:ktor-server-netty:3.6.1")
}
