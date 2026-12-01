plugins {
    alias(libs.plugins.android.library)
    alias(libs.plugins.kotlin.android)
    alias(libs.plugins.kotlin.serialization)
}

android {
    namespace = "com.cauce.feature.revisionsemanal"
    compileSdk = 34

    defaultConfig {
        minSdk = 26
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    kotlinOptions {
        jvmTarget = "17"
    }

    // src/domain/kotlin holds the pure projection code: no Android imports, so
    // :feature:revision_semanal:test runs on the JVM.
    sourceSets.getByName("main").java.srcDir("src/domain/kotlin")
}

tasks.withType<Test>().configureEach {
    systemProperty("cauce.schemaDir", rootProject.file("../schema").absolutePath)
}

dependencies {
    implementation(project(":core:events"))
    // FeatureModule.navGraph takes a NavGraphBuilder; this feature registers no routes.
    implementation(libs.androidx.navigation.compose)

    testImplementation(kotlin("test-junit"))
    testImplementation(libs.junit)
}
