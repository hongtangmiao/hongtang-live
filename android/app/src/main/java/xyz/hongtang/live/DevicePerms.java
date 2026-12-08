package xyz.hongtang.live;

import android.Manifest;
import android.app.Activity;
import android.bluetooth.BluetoothAdapter;
import android.bluetooth.BluetoothManager;
import android.content.ComponentName;
import android.content.Context;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.net.Uri;
import android.os.Build;
import android.os.PowerManager;
import android.provider.Settings;
import android.widget.Toast;

/** 系统权限与厂商设置页跳转辅助 */
final class DevicePerms {
    private DevicePerms() {}

    static boolean isHuawei() {
        return (Build.MANUFACTURER + Build.BRAND).toLowerCase().matches(".*(huawei|honor).*");
    }

    static boolean ignoringBattery(Context c) {
        if (Build.VERSION.SDK_INT < 23) return true;
        PowerManager pm = (PowerManager) c.getSystemService(Context.POWER_SERVICE);
        return pm != null && pm.isIgnoringBatteryOptimizations(c.getPackageName());
    }

    static void openBattery(Activity a) {
        if (Build.VERSION.SDK_INT < 23) return;
        Intent i = new Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS, Uri.parse("package:" + a.getPackageName()));
        if (!open(a, i)) open(a, new Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS));
    }

    static void openAppDetails(Activity a) {
        open(a, new Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:" + a.getPackageName())));
    }

    /** 华为的「应用启动管理」：不同版本入口不一样，挨个试，都不行就打开本 App 的设置页 */
    static void openHuaweiStartup(Activity a) {
        String[][] cs = {
                {"com.huawei.systemmanager", "com.huawei.systemmanager.startupmgr.ui.StartupNormalAppListActivity"},
                {"com.huawei.systemmanager", "com.huawei.systemmanager.appcontrol.activity.StartupAppControlActivity"},
                {"com.huawei.systemmanager", "com.huawei.systemmanager.optimize.process.ProtectActivity"},
        };
        for (String[] x : cs) {
            try {
                a.startActivity(new Intent().setComponent(new ComponentName(x[0], x[1])).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK));
                return;
            } catch (Exception ignored) {
            }
        }
        Toast.makeText(a, "打不开，请在「设置 → 应用和服务 → 应用启动管理」里找", Toast.LENGTH_LONG).show();
        openAppDetails(a);
    }

    static boolean open(Activity a, Intent i) {
        try {
            a.startActivity(i);
            return true;
        } catch (Exception e) {
            Toast.makeText(a, "这台手机打不开这个设置页，请在系统设置里找一下", Toast.LENGTH_LONG).show();
            return false;
        }
    }

    static boolean bleOk(Context c) {
        BluetoothManager bm = (BluetoothManager) c.getSystemService(Context.BLUETOOTH_SERVICE);
        BluetoothAdapter ad = bm != null ? bm.getAdapter() : null;
        boolean loc = Build.VERSION.SDK_INT < 23
                || c.checkSelfPermission(Manifest.permission.ACCESS_FINE_LOCATION) == PackageManager.PERMISSION_GRANTED
                || c.checkSelfPermission(Manifest.permission.ACCESS_COARSE_LOCATION) == PackageManager.PERMISSION_GRANTED;
        return ad != null && ad.isEnabled() && loc;
    }

    static void askBle(Activity a) {
        if (Build.VERSION.SDK_INT >= 23) {
            a.requestPermissions(new String[]{Manifest.permission.ACCESS_FINE_LOCATION, Manifest.permission.ACCESS_COARSE_LOCATION}, 1);
        }
        BluetoothManager bm = (BluetoothManager) a.getSystemService(Context.BLUETOOTH_SERVICE);
        BluetoothAdapter ad = bm != null ? bm.getAdapter() : null;
        if (ad != null && !ad.isEnabled()) open(a, new Intent(BluetoothAdapter.ACTION_REQUEST_ENABLE));
    }
}
