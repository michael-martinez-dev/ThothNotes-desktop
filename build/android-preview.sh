#!/usr/bin/env bash
# Build a standalone ARM64 preview. No emulator, adb connection or install step.
set -euo pipefail
cd "$(dirname "$0")/.."

fail() { echo "Android preview: $*" >&2; exit 1; }
[[ "$(uname -s)-$(uname -m)" == Linux-x86_64 ]] || fail "use x86-64 Linux or WSL2"
export ANDROID_HOME="${ANDROID_HOME:-${ANDROID_SDK_ROOT:-$HOME/Android/Sdk}}"
ndk="${ANDROID_NDK_HOME:-$ANDROID_HOME/ndk/28.2.13676358}"
tools="$ndk/toolchains/llvm/prebuilt/linux-x86_64/bin"
[[ -x "$tools/aarch64-linux-android24-clang" ]] || fail "install Linux NDK 28.2.13676358 or set ANDROID_NDK_HOME"
[[ -f "$ANDROID_HOME/platforms/android-36/android.jar" ]] || fail "install platforms;android-36 under ANDROID_HOME"
[[ -x "$ANDROID_HOME/build-tools/36.0.0/apksigner" ]] || fail "install build-tools;36.0.0"
[[ -x "${JAVA_HOME:-}/bin/javac" ]] || command -v javac >/dev/null || fail "install JDK 21"
[[ "$(wails3 version 2>&1)" == v3.2.0 ]] || fail "install wails3 v3.2.0 (see README)"

# Use the Java bridge and Gradle wrapper shipped with the exact Go dependency.
# Customize a disposable copy, never the Go module cache or desktop assets.
go mod download github.com/wailsapp/wails/v3
wails=$(go list -m -f '{{.Dir}}' github.com/wailsapp/wails/v3)
template="$wails/internal/commands/build_assets/android"
[[ -f "$template/app/build.gradle" ]] || fail "missing Wails Android template"
mkdir -p bin
project=$(mktemp -d "$PWD/bin/android-preview.XXXXXXXX")
trap 'rm -rf -- "$project"' EXIT
cp -R "$template/." "$project/"
chmod -R u+w "$project"
main="$project/app/src/main"
cp build/android/ThothActivity.java "$main/java/com/wails/app/"
rm -f "$main"/res/mipmap-*/ic_launcher*.png
cp -R build/android/res/. "$main/res/"
sed -i 's/\.MainActivity"/.ThothActivity"/;s/ic_launcher_round/ic_launcher/' "$main/AndroidManifest.xml"

# Keep com.wails.app as the JNI namespace. Only change the install identity.
sed -i 's/applicationId = "com.wails.app"/applicationId = "dev.michaelmartinez.thothnotes.preview.mobile"/;s/minSdk = 21/minSdk = 24/' "$project/app/build.gradle"
sed -i "s/abiFilters 'arm64-v8a', 'x86_64'/abiFilters 'arm64-v8a'/" "$project/app/build.gradle"
grep -q 'applicationId = "dev.michaelmartinez.thothnotes.preview.mobile"' "$project/app/build.gradle" || fail "unexpected Gradle template"
sed -i 's/>Wails App</>Thoth Mobile</' "$main/res/values/strings.xml"
# An independently signed test APK can coexist with an installed preview.
if [[ "${THOTH_SIDE_BY_SIDE:-0}" == 1 ]]; then
    sed -i '/applicationId = /a\        applicationIdSuffix = ".test"' "$project/app/build.gradle"
    sed -i 's/>Thoth Mobile</>Thoth Mobile Test</' "$main/res/values/strings.xml"
fi
# Only keep the network permissions required by WebView and the connectivity listener.
sed -i '/<uses-permission/{ /android.permission.INTERNET"/b; /android.permission.ACCESS_NETWORK_STATE"/b; d; }
    /<queries>/,/<\/queries>/d
    /<service$/,/\/>/d
    s/android:allowBackup="true"/android:allowBackup="false"/' "$main/AndroidManifest.xml"
# AndroidX would otherwise add these back during manifest merging.
sed -i '/<application$/i\    <uses-permission android:name="android.permission.USE_BIOMETRIC" tools:node="remove" />\n    <uses-permission android:name="android.permission.USE_FINGERPRINT" tools:node="remove" />' "$main/AndroidManifest.xml"
echo 'distributionSha256Sum=72f44c9f8ebcb1af43838f45ee5c4aa9c5444898b3468ab3f4af7b6076c5bc3f' >> "$project/gradle/wrapper/gradle-wrapper.properties"

wails3 android overlay:gen -out "$project/overlay.json" -config build/config.yml
(
    export GOOS=android GOARCH=arm64 CGO_ENABLED=1
    export CC="$tools/aarch64-linux-android24-clang" CXX="$tools/aarch64-linux-android24-clang++"
    wails3 generate bindings -ts -i -clean=true -f '-tags production,android'
    npm --prefix frontend run build
    mkdir -p "$main/jniLibs/arm64-v8a"
    go build -buildmode=c-shared -overlay "$project/overlay.json" -tags production,android \
        -trimpath -buildvcs=false -ldflags="-w -s" -o "$main/jniLibs/arm64-v8a/libwails.so" .
)
(cd "$project" && sh gradlew --no-daemon :app:assembleDebug)
apk="$project/app/build/outputs/apk/debug/app-debug.apk"
"$ANDROID_HOME/build-tools/36.0.0/apksigner" verify "$apk"
output=bin/Thoth-Mobile-arm64.apk
if [[ "${THOTH_SIDE_BY_SIDE:-0}" == 1 ]]; then output=bin/Thoth-Mobile-Test-arm64.apk; fi
cp "$apk" "$output"
echo "Built $output"
