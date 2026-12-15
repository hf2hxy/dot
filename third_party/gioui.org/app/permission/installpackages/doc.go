// SPDX-License-Identifier: Unlicense OR MIT

/*
Package installpackages asks for the permission to install packages, so an
app can install its own updates (added for dot!).

# Android

The following entry will be added to AndroidManifest.xml (by a gogio that
knows it: dot!'s, in android_tab/gogio):

	<uses-permission android:name="android.permission.REQUEST_INSTALL_PACKAGES"/>

The user still confirms every install, and allows "Install unknown apps"
for the app once.
*/
package installpackages
