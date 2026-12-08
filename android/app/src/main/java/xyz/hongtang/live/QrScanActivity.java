package xyz.hongtang.live;

import android.Manifest;
import android.app.Activity;
import android.content.Context;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.graphics.Canvas;
import android.graphics.Paint;
import android.graphics.Rect;
import android.hardware.Camera;
import android.os.Build;
import android.os.Bundle;
import android.view.Gravity;
import android.view.SurfaceHolder;
import android.view.SurfaceView;
import android.view.View;
import android.view.ViewGroup;
import android.widget.Button;
import android.widget.FrameLayout;
import android.widget.TextView;
import android.widget.Toast;

import com.google.zxing.BarcodeFormat;
import com.google.zxing.BinaryBitmap;
import com.google.zxing.DecodeHintType;
import com.google.zxing.PlanarYUVLuminanceSource;
import com.google.zxing.Result;
import com.google.zxing.common.HybridBinarizer;
import com.google.zxing.qrcode.QRCodeReader;

import java.util.Collections;
import java.util.EnumMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.atomic.AtomicBoolean;

/** 扫码配对页：使用系统相机 + ZXing 核心库离线识别设置页生成的 hlpair:// 二维码 */
@SuppressWarnings("deprecation")
public class QrScanActivity extends Activity implements SurfaceHolder.Callback, Camera.PreviewCallback {
    static final String EXTRA_LINK = "link";
    private static final int REQ_CAM = 101;
    private static final int BG = 0xFF0C1533, WIN = 0xFF14204A, LINE = 0xFFF4F4F0, GOLD = 0xFFFFD23F;

    private SurfaceView surface;
    private Camera camera;
    private int previewW, previewH;
    private boolean surfaceReady;
    private final AtomicBoolean decoding = new AtomicBoolean(false);
    private final AtomicBoolean done = new AtomicBoolean(false);
    private final ExecutorService exec = Executors.newSingleThreadExecutor();
    private final QRCodeReader reader = new QRCodeReader();
    private Map<DecodeHintType, Object> hints;
    private long lastWrongToastAt;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        if (Build.VERSION.SDK_INT >= 21) getWindow().setStatusBarColor(BG);

        hints = new EnumMap<>(DecodeHintType.class);
        hints.put(DecodeHintType.POSSIBLE_FORMATS, Collections.singletonList(BarcodeFormat.QR_CODE));
        hints.put(DecodeHintType.TRY_HARDER, Boolean.TRUE);
        hints.put(DecodeHintType.CHARACTER_SET, "UTF-8");

        float dp = getResources().getDisplayMetrics().density;
        FrameLayout root = new FrameLayout(this);
        root.setBackgroundColor(0xFF000000);

        surface = new SurfaceView(this);
        surface.getHolder().addCallback(this);
        surface.setOnClickListener(v -> triggerFocus());
        root.addView(surface, new FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        root.addView(new FinderOverlay(this, dp), new FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        TextView tip = new TextView(this);
        tip.setText("请将设置页的设备配对二维码放入框内");
        tip.setTextColor(LINE);
        tip.setTextSize(14);
        tip.setGravity(Gravity.CENTER);
        tip.setBackgroundColor(0x990C1533);
        tip.setPadding(Math.round(16 * dp), Math.round(10 * dp), Math.round(16 * dp), Math.round(10 * dp));
        FrameLayout.LayoutParams tipLp = new FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT, Gravity.TOP);
        tipLp.topMargin = Math.round(28 * dp);
        root.addView(tip, tipLp);

        Button cancel = new Button(this);
        cancel.setText("取消");
        cancel.setAllCaps(false);
        cancel.setTextSize(14);
        cancel.setTextColor(LINE);
        cancel.setBackgroundColor(WIN);
        cancel.setPadding(Math.round(24 * dp), Math.round(8 * dp), Math.round(24 * dp), Math.round(8 * dp));
        cancel.setOnClickListener(v -> finish());
        FrameLayout.LayoutParams btnLp = new FrameLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT, Gravity.BOTTOM | Gravity.CENTER_HORIZONTAL);
        btnLp.bottomMargin = Math.round(36 * dp);
        root.addView(cancel, btnLp);

        setContentView(root);
    }

    @Override
    protected void onResume() {
        super.onResume();
        if (hasCamPerm()) {
            if (surfaceReady) openCamera();
        } else if (Build.VERSION.SDK_INT >= 23) {
            requestPermissions(new String[]{Manifest.permission.CAMERA}, REQ_CAM);
        }
    }

    @Override
    protected void onPause() {
        closeCamera();
        super.onPause();
    }

    @Override
    protected void onDestroy() {
        closeCamera();
        exec.shutdownNow();
        super.onDestroy();
    }

    private boolean hasCamPerm() {
        return Build.VERSION.SDK_INT < 23 || checkSelfPermission(Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED;
    }

    @Override
    public void onRequestPermissionsResult(int req, String[] perms, int[] res) {
        if (req == REQ_CAM) {
            if (res.length > 0 && res[0] == PackageManager.PERMISSION_GRANTED) {
                if (surfaceReady) openCamera();
            } else {
                Toast.makeText(this, "未授予相机权限，无法扫描二维码", Toast.LENGTH_LONG).show();
                finish();
            }
        }
    }

    @Override
    public void surfaceCreated(SurfaceHolder holder) {
        surfaceReady = true;
        if (hasCamPerm()) openCamera();
    }

    @Override
    public void surfaceChanged(SurfaceHolder holder, int format, int width, int height) {
        // 相机在 openCamera 中启动
    }

    @Override
    public void surfaceDestroyed(SurfaceHolder holder) {
        surfaceReady = false;
        closeCamera();
    }

    private void openCamera() {
        if (camera != null || done.get()) return;
        try {
            camera = Camera.open();
            if (camera == null && Camera.getNumberOfCameras() > 0) camera = Camera.open(0);
            if (camera == null) {
                Toast.makeText(this, "无法打开相机", Toast.LENGTH_LONG).show();
                finish();
                return;
            }
            Camera.Parameters p = camera.getParameters();
            Camera.Size best = chooseSize(p.getSupportedPreviewSizes());
            if (best != null) {
                p.setPreviewSize(best.width, best.height);
                previewW = best.width;
                previewH = best.height;
            } else {
                Camera.Size cur = p.getPreviewSize();
                previewW = cur.width;
                previewH = cur.height;
            }
            camera.setParameters(p);
            try {
                Camera.Parameters fp = camera.getParameters();
                List<String> modes = fp.getSupportedFocusModes();
                if (modes != null) {
                    if (modes.contains(Camera.Parameters.FOCUS_MODE_CONTINUOUS_PICTURE)) {
                        fp.setFocusMode(Camera.Parameters.FOCUS_MODE_CONTINUOUS_PICTURE);
                    } else if (modes.contains(Camera.Parameters.FOCUS_MODE_CONTINUOUS_VIDEO)) {
                        fp.setFocusMode(Camera.Parameters.FOCUS_MODE_CONTINUOUS_VIDEO);
                    } else if (modes.contains(Camera.Parameters.FOCUS_MODE_AUTO)) {
                        fp.setFocusMode(Camera.Parameters.FOCUS_MODE_AUTO);
                    }
                    camera.setParameters(fp);
                }
            } catch (Exception ignored) {
            }
            camera.setDisplayOrientation(90);
            camera.setPreviewDisplay(surface.getHolder());
            camera.setPreviewCallback(this);
            camera.startPreview();
        } catch (Exception e) {
            closeCamera();
            Toast.makeText(this, "相机启动失败：" + e.getMessage(), Toast.LENGTH_LONG).show();
            finish();
        }
    }

    private void triggerFocus() {
        Camera c = camera;
        if (c == null) return;
        try {
            c.autoFocus((ok, cam) -> {});
        } catch (Exception ignored) {
        }
    }

    private void closeCamera() {
        Camera c = camera;
        camera = null;
        if (c == null) return;
        try {
            c.setPreviewCallback(null);
            c.stopPreview();
        } catch (Exception ignored) {
        }
        try {
            c.release();
        } catch (Exception ignored) {
        }
    }

    private static Camera.Size chooseSize(List<Camera.Size> list) {
        if (list == null || list.isEmpty()) return null;
        Camera.Size best = null;
        int bestDiff = Integer.MAX_VALUE;
        for (Camera.Size s : list) {
            if (s.width < 640 || s.width > 1920) continue;
            int diff = Math.abs(s.width - 1280) + Math.abs(s.height - 720);
            if (diff < bestDiff) {
                bestDiff = diff;
                best = s;
            }
        }
        return best != null ? best : list.get(0);
    }

    @Override
    public void onPreviewFrame(byte[] data, Camera cam) {
        if (data == null || done.get() || previewW <= 0 || previewH <= 0) return;
        if (!decoding.compareAndSet(false, true)) return;
        final int w = previewW, h = previewH;
        final byte[] copy = data.clone();
        try {
            exec.execute(() -> {
                try {
                    String text = decode(copy, w, h);
                    if (text != null) handleDecoded(text);
                } finally {
                    decoding.set(false);
                }
            });
        } catch (Exception e) {
            decoding.set(false);
        }
    }

    private String decode(byte[] yuv, int w, int h) {
        // 先扫中心裁剪区（更快、抗边缘干扰），失败再扫整帧
        int box = Math.min(w, h) * 3 / 4;
        int left = (w - box) / 2, top = (h - box) / 2;
        String hit = decodeRegion(yuv, w, h, left, top, box, box);
        if (hit != null) return hit;
        return decodeRegion(yuv, w, h, 0, 0, w, h);
    }

    private String decodeRegion(byte[] yuv, int w, int h, int left, int top, int rw, int rh) {
        try {
            PlanarYUVLuminanceSource src = new PlanarYUVLuminanceSource(yuv, w, h, left, top, rw, rh, false);
            Result r = reader.decode(new BinaryBitmap(new HybridBinarizer(src)), hints);
            return r != null ? r.getText() : null;
        } catch (Exception ignored) {
            return null;
        } finally {
            reader.reset();
        }
    }

    private void handleDecoded(String text) {
        if (Api.parsePairLink(text) != null) {
            if (done.compareAndSet(false, true)) {
                runOnUiThread(() -> {
                    Intent out = new Intent().putExtra(EXTRA_LINK, text);
                    setResult(RESULT_OK, out);
                    finish();
                });
            }
            return;
        }
        long now = System.currentTimeMillis();
        if (now - lastWrongToastAt > 2500) {
            lastWrongToastAt = now;
            runOnUiThread(() -> Toast.makeText(this, "请扫描设置页生成的设备配对二维码", Toast.LENGTH_SHORT).show());
        }
    }

    /** 半透明遮罩 + 金色方框取景器 */
    private static final class FinderOverlay extends View {
        private final Paint shade = new Paint();
        private final Paint frame = new Paint();
        private final Paint corner = new Paint();
        private final float dp;

        FinderOverlay(Context ctx, float dp) {
            super(ctx);
            this.dp = dp;
            shade.setColor(0x880C1533);
            frame.setColor(0x66F4F4F0);
            frame.setStyle(Paint.Style.STROKE);
            frame.setStrokeWidth(2 * dp);
            corner.setColor(GOLD);
            corner.setStyle(Paint.Style.STROKE);
            corner.setStrokeWidth(4 * dp);
        }

        @Override
        protected void onDraw(Canvas c) {
            int w = getWidth(), h = getHeight();
            int size = Math.round(Math.min(w, h) * 0.68f);
            int l = (w - size) / 2, t = (h - size) / 2;
            Rect r = new Rect(l, t, l + size, t + size);
            c.drawRect(0, 0, w, r.top, shade);
            c.drawRect(0, r.bottom, w, h, shade);
            c.drawRect(0, r.top, r.left, r.bottom, shade);
            c.drawRect(r.right, r.top, w, r.bottom, shade);
            c.drawRect(r, frame);
            float cl = 22 * dp;
            c.drawLine(r.left, r.top, r.left + cl, r.top, corner);
            c.drawLine(r.left, r.top, r.left, r.top + cl, corner);
            c.drawLine(r.right - cl, r.top, r.right, r.top, corner);
            c.drawLine(r.right, r.top, r.right, r.top + cl, corner);
            c.drawLine(r.left, r.bottom, r.left + cl, r.bottom, corner);
            c.drawLine(r.left, r.bottom - cl, r.left, r.bottom, corner);
            c.drawLine(r.right - cl, r.bottom, r.right, r.bottom, corner);
            c.drawLine(r.right, r.bottom - cl, r.right, r.bottom, corner);
        }
    }
}
