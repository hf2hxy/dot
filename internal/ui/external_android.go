//go:build android

package ui

import (
	"log"
	"strings"

	"gioui.org/app"
	"git.wow.st/gmp/jni"
)

// openOnAndroid opens a web link in the browser, through app.dot.Links (in
// the app's java/ folder), which catches anything Android throws. Files and
// folders have no such place to open on Android, so those are left alone.
// Nothing here may take the app down: a failure is logged, not a crash.
func openOnAndroid(target string) bool {
	if !strings.HasPrefix(target, "http://") && !strings.HasPrefix(target, "https://") {
		return true
	}
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("open %s: %v", target, r)
			}
		}()
		err := jni.Do(jni.JVMFor(app.JavaVM()), func(env jni.Env) error {
			ctx := jni.Object(app.AppContext())
			// The app's own class loader: a Go thread's default one can't
			// see the app's classes.
			cls, err := jni.LoadClass(env, jni.ClassLoaderFor(env, ctx), "app.dot.Links")
			if err != nil {
				return err
			}
			m := jni.GetStaticMethodID(env, cls, "open", "(Landroid/content/Context;Ljava/lang/String;)Z")
			_, err = jni.CallStaticBooleanMethod(env, cls, m, jni.Value(ctx), jni.Value(jni.JavaString(env, target)))
			return err
		})
		if err != nil {
			log.Printf("open %s: %v", target, err)
		}
	}()
	return true
}
