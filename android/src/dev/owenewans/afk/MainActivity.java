package dev.owenewans.afk;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.ActivityNotFoundException;
import android.content.ClipData;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.content.res.ColorStateList;
import android.graphics.Color;
import android.graphics.drawable.GradientDrawable;
import android.graphics.drawable.RippleDrawable;
import android.net.ConnectivityManager;
import android.net.Network;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.view.Gravity;
import android.view.View;
import android.view.Window;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.webkit.JavascriptInterface;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceError;
import android.webkit.WebResourceRequest;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.Button;
import android.widget.FrameLayout;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.TextView;
import android.widget.Toast;

/** The whole app: afk's web client in a WebView, plus pairing. */
public class MainActivity extends Activity {
    private static final int SCAN = 1;
    private static final int PICK = 2;
    private static final int GROUND = Color.rgb(22, 22, 22);

    private FrameLayout root;
    private WebView web;
    private FrameLayout panel;
    private volatile String safe = "0,0";
    private TextView message;
    private Button retry;
    private boolean failed;
    private boolean loaded;
    private int loadSeq;
    private ValueCallback<Uri[]> picking;
    private ConnectivityManager cm;
    private ConnectivityManager.NetworkCallback netCallback;

    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);

        edgeToEdge();
        root = new FrameLayout(this);
        root.setBackgroundColor(GROUND);
        root.setOnApplyWindowInsetsListener((v, insets) -> {
            int left, top, right, bars, keyboard;
            if (Build.VERSION.SDK_INT >= 30) {
                android.graphics.Insets b = insets.getInsets(WindowInsets.Type.systemBars() | WindowInsets.Type.displayCutout());
                left = b.left;
                top = b.top;
                right = b.right;
                bars = b.bottom;
                keyboard = insets.getInsets(WindowInsets.Type.ime()).bottom;
            } else {
                left = insets.getSystemWindowInsetLeft();
                top = insets.getSystemWindowInsetTop();
                right = insets.getSystemWindowInsetRight();
                bars = insets.getStableInsetBottom();
                keyboard = insets.getSystemWindowInsetBottom();
            }
            boolean typing = keyboard > bars;
            // the page draws under both bars and pads itself; only the keyboard shrinks it
            v.setPadding(left, 0, right, typing ? keyboard : 0);
            float dp = getResources().getDisplayMetrics().density;
            safe = Math.round(top / dp) + "," + (typing ? 0 : Math.round(bars / dp));
            panel.setPadding(dp(24), top, dp(24), bars + dp(24));
            web.evaluateJavascript("window.afkInsets && afkInsets()", null);
            return Build.VERSION.SDK_INT >= 30 ? WindowInsets.CONSUMED : insets.consumeSystemWindowInsets();
        });

        web = new WebView(this);
        web.setBackgroundColor(GROUND);
        web.setOverScrollMode(View.OVER_SCROLL_NEVER);
        WebSettings s = web.getSettings();
        s.setJavaScriptEnabled(true);
        s.setDomStorageEnabled(true);
        s.setCacheMode(WebSettings.LOAD_DEFAULT);
        s.setAllowFileAccess(false);
        s.setAllowContentAccess(false);
        web.addJavascriptInterface(new Object() {
            @JavascriptInterface
            public void scan() {
                runOnUiThread(MainActivity.this::scan);
            }

            @JavascriptInterface
            public String insets() {
                return safe;
            }

            @JavascriptInterface
            public void theme(boolean dark, int r, int g, int b) {
                runOnUiThread(() -> paint(dark, Color.rgb(r, g, b)));
            }

            @JavascriptInterface
            public void resetProxy() {
                Proxy p = Proxy.getIfRunning();
                if (p != null) p.resetAll();
            }
        }, "afkAndroid");
        web.setWebChromeClient(new WebChromeClient() {
            // a WebView opens no file picker on its own
            @Override
            public boolean onShowFileChooser(WebView view, ValueCallback<Uri[]> result, FileChooserParams params) {
                if (picking != null) picking.onReceiveValue(null);
                picking = result;
                Intent i = new Intent(Intent.ACTION_GET_CONTENT).addCategory(Intent.CATEGORY_OPENABLE)
                        .setType("*/*").putExtra(Intent.EXTRA_ALLOW_MULTIPLE, true);
                try {
                    startActivityForResult(i, PICK);
                } catch (ActivityNotFoundException e) {
                    picking = null;
                    return false;
                }
                return true;
            }
        });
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
                    loaded = false;
                    show("No connection");
                }
            }

            @Override
            public void onPageFinished(WebView view, String url) {
                if (!failed && url != null && url.startsWith("http://127.0.0.1")) {
                    loaded = true;
                    panel.setVisibility(View.GONE);
                    web.setVisibility(View.VISIBLE);
                }
            }
        });
        root.addView(web, new FrameLayout.LayoutParams(-1, -1));

        panel = new FrameLayout(this);
        LinearLayout middle = new LinearLayout(this);
        middle.setOrientation(LinearLayout.VERTICAL);
        middle.setGravity(Gravity.CENTER_HORIZONTAL);
        ImageView logo = new ImageView(this);
        logo.setImageDrawable(getApplicationInfo().loadIcon(getPackageManager()));
        middle.addView(logo, new LinearLayout.LayoutParams(dp(96), dp(96)));
        TextView name = new TextView(this);
        name.setText("afk");
        name.setTextSize(28);
        name.setGravity(Gravity.CENTER);
        name.setTextColor(Color.rgb(236, 236, 236));
        name.setPadding(0, dp(20), 0, dp(6));
        middle.addView(name);
        message = new TextView(this);
        message.setTextSize(15);
        message.setTextColor(Color.rgb(145, 145, 145));
        message.setGravity(Gravity.CENTER);
        middle.addView(message);
        panel.addView(middle, new FrameLayout.LayoutParams(-1, -2, Gravity.CENTER));
        LinearLayout buttons = new LinearLayout(this);
        buttons.setOrientation(LinearLayout.VERTICAL);
        retry = button("Reconnect", Color.rgb(38, 38, 38), Color.rgb(236, 236, 236));
        retry.setOnClickListener(v -> {
            Proxy p = Proxy.getIfRunning();
            if (p != null) p.resetAll();
            open();
        });
        buttons.addView(retry, buttonParams());
        Button scan = button("Scan code", Color.rgb(236, 236, 236), GROUND);
        scan.setOnClickListener(v -> scan());
        buttons.addView(scan, buttonParams());
        panel.addView(buttons, new FrameLayout.LayoutParams(-1, -2, Gravity.BOTTOM));
        root.addView(panel, new FrameLayout.LayoutParams(-1, -1));

        setContentView(root);
        watchNetwork();
        open();
        fromIntent(getIntent());
    }

    private void watchNetwork() {
        try {
            cm = (ConnectivityManager) getSystemService(Context.CONNECTIVITY_SERVICE);
            if (cm == null) return;
            netCallback = new ConnectivityManager.NetworkCallback() {
                @Override
                public void onAvailable(Network network) {
                    Proxy p = Proxy.getIfRunning();
                    if (p != null) p.resetNetwork();
                    runOnUiThread(() -> {
                        if (isFinishing() || isDestroyed()) return;
                        if (panel.getVisibility() == View.VISIBLE && failed && prefs().contains("t")) {
                            open();
                        } else if (loaded) {
                            web.evaluateJavascript("window.afkResume && afkResume()", null);
                        }
                    });
                }

                @Override
                public void onLost(Network network) {
                    runOnUiThread(() -> {
                        if (isFinishing() || isDestroyed() || !loaded) return;
                        web.evaluateJavascript("window.afkOffline && afkOffline()", null);
                    });
                }
            };
            cm.registerDefaultNetworkCallback(netCallback);
        } catch (Exception ignored) {
        }
    }

    @Override
    protected void onResume() {
        super.onResume();
        web.onResume();
        web.resumeTimers();
        SharedPreferences p = prefs();
        if (p.contains("t")) {
            try {
                Proxy.get().target(p.getString("h", ""), p.getInt("p", 7718), p.getString("f", ""));
            } catch (Exception ignored) {
            }
            if (panel.getVisibility() == View.VISIBLE && failed) {
                open();
            } else if (loaded) {
                web.evaluateJavascript("window.afkResume && afkResume()", null);
            }
        }
    }

    @Override
    protected void onDestroy() {
        if (cm != null && netCallback != null) {
            try {
                cm.unregisterNetworkCallback(netCallback);
            } catch (Exception ignored) {
            }
        }
        super.onDestroy();
    }

    private int dp(int n) {
        return Math.round(n * getResources().getDisplayMetrics().density);
    }

    private Button button(String text, int fill, int ink) {
        Button b = new Button(this);
        b.setText(text);
        b.setAllCaps(false);
        b.setTextSize(16);
        b.setTextColor(ink);
        b.setStateListAnimator(null);
        GradientDrawable shape = new GradientDrawable();
        shape.setColor(fill);
        shape.setCornerRadius(dp(16));
        b.setBackground(new RippleDrawable(ColorStateList.valueOf(0x33888888), shape, null));
        return b;
    }

    private LinearLayout.LayoutParams buttonParams() {
        LinearLayout.LayoutParams p = new LinearLayout.LayoutParams(-1, dp(54));
        p.topMargin = dp(10);
        return p;
    }

    @SuppressWarnings("deprecation")
    private void edgeToEdge() {
        Window w = getWindow();
        if (Build.VERSION.SDK_INT >= 30) {
            w.setDecorFitsSystemWindows(false);
        } else {
            w.getDecorView().setSystemUiVisibility(View.SYSTEM_UI_FLAG_LAYOUT_STABLE
                    | View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN | View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION);
        }
        w.setStatusBarColor(Color.TRANSPARENT);
        w.setNavigationBarColor(Color.TRANSPARENT);
        if (Build.VERSION.SDK_INT >= 29) {
            w.setStatusBarContrastEnforced(false);
            w.setNavigationBarContrastEnforced(false);
        }
    }

    /** Matches what shows around the page, and the bar icons, to the page's theme. */
    @SuppressWarnings("deprecation")
    private void paint(boolean dark, int color) {
        root.setBackgroundColor(color);
        web.setBackgroundColor(color);
        if (Build.VERSION.SDK_INT >= 30) {
            int light = WindowInsetsController.APPEARANCE_LIGHT_STATUS_BARS | WindowInsetsController.APPEARANCE_LIGHT_NAVIGATION_BARS;
            WindowInsetsController c = getWindow().getInsetsController();
            if (c != null) c.setSystemBarsAppearance(dark ? 0 : light, light);
        } else {
            View v = getWindow().getDecorView();
            int light = View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR | View.SYSTEM_UI_FLAG_LIGHT_NAVIGATION_BAR;
            int flags = v.getSystemUiVisibility();
            v.setSystemUiVisibility(dark ? flags & ~light : flags | light);
        }
    }

    @Override
    @SuppressWarnings("deprecation")
    public void onBackPressed() {
        if (panel.getVisibility() == View.VISIBLE) {
            super.onBackPressed();
            return;
        }
        web.evaluateJavascript("!!(window.afkBack && afkBack())", handled -> {
            if (!"true".equals(handled)) moveTaskToBack(true);
        });
    }

    private SharedPreferences prefs() {
        return getSharedPreferences("pair", MODE_PRIVATE);
    }

    private void show(String text) {
        paint(true, GROUND);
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
        loaded = false;
        panel.setVisibility(View.GONE);
        web.setVisibility(View.VISIBLE);
        web.stopLoading();
        web.loadUrl("http://127.0.0.1:" + Proxy.PORT + "/?v=" + (++loadSeq) + "#token=" + p.getString("t", ""));
    }

    private void scan() {
        startActivityForResult(new Intent(this, ScanActivity.class), SCAN);
    }

    @Override
    protected void onActivityResult(int request, int result, Intent data) {
        if (request == PICK && picking != null) {
            Uri[] files = null;
            if (result == RESULT_OK && data != null) {
                ClipData clip = data.getClipData();
                if (clip != null) {
                    files = new Uri[clip.getItemCount()];
                    for (int n = 0; n < files.length; n++) files[n] = clip.getItemAt(n).getUri();
                } else if (data.getData() != null) {
                    files = new Uri[]{data.getData()};
                }
            }
            picking.onReceiveValue(files);
            picking = null;
            return;
        }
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
        loaded = false;
        web.loadUrl("about:blank");
        web.postDelayed(this::open, 150);
    }
}
