import java.util.Properties
import org.gradle.api.DefaultTask
import org.gradle.api.file.ConfigurableFileCollection
import org.gradle.api.file.DirectoryProperty
import org.gradle.api.provider.MapProperty
import org.gradle.api.provider.Property
import org.gradle.api.tasks.Input
import org.gradle.api.tasks.InputDirectory
import org.gradle.api.tasks.InputFiles
import org.gradle.api.tasks.Internal
import org.gradle.api.tasks.OutputFiles
import org.gradle.api.tasks.PathSensitive
import org.gradle.api.tasks.PathSensitivity
import org.gradle.api.tasks.TaskAction

plugins {
    alias(libs.plugins.android.application)
}

val appVersionName = "0.1.0"
val appVersionCode = 1

// Release signing is optional. Put AGENT_HARNESS_KEYSTORE_FILE,
// AGENT_HARNESS_KEYSTORE_PASSWORD, AGENT_HARNESS_KEY_ALIAS, and
// AGENT_HARNESS_KEY_PASSWORD in android/keystore.properties or ~/.gradle/gradle.properties.
val signingProps = Properties().apply {
    val file = rootProject.file("keystore.properties")
    if (file.exists()) file.inputStream().use { load(it) }
}
fun signingValue(key: String): String? =
    signingProps.getProperty(key) ?: providers.gradleProperty(key).orNull
val releaseStoreFile = signingValue("AGENT_HARNESS_KEYSTORE_FILE")

android {
    namespace = "com.bacalderonmorales.agentharness"
    compileSdk = 36

    defaultConfig {
        applicationId = "com.bacalderonmorales.agentharness"
        minSdk = 26
        targetSdk = 36
        versionCode = appVersionCode
        versionName = appVersionName
    }

    signingConfigs {
        if (releaseStoreFile != null) {
            create("release") {
                storeFile = rootProject.file(releaseStoreFile)
                storePassword = signingValue("AGENT_HARNESS_KEYSTORE_PASSWORD")
                keyAlias = signingValue("AGENT_HARNESS_KEY_ALIAS")
                keyPassword = signingValue("AGENT_HARNESS_KEY_PASSWORD")
            }
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = false
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            if (releaseStoreFile != null) {
                signingConfig = signingConfigs.getByName("release")
            }
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    buildFeatures {
        buildConfig = false
        compose = false
    }

    packaging {
        jniLibs {
            // Extract libagent-harness.so so the app can execute it directly.
            useLegacyPackaging = true
        }
    }
}

kotlin {
    jvmToolchain(17)
}

dependencies {
    implementation(libs.androidx.core.ktx)
}

/** Cross-compiles cmd/agent-harness for Android and writes jniLibs payloads. */
abstract class BuildGoBinariesTask : DefaultTask() {
    @get:InputDirectory
    @get:PathSensitive(PathSensitivity.RELATIVE)
    abstract val cmdDir: DirectoryProperty

    @get:InputDirectory
    @get:PathSensitive(PathSensitivity.RELATIVE)
    abstract val internalDir: DirectoryProperty

    @get:InputFiles
    @get:PathSensitive(PathSensitivity.RELATIVE)
    abstract val moduleFiles: ConfigurableFileCollection

    @get:Internal
    abstract val repoDir: DirectoryProperty

    @get:Internal
    abstract val jniLibsDir: DirectoryProperty

    @get:Input
    abstract val abis: MapProperty<String, String>

    @get:Input
    abstract val cgoEnabled: Property<Boolean>

    @get:Input
    abstract val ccByArch: MapProperty<String, String>

    @get:OutputFiles
    abstract val binaryFiles: ConfigurableFileCollection

    @TaskAction
    fun build() {
        val root = repoDir.get().asFile
        val libsDir = jniLibsDir.get().asFile
        val cgo = cgoEnabled.get()
        val compilers = ccByArch.get()
        abis.get().forEach { (abi, arch) ->
            val out = libsDir.resolve("$abi/libagent-harness.so")
            out.parentFile.mkdirs()
            val args = listOf(
                "go", "build", "-trimpath", "-ldflags", "-s -w",
                "-o", out.absolutePath, "./cmd/agent-harness",
            )
            val pb = ProcessBuilder(args)
            pb.directory(root)
            val env = pb.environment()
            env["GOOS"] = "android"
            env["GOARCH"] = arch
            if (cgo) {
                env["CGO_ENABLED"] = "1"
                env["CC"] = compilers.getValue(arch)
            } else {
                env["CGO_ENABLED"] = "0"
            }
            pb.inheritIO()
            val code = pb.start().waitFor()
            if (code != 0) error("go build failed for $abi (exit $code)")
            if (!out.exists() || out.length() == 0L) error("go build produced no binary for $abi")
        }
    }
}

fun ndkHostTag(): String {
    val os = System.getProperty("os.name").lowercase()
    return when {
        os.contains("mac") || os.contains("darwin") -> "darwin-x86_64"
        os.contains("windows") -> "windows-x86_64"
        else -> "linux-x86_64"
    }
}

fun ndkTriple(arch: String): String = when (arch) {
    "arm64" -> "aarch64-linux-android"
    "amd64" -> "x86_64-linux-android"
    else -> error("unsupported Go arch $arch")
}

fun findNdkDir(): File? {
    val fromEnv = System.getenv("ANDROID_NDK_HOME") ?: System.getenv("ANDROID_NDK_ROOT")
    if (!fromEnv.isNullOrBlank() && File(fromEnv).isDirectory) return File(fromEnv)
    val localProps = Properties().apply {
        val file = rootProject.file("local.properties")
        if (file.exists()) file.inputStream().use { load(it) }
    }
    val sdkCandidates = listOfNotNull(
        localProps.getProperty("sdk.dir"),
        System.getenv("ANDROID_HOME"),
        System.getenv("ANDROID_SDK_ROOT"),
        File(System.getProperty("user.home"), "Android/Sdk").absolutePath,
    )
    for (candidate in sdkCandidates) {
        val ndkRoot = File(candidate, "ndk")
        val newest = ndkRoot.listFiles()?.filter { it.isDirectory }?.maxByOrNull { it.name }
        if (newest != null) return newest
    }
    return null
}

val repoRoot = rootProject.projectDir.parentFile
val goAbis = linkedMapOf("arm64-v8a" to "arm64", "x86_64" to "amd64")
val androidApi = 26
val ndkDir = findNdkDir()
val ndkClangDir = ndkDir?.let { File(it, "toolchains/llvm/prebuilt/${ndkHostTag()}/bin") }
val useCgo = ndkClangDir != null && File(ndkClangDir, "${ndkTriple("arm64")}$androidApi-clang").exists()
val goCcByArch = goAbis.values.associateWith { arch ->
    File(ndkClangDir, "${ndkTriple(arch)}$androidApi-clang").absolutePath
}
if (!useCgo) {
    logger.warn("Android NDK not found; Go binaries will be pure Go (DNS lookups may not work on device).")
}

val buildGoBinaries = tasks.register<BuildGoBinariesTask>("buildGoBinaries") {
    group = "build"
    description = "Cross-compiles the Agent Harness server for Android ABIs"
    cmdDir.set(repoRoot.resolve("cmd"))
    internalDir.set(repoRoot.resolve("internal"))
    moduleFiles.from(repoRoot.resolve("go.mod"), repoRoot.resolve("go.sum"))
    repoDir.set(repoRoot)
    jniLibsDir.set(rootProject.file("src/main/jniLibs"))
    abis.set(goAbis)
    cgoEnabled.set(useCgo)
    ccByArch.set(goCcByArch)
    binaryFiles.from(goAbis.keys.map { rootProject.file("src/main/jniLibs/$it/libagent-harness.so") })
}

tasks.named("preBuild") {
    dependsOn(buildGoBinaries)
}
