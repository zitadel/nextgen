plugins {
    application
}

application {
    mainClass.set("com.zitadel.auth.example.TodoServerKt")
}

dependencies {
    implementation(project(":core"))
    implementation(project(":mcp"))
    implementation("io.ktor:ktor-server-core:3.6.1")
    implementation("io.ktor:ktor-server-netty:3.6.1")
    implementation("io.modelcontextprotocol:kotlin-sdk-server:0.17.0")
}
