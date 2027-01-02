import java.net.URI
import java.security.MessageDigest

plugins {
    alias(libs.plugins.android)
    alias(libs.plugins.compose)
    alias(libs.plugins.serialization)
    alias(libs.plugins.ksp)
    alias(libs.plugins.hilt)
    alias(libs.plugins.crashlytics)
    alias(libs.plugins.aboutLibraries)
}

val privateDistribution = providers.gradleProperty("studyDistribution")
    .map { it.toBooleanStrict() }.getOrElse(false)
val posthogToken = providers.environmentVariable("STUDY_POSTHOG_TOKEN").orNull.orEmpty()
    .takeIf { privateDistribution && it.matches(Regex("phc_[a-zA-Z0-9_-]+")) }.orEmpty()
val posthogHost = providers.environmentVariable("STUDY_POSTHOG_HOST").orNull
    ?.takeIf { privateDistribution && it.matches(Regex("https://us[.]i[.]posthog[.]com")) }.orEmpty()
val studyE2E = providers.gradleProperty("studyE2E").isPresent

if (providers.gradleProperty("studyComposeReports").isPresent) {
    composeCompiler {
        reportsDestination.set(layout.buildDirectory.dir("reports/compose"))
    }
}

android {
    sourceSets.getByName("main").resources.directories.add("../../backend/internal/grammar/resources")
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
        buildConfigField("String", "POSTHOG_TOKEN", "\"$posthogToken\"")
        buildConfigField("String", "POSTHOG_HOST", "\"$posthogHost\"")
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

// The APK needs only single-character glosses. Keep both the pinned sources
// and the generated dictionary outside version control.
abstract class PrepareKanji : DefaultTask() {
    @get:OutputDirectory abstract val assets: DirectoryProperty
    @get:LocalState abstract val cache: DirectoryProperty
    @get:Internal abstract val offline: Property<Boolean>

    private fun source(path: String, sha: String): String {
        val file = cache.file(sha).get().asFile
        fun valid(bytes: ByteArray) = MessageDigest.getInstance("SHA-256").digest(bytes)
            .joinToString("") { "%02X".format(it) } == sha
        if (file.isFile && valid(file.readBytes())) return file.readText()
        check(!offline.get()) { "Build once online to cache $path" }
        val connection = URI("https://raw.githubusercontent.com/$path").toURL().openConnection()
        connection.connectTimeout = 15_000
        connection.readTimeout = 60_000
        val bytes = connection.getInputStream().use { it.readBytes() }
        check(valid(bytes)) { "Unexpected dictionary content at $path" }
        file.parentFile.mkdirs()
        file.writeBytes(bytes)
        return bytes.toString(Charsets.UTF_8)
    }

    @TaskAction fun generate() {
        val hanja = source("libhangul/libhangul/7aa71a1477093f8e26598e702bb74a08d880bf51/data/hanja/hanja.txt",
            "B1004034589F1357DAAEA3534A6136F6B5EF825AFA8779886B20F0B7908BBE3B")
        val opencc = "BYVoid/OpenCC/85cd9bb77114a9457f16e9cfddc2cb2cce7d96d9"
        val variants = source("$opencc/data/dictionary/JPShinjitaiCharacters.txt",
            "12CEC7250B873EF52B36D8F92218D4F92C0AAF5D8CD7C58FE42D9785BDCDC43A")
        val license = source("$opencc/LICENSE",
            "B534E465949558EEC2597B04F5092B5E161236A68DFBFD04D547592AC3964308")
        val glosses = sortedMapOf<String, MutableSet<String>>()
        for (line in hanja.lineSequence()) {
            val fields = line.split(':', limit = 3)
            if (fields.size != 3 || fields[2].isBlank() || fields[1].codePointCount(0, fields[1].length) != 1) continue
            glosses.getOrPut(fields[1]) { linkedSetOf() }.add(fields[2])
        }
        val originals = glosses.toMap()
        for (line in variants.lineSequence()) {
            if ('\t' !in line || line.startsWith('#')) continue
            val glyph = line.substringBefore('\t')
            // A shinjitai may collapse several characters or coincide with another hanja.
            val readings = linkedSetOf<String>()
            for (original in line.substringAfter('\t').split(' ')) {
                originals[original]?.forEach { readings.add(if (original == glyph) it else "$original $it") }
            }
            if (readings.isNotEmpty()) {
                originals[glyph]?.let { readings.addAll(it) }
                glosses[glyph] = readings
            }
        }
        val dir = assets.get().asFile.apply { mkdirs() }
        dir.resolve("kanji.tsv").bufferedWriter().use { out ->
            glosses.forEach { (glyph, meanings) -> out.write("$glyph\t${meanings.joinToString(" · ")}\n") }
        }
        val unicode = "unicode-org/unicodetools/243a758f24ad7d9a900235c580d3ac97de8668e8"
        val japanese = source("$unicode/unicodetools/data/ucd/17.0.0/Unihan/kJapanese.txt",
            "18238D3E59EA3AADEB478F45CDB3EE1DD2B4B61E776A7C2E976DCDAB5E897362")
        val unicodeLicense = source("$unicode/LICENSE",
            "FE5C62B543E287981DB198F2ACFA0CA732D12591A1024536DC8FD85DACD77104")
        dir.resolve("kanji-readings.tsv").bufferedWriter().use { out ->
            for (line in japanese.lineSequence().filter { it.isNotBlank() }) {
                val (range, kana) = line.split('\t')
                for (point in range.substringBefore("..").toInt(16)..range.substringAfter("..").toInt(16)) {
                    out.write("${String(Character.toChars(point))}\t$kana\n")
                }
            }
        }
        val notice = hanja.lineSequence().takeWhile { it.startsWith('#') }.joinToString("\n") { it.removePrefix("# ") }
        dir.resolve("kanji-notices.txt").writeText(
            "libhangul hanja.txt · single characters extracted\n$notice\n\n" +
                "OpenCC JPShinjitaiCharacters.txt · mapped Japanese variants to Korean glosses\n$license\n\n" +
                "Unicode 17.0.0 Unihan · kJapanese (expanded ranges)\n$unicodeLicense",
        )
    }
}

val prepareKanji = tasks.register<PrepareKanji>("prepareKanji") {
    assets.set(layout.buildDirectory.dir("generated/kanji"))
    cache.set(rootProject.layout.projectDirectory.dir(".gradle/kanji"))
    offline.set(gradle.startParameter.isOffline)
}
androidComponents.onVariants { it.sources.assets?.addGeneratedSourceDirectory(prepareKanji, PrepareKanji::assets) }

ksp { arg("room.schemaLocation", "$projectDir/schemas") }
// Both variants export the same Room snapshot. Don't read a half-written new version.
tasks.matching { it.name == "kspReleaseKotlin" }.configureEach { mustRunAfter("kspDebugKotlin") }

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
    implementation("com.squareup.okhttp3:okhttp:4.12.1")
    implementation("com.posthog:posthog-android:4.7.1")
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
