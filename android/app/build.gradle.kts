plugins {
    alias(libs.plugins.android)
    alias(libs.plugins.compose)
    alias(libs.plugins.serialization)
    alias(libs.plugins.ksp)
    alias(libs.plugins.hilt)
    alias(libs.plugins.crashlytics)
}

val privateDistribution = providers.gradleProperty("studyDistribution")
    .map { it.toBooleanStrict() }.getOrElse(false)
val studyE2E = providers.gradleProperty("studyE2E").isPresent

if (providers.gradleProperty("studyComposeReports").isPresent) {
    composeCompiler {
        reportsDestination.set(layout.buildDirectory.dir("reports/compose"))
    }
}

android {
    // Robolectric reads Room's migration fixtures via the target APK's AssetManager.
    sourceSets.getByName("debug").assets.directories.add("schemas")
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
        val release = providers.gradleProperty("studyVersion").orNull
        versionName = release ?: "0.1.0"
        versionCode = if (release == null) 1 else {
            val parts = release.split('.')
            require(parts.size == 3 && parts.all { it.matches(Regex("0|[1-9][0-9]{0,2}")) }) {
                "Expected a release version like 1.2.3 (each component 0..999)"
            }
            parts.fold(0) { code, part -> code * 1000 + part.toInt() }.also {
                require(it > 0) { "Version 0.0.0 cannot be distributed" }
            }
        }
        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
    }
    buildTypes {
        debug {
            applicationIdSuffix = ".debug"
            buildConfigField("boolean", "PRIVATE_DISTRIBUTION", "false")
            manifestPlaceholders["crashReporting"] = false
        }
        release {
            buildConfigField("boolean", "PRIVATE_DISTRIBUTION", privateDistribution.toString())
            manifestPlaceholders["crashReporting"] = privateDistribution
        }
    }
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
val robolectricSdk = configurations.create("robolectricSdk") {
    isCanBeConsumed = false
    isTransitive = false
}

tasks.withType<Test>().configureEach {
    val sdkDir = providers.environmentVariable("ROBOLECTRIC_SDK_DIR").orNull
    if (sdkDir == null) {
        val runtimeJar = robolectricSdk.elements.map { it.single().asFile }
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
    releaseImplementation(libs.firebase.crashlytics)
    implementation(libs.distribution.api)
    if (privateDistribution) releaseImplementation(libs.distribution.sdk)
    implementation(libs.work)
    implementation(libs.playServices)
    implementation(libs.credentials.core)
    implementation(libs.credentials.play)
    implementation(libs.googleId)
    testImplementation(libs.robolectric)
    add("testDebugImplementation", libs.room.testing)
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
