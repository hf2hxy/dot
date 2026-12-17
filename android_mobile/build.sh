#!/bin/sh
# Builds xynote for Android phones: android_mobile/build/xynote-android-mobile.apk
#
#   ./android_mobile/build.sh                     # arm64 (almost every phone)
#   ARCH=arm64,amd64 ./android_mobile/build.sh    # also the x86-64 emulator
#
# Signing: every release must be signed with the same key, or Android won't
# install it as an update. Give the release key with
#   DOT_ANDROID_KEYSTORE=~/.dot-android/dot-release.jks
#   DOT_ANDROID_KEYSTORE_PASS=…   (or the file ~/.dot-android/keystore-password)
# It is found there by default. Without one, the APK gets a throwaway key: fine
# to try, but it can't be updated by a release later.
#
# Needs: Go, Java 17+ and the Android SDK with build-tools 35+, a platform and
# the NDK, e.g.
#   sdkmanager "platform-tools" "platforms;android-34" "build-tools;35.0.0" "ndk;27.2.12479018"
# ANDROID_HOME defaults to ~/Library/Android/sdk (macOS) or ~/Android/Sdk.
#
# Install on a tablet with USB debugging on:
#   adb install -r android_mobile/build/xynote-android-mobile.apk
set -eu
cd "$(dirname "$0")/.."
VERSION=${VERSION:-$(git describe --tags --abbrev=0 2>/dev/null | sed 's/^v//')}
VERSION=${VERSION:-0.0.1}
ARCH=${ARCH:-arm64}
if [ -z "${ANDROID_HOME:-}" ]; then
	for d in "$HOME/Library/Android/sdk" "$HOME/Android/Sdk"; do
		[ -d "$d" ] && ANDROID_HOME=$d && break
	done
fi
export ANDROID_HOME
if [ -z "${ANDROID_NDK_ROOT:-}" ] && [ -d "$ANDROID_HOME/ndk" ]; then
	ANDROID_NDK_ROOT="$ANDROID_HOME/ndk/$(ls "$ANDROID_HOME/ndk" | sort -V | tail -1)"
fi
export ANDROID_NDK_ROOT
platform=$(ls -d "$ANDROID_HOME"/platforms/android-* | sort -V | tail -1)
mkdir -p android_mobile/build

# The Java helper that hands an update to Android's installer, as a jar in
# the main package's folder (gogio adds jars it finds there to the app).
jdir=$(mktemp -d)
javac -nowarn --release 11 -classpath "$platform/android.jar" -d "$jdir" android_mobile/java/app/dot/*.java
jar cf android_mobile/installer.jar -C "$jdir" .
rm -rf "$jdir"

# gogio with one addition: the install-packages permission (see gogio/permission.go).
(cd android_tab/gogio && go build -o ../../android_mobile/build/gogio .) # the tablet's gogio, the same tool

# Signing.
key=${DOT_ANDROID_KEYSTORE:-$HOME/.dot-android/dot-release.jks}
sign=""
if [ -f "$key" ]; then
	if [ -z "${DOT_ANDROID_KEYSTORE_PASS:-}" ] && [ -f "$(dirname "$key")/keystore-password" ]; then
		DOT_ANDROID_KEYSTORE_PASS=$(cat "$(dirname "$key")/keystore-password")
	fi
	export GOGIO_SIGNPASS="$DOT_ANDROID_KEYSTORE_PASS"
	sign="-signkey $key"
elif [ -n "${DOT_ANDROID_REQUIRE_KEY:-}" ]; then
	echo "No release key at $key, and one is required (a release must be updatable)." >&2
	exit 1
else
	echo "No release key at $key: signing with a throwaway key (can't be updated later)." >&2
fi

# Android's version code: 0.15.2 → 1502.
IFS=. read -r major minor patch <<V
$VERSION
V
code=$((major * 10000 + minor * 100 + ${patch:-0}))
# shellcheck disable=SC2086 # $sign is two words or none
android_mobile/build/gogio -target android -arch "$ARCH" -minsdk 28 -targetsdk 34 \
	-name "dot" -appid app.dot.mobile -version "$VERSION.$code" $sign \
	-icon android_mobile/appicon.png \
	-ldflags "-s -w -checklinkname=0 -X dot/android_mobile/update.Version=$VERSION" \
	-o android_mobile/build/xynote-android-mobile.apk ./android_mobile
echo "Built android_mobile/build/xynote-android-mobile.apk ($(du -h android_mobile/build/xynote-android-mobile.apk | cut -f1), $ARCH, v$VERSION)"
