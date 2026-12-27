plugins {
    alias(libs.plugins.android)
    alias(libs.plugins.compose)
    alias(libs.plugins.serialization)
    alias(libs.plugins.ksp)
    alias(libs.plugins.hilt)
}

android {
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

tasks.withType<Test>().configureEach {
    providers.environmentVariable("ROBOLECTRIC_SDK_DIR").orNull?.let { sdkDir ->
        inputs.dir(sdkDir)
        systemProperty("robolectric.dependency.dir", sdkDir)
    }
    inputs.dir(rootProject.file("../contracts"))
    inputs.file(rootProject.file("../backend/internal/lesson/categories.txt"))
    val audit = providers.environmentVariable("STUDY_COLLECTION_AUDIT").orNull
    if (audit == null) exclude("**/SelectionAuditTest*.class")
    else inputs.files(file("$audit/raw.jsonl"), file("$audit/picks.jsonl"))
    // Emulator and PC state can change independently of the Gradle inputs.
    val sdk = providers.environmentVariable("STUDY_SDK_TEST").orNull == "1"
    val pc = providers.environmentVariable("STUDY_PC_TEST").orNull == "1"
    if (!sdk) exclude("**/FirebaseEmulatorTest.class")
    val history = providers.environmentVariable("STUDY_HISTORY_TEST").orNull == "1"
    if (sdk || pc || history) doNotTrackState("Exercises local services, history load or a private dictionary")
}

dependencies {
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
    debugImplementation(libs.tooling)
    debugImplementation(libs.testmanifest)
    testImplementation(libs.junit)
    testImplementation(platform(libs.bom))
    testImplementation(libs.uitest)
    androidTestImplementation(platform(libs.bom))
    androidTestImplementation(libs.runner)
    androidTestImplementation(libs.uitest)
}
