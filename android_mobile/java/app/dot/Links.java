package app.dot;

import android.content.Context;
import android.content.Intent;
import android.net.Uri;

// Opens a web link in the browser, for dot! (Google sign-in, GitHub, the
// release page). Called from Go (ui/external_android.go); never throws, so
// a link that can't be opened can't take the app down with it.
public final class Links {
	public static boolean open(Context ctx, String url) {
		try {
			Intent i = new Intent(Intent.ACTION_VIEW, Uri.parse(url));
			i.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
			ctx.getApplicationContext().startActivity(i);
			return true;
		} catch (Throwable t) {
			return false;
		}
	}
}
