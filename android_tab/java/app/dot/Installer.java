package app.dot;

import android.app.PendingIntent;
import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.content.pm.PackageInstaller;
import android.os.Build;

import java.io.File;
import java.io.FileInputStream;
import java.io.InputStream;
import java.io.OutputStream;

// Installs an update of dot! that the app has downloaded: the APK goes into
// a PackageInstaller session, and Android asks the user to confirm ("Do you
// want to update this app?"). Called from Go (internal/update/install_android.go).
public final class Installer {
	private static final String ACTION = "app.dot.INSTALL_STATUS";
	private static boolean listening;

	public static void install(Context ctx, String path) throws Exception {
		Context app = ctx.getApplicationContext();
		listen(app);
		PackageInstaller pi = app.getPackageManager().getPackageInstaller();
		PackageInstaller.SessionParams params =
				new PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL);
		params.setAppPackageName(app.getPackageName());
		int id = pi.createSession(params);
		PackageInstaller.Session session = pi.openSession(id);
		try {
			File apk = new File(path);
			try (InputStream in = new FileInputStream(apk);
					OutputStream out = session.openWrite("dot.apk", 0, apk.length())) {
				byte[] buf = new byte[1 << 16];
				int n;
				while ((n = in.read(buf)) > 0) {
					out.write(buf, 0, n);
				}
				session.fsync(out);
			}
			Intent status = new Intent(ACTION).setPackage(app.getPackageName());
			int flags = PendingIntent.FLAG_UPDATE_CURRENT;
			if (Build.VERSION.SDK_INT >= 31) {
				flags |= PendingIntent.FLAG_MUTABLE; // the system adds the status to it
			}
			session.commit(PendingIntent.getBroadcast(app, id, status, flags).getIntentSender());
		} finally {
			session.close();
		}
	}

	// listen shows Android's confirmation when the install asks for it.
	private static synchronized void listen(Context app) {
		if (listening) {
			return;
		}
		listening = true;
		BroadcastReceiver r = new BroadcastReceiver() {
			@Override public void onReceive(Context c, Intent intent) {
				int status = intent.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE);
				if (status != PackageInstaller.STATUS_PENDING_USER_ACTION) {
					return;
				}
				Intent confirm = intent.getParcelableExtra(Intent.EXTRA_INTENT);
				if (confirm != null) {
					confirm.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
					c.startActivity(confirm);
				}
			}
		};
		IntentFilter f = new IntentFilter(ACTION);
		if (Build.VERSION.SDK_INT >= 33) {
			app.registerReceiver(r, f, Context.RECEIVER_NOT_EXPORTED);
		} else {
			app.registerReceiver(r, f);
		}
	}
}
