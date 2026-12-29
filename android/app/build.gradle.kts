plugins {
    alias(libs.plugins.android)
    alias(libs.plugins.compose)
    alias(libs.plugins.serialization)
    alias(libs.plugins.ksp)
    alias(libs.plugins.hilt)
}

val studyE2E = providers.gradleProperty("studyE2E").isPresent

if (providers.gradleProperty("studyComposeReports").isPresent) {
    composeCompiler {
        reportsDestination.set(layout.buildDirectory.dir("reports/compose"))
    }
}

android {
    if (studyE2E) {
        sourceSets.getByName("testDebug").kotlin.directories.add("src/e2e/kotlin")
    }
    namespace = "io.github.miinhho.study"
    compileSdk {
        version = release(37) { minorApiLevel = 0 }
    }
    defaultConfig {
        applicationId = "io.github.miinhho.study"
        minSdk = 26
        targetSdk = 37
        versionCode = 1
        versionName = "0.1.0"
        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
    }
    buildTypes { debug { applicationIdSuffix = ".debug" } }
    buildFeatures {
        compose = true
        buildConfig = true
    }
    testOptions.unitTests.isIncludeAndroidResources = true
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}

ksp { arg("room.schemaLocation", "$projectDir/schemas") }

// Resolve through Gradle once, before any test class starts. Keep the 200 MB
// runtime out of the app classpath and use the cached jar in place.
val robolectricSdk by configurations.creating {
    isCanBeConsumed = false
    isTransitive = false
}
val sdkJar = robolectricSdk.elements.map { it.single().asFile }

tasks.withType<Test>().configureEach {
    val sdkDir = providers.environmentVariable("ROBOLECTRIC_SDK_DIR").orNull
    val runtimeJar = sdkJar
    if (sdkDir == null) {
        inputs.file(runtimeJar).withPathSensitivity(PathSensitivity.NAME_ONLY)
        doFirst {
            systemProperty("robolectric.dependency.dir", runtimeJar.get().parent)
        }
    } else {
        inputs.dir(sdkDir)
        systemProperty("robolectric.dependency.dir", sdkDir)
    }
    inputs.dir(rootProject.file("../contracts"))
    val audit = providers.environmentVariable("STUDY_COLLECTION_AUDIT").orNull
    if (audit == null) exclude("**/SelectionAuditTest*.class")
    else inputs.files(file("$audit/raw.jsonl"), file("$audit/picks.jsonl"))
    if (studyE2E) {
        filter { includeTestsMatching("*FirebaseEmulatorTest") }
        doNotTrackState("Requires a running demo project and PC service")
    }
    inputs.property("historyLoad", providers.environmentVariable("STUDY_HISTORY_TEST").orElse("0"))
}

dependencies {
    robolectricSdk(libs.androidTestRuntime)
    implementation(libs.room.runtime)
    ksp(libs.room.compiler)
    implementation(libs.extendedIcons)
    implementation(libs.json)
    implementation(platform(libs.firebase.bom))
    implementation(libs.firebase.auth)
    implementation(libs.firebase.firestore)
    implementation(libs.firebase.messaging)
    implementation(libs.work)
    implementation(libs.playServices)
    implementation(libs.credentials.core)
    implementation(libs.credentials.play)
    implementation(libs.googleId)
    testImplementation(libs.robolectric)
    implementation(platform(libs.bom))
    implementation(libs.activity)
    implementation(libs.material)
    implementation(libs.icons)
    implementation(libs.preview)
    implementation(libs.navigation)
    implementation(libs.hilt)
    ksp(libs.compiler)
    implementation(libs.datastore)
    implementation(libs.lifecycle)
    implementation(libs.viewmodel.compose)
    implementation(libs.viewmodel.navigation)
    debugImplementation(libs.tooling)
    debugImplementation(libs.testmanifest)
    testImplementation(libs.junit)
    testImplementation(platform(libs.bom))
    testImplementation(libs.uitest)
    androidTestImplementation(platform(libs.bom))
    androidTestImplementation(libs.runner)
    androidTestImplementation(libs.uitest)
}
