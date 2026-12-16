package dev.owenewans.afk;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.Intent;
import android.content.SharedPreferences;
import android.graphics.Color;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.view.Gravity;
import android.view.View;
import android.view.WindowInsets;
import android.webkit.JavascriptInterface;
import android.webkit.WebResourceError;
import android.webkit.WebResourceRequest;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.Button;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import android.widget.TextView;
import android.widget.Toast;

/** The whole app: afk's web client in a WebView, plus pairing. */
public class MainActivity extends Activity {
    private static final int SCAN = 1;
    private static final int GROUND = Color.rgb(22, 22, 22);

    private WebView web;
    private LinearLayout panel;
    private TextView message;
    private Button retry;
    private boolean failed;

    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);

        FrameLayout root = new FrameLayout(this);
        root.setBackgroundColor(GROUND);
        root.setOnApplyWindowInsetsListener((v, insets) -> {
            if (Build.VERSION.SDK_INT >= 30) {
                android.graphics.Insets i = insets.getInsets(WindowInsets.Type.systemBars() | WindowInsets.Type.displayCutout() | WindowInsets.Type.ime());
                v.setPadding(i.left, i.top, i.right, i.bottom);
            } else {
                v.setPadding(insets.getSystemWindowInsetLeft(), insets.getSystemWindowInsetTop(), insets.getSystemWindowInsetRight(), insets.getSystemWindowInsetBottom());
            }
            return insets;
        });

        web = new WebView(this);
        web.setBackgroundColor(GROUND);
        WebSettings s = web.getSettings();
        s.setJavaScriptEnabled(true);
        s.setDomStorageEnabled(true);
        s.setAllowFileAccess(false);
        s.setAllowContentAccess(false);
        web.addJavascriptInterface(new Object() {
            @JavascriptInterface
            public void scan() {
                runOnUiThread(MainActivity.this::scan);
            }
        }, "afkAndroid");
        web.setWebViewClient(new WebViewClient() {
            @Override
            public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest req) {
                Uri u = req.getUrl();
                if ("127.0.0.1".equals(u.getHost()) && u.getPort() == Proxy.PORT) return false;
                if ("https".equals(u.getScheme()) || "http".equals(u.getScheme())) {
                    startActivity(new Intent(Intent.ACTION_VIEW, u));
                }
                return true;
            }

            @Override
            public void onReceivedError(WebView view, WebResourceRequest req, WebResourceError error) {
                if (req.isForMainFrame()) {
                    failed = true;
                    show("No connection");
                }
            }

            @Override
            public void onPageFinished(WebView view, String url) {
                if (!failed && url.startsWith("http://127.0.0.1")) {
                    panel.setVisibility(View.GONE);
                    web.setVisibility(View.VISIBLE);
                }
            }
        });
        root.addView(web, new FrameLayout.LayoutParams(-1, -1));

        panel = new LinearLayout(this);
        panel.setOrientation(LinearLayout.VERTICAL);
        panel.setGravity(Gravity.CENTER);
        message = new TextView(this);
        message.setTextColor(Color.rgb(180, 180, 180));
        message.setGravity(Gravity.CENTER);
        message.setPadding(0, 0, 0, 32);
        panel.addView(message);
        retry = new Button(this);
        retry.setText("Reconnect");
        retry.setAllCaps(false);
        retry.setOnClickListener(v -> open());
        panel.addView(retry, new LinearLayout.LayoutParams(-2, -2));
        Button scan = new Button(this);
        scan.setText("Scan code");
        scan.setAllCaps(false);
        scan.setOnClickListener(v -> scan());
        panel.addView(scan, new LinearLayout.LayoutParams(-2, -2));
        root.addView(panel, new FrameLayout.LayoutParams(-1, -1));

        setContentView(root);
        open();
        fromIntent(getIntent());
    }

    private SharedPreferences prefs() {
        return getSharedPreferences("pair", MODE_PRIVATE);
    }

    private void show(String text) {
        message.setText(text);
        retry.setVisibility(prefs().contains("t") ? View.VISIBLE : View.GONE);
        web.setVisibility(View.INVISIBLE);
        panel.setVisibility(View.VISIBLE);
    }

    private void open() {
        SharedPreferences p = prefs();
        if (!p.contains("t")) {
            show("Turn on Phone in afk on your computer");
            return;
        }
        try {
            Proxy.get().target(p.getString("h", ""), p.getInt("p", 7718), p.getString("f", ""));
        } catch (Exception e) {
            show(String.valueOf(e));
            return;
        }
        failed = false;
        panel.setVisibility(View.GONE);
        web.setVisibility(View.VISIBLE);
        web.loadUrl("http://127.0.0.1:" + Proxy.PORT + "/#token=" + p.getString("t", ""));
    }

    private void scan() {
        startActivityForResult(new Intent(this, ScanActivity.class), SCAN);
    }

    @Override
    protected void onActivityResult(int request, int result, Intent data) {
        if (request == SCAN && result == RESULT_OK && data != null) {
            pair(Uri.parse(data.getStringExtra("link")));
        }
    }

    @Override
    protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        fromIntent(intent);
    }

    // A link can come from any app or page, so unlike a scan it has to be confirmed.
    private void fromIntent(Intent intent) {
        Uri u = intent == null ? null : intent.getData();
        if (u == null || !"afk".equals(u.getScheme())) return;
        intent.setData(null);
        new AlertDialog.Builder(this)
                .setTitle("Connect to this computer?")
                .setMessage(u.getQueryParameter("h"))
                .setPositiveButton("Connect", (d, w) -> pair(u))
                .setNegativeButton("Cancel", null)
                .show();
    }

    private void pair(Uri u) {
        String h = u.getQueryParameter("h"), t = u.getQueryParameter("t"), f = u.getQueryParameter("f");
        int port;
        try {
            port = Integer.parseInt(String.valueOf(u.getQueryParameter("p")));
        } catch (NumberFormatException e) {
            port = 0;
        }
        if (h == null || h.isEmpty() || port <= 0 || port > 65535
                || t == null || !t.matches("[0-9a-f]{32,}") || f == null || !f.matches("[0-9a-f]{64}")) {
            Toast.makeText(this, "Not an afk code", Toast.LENGTH_LONG).show();
            return;
        }
        prefs().edit().putString("h", h).putInt("p", port).putString("t", t).putString("f", f).apply();
        web.loadUrl("about:blank");
        web.postDelayed(this::open, 150);
    }
}
