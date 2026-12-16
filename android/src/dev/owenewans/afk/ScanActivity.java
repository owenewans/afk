package dev.owenewans.afk;

import android.Manifest;
import android.app.Activity;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.graphics.Color;
import android.hardware.Camera;
import android.os.Bundle;
import android.view.Gravity;
import android.view.SurfaceHolder;
import android.view.SurfaceView;
import android.widget.FrameLayout;
import android.widget.Toast;

import com.google.zxing.BinaryBitmap;
import com.google.zxing.PlanarYUVLuminanceSource;
import com.google.zxing.ReaderException;
import com.google.zxing.common.HybridBinarizer;
import com.google.zxing.qrcode.QRCodeReader;

/** Shows the camera until it sees an afk pairing code. */
@SuppressWarnings("deprecation")
public class ScanActivity extends Activity implements SurfaceHolder.Callback, Camera.PreviewCallback {
    private SurfaceView view;
    private Camera camera;
    private boolean surface, done;
    private int width, height;

    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        FrameLayout root = new FrameLayout(this);
        root.setBackgroundColor(Color.BLACK);
        view = new SurfaceView(this);
        view.getHolder().addCallback(this);
        root.addView(view, new FrameLayout.LayoutParams(-1, -1, Gravity.CENTER));
        setContentView(root);
        if (checkSelfPermission(Manifest.permission.CAMERA) != PackageManager.PERMISSION_GRANTED) {
            requestPermissions(new String[]{Manifest.permission.CAMERA}, 1);
        }
    }

    @Override
    public void onRequestPermissionsResult(int code, String[] perms, int[] results) {
        if (results.length > 0 && results[0] == PackageManager.PERMISSION_GRANTED) {
            start();
        } else {
            Toast.makeText(this, "Camera is needed to scan the code", Toast.LENGTH_LONG).show();
            finish();
        }
    }

    private void start() {
        if (camera != null || !surface || checkSelfPermission(Manifest.permission.CAMERA) != PackageManager.PERMISSION_GRANTED) return;
        try {
            camera = Camera.open();
            if (camera == null) camera = Camera.open(0);
            Camera.Parameters p = camera.getParameters();
            Camera.Size best = p.getPreviewSize();
            for (Camera.Size s : p.getSupportedPreviewSizes()) {
                if (s.width <= 1920 && s.width * s.height > best.width * best.height) best = s;
            }
            p.setPreviewSize(best.width, best.height);
            if (p.getSupportedFocusModes().contains(Camera.Parameters.FOCUS_MODE_CONTINUOUS_PICTURE)) {
                p.setFocusMode(Camera.Parameters.FOCUS_MODE_CONTINUOUS_PICTURE);
            }
            camera.setParameters(p);
            width = best.width;
            height = best.height;
            // the preview is rotated to portrait; keep its proportions
            int w = ((FrameLayout) view.getParent()).getWidth();
            view.setLayoutParams(new FrameLayout.LayoutParams(w, w * best.width / best.height, Gravity.CENTER));
            camera.setDisplayOrientation(90);
            camera.setPreviewDisplay(view.getHolder());
            camera.startPreview();
            camera.setOneShotPreviewCallback(this);
        } catch (Exception e) {
            Toast.makeText(this, "Camera: " + e, Toast.LENGTH_LONG).show();
            finish();
        }
    }

    @Override
    public void onPreviewFrame(byte[] data, Camera c) {
        if (done || camera == null) return;
        try {
            PlanarYUVLuminanceSource src = new PlanarYUVLuminanceSource(data, width, height, 0, 0, width, height, false);
            String text = new QRCodeReader().decode(new BinaryBitmap(new HybridBinarizer(src))).getText();
            if (text.startsWith("afk://pair?")) {
                done = true;
                setResult(RESULT_OK, new Intent().putExtra("link", text));
                finish();
                return;
            }
        } catch (ReaderException ignored) {
        }
        view.postDelayed(() -> {
            if (camera != null && !done) camera.setOneShotPreviewCallback(this);
        }, 80);
    }

    private void stop() {
        if (camera == null) return;
        camera.setOneShotPreviewCallback(null);
        camera.stopPreview();
        camera.release();
        camera = null;
    }

    public void surfaceCreated(SurfaceHolder h) {
        surface = true;
        start();
    }

    public void surfaceChanged(SurfaceHolder h, int format, int w, int hh) {
    }

    public void surfaceDestroyed(SurfaceHolder h) {
        surface = false;
        stop();
    }

    @Override
    protected void onPause() {
        super.onPause();
        stop();
    }

    @Override
    protected void onResume() {
        super.onResume();
        start();
    }
}
