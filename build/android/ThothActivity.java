package com.wails.app;

import android.os.Bundle;
import android.content.Intent;
import android.net.Uri;
import androidx.webkit.WebViewCompat;
import androidx.webkit.WebViewFeature;
import androidx.webkit.JavaScriptReplyProxy;
import java.io.*;
import java.util.Collections;
import android.view.View;
import android.webkit.WebView;
import androidx.activity.OnBackPressedCallback;
import androidx.core.graphics.Insets;
import androidx.core.view.ViewCompat;
import androidx.core.view.WindowCompat;
import androidx.core.view.WindowInsetsCompat;

public final class ThothActivity extends MainActivity {
    private static final int SAVE_ARCHIVE = 4123;
    private JavaScriptReplyProxy reply;
    private File archive;

    // Install before MainActivity loads the first page. Only the local main frame
    // can request a save, and only for a private, Go-generated staging file.
    @Override public void setContentView(int layout) {
        super.setContentView(layout);
        WebView web = findViewById(R.id.webview);
        if (web == null || !WebViewFeature.isFeatureSupported(WebViewFeature.WEB_MESSAGE_LISTENER)) return;
        WebViewCompat.addWebMessageListener(web, "thothSave",
            Collections.singleton("https://wails.localhost"), (view, message, origin, main, sender) -> {
                String name = message.getData();
                if (!main || reply != null || name == null || !name.matches("export-[A-Z2-7]{26}[.]thoth")) {
                    sender.postMessage("error");
                    return;
                }
                archive = new File(new File(getFilesDir(), ".thoth"), name);
                reply = sender;
                Intent create = new Intent(Intent.ACTION_CREATE_DOCUMENT)
                    .addCategory(Intent.CATEGORY_OPENABLE).setType("application/octet-stream")
                    .putExtra(Intent.EXTRA_TITLE, "Thoth-" + System.currentTimeMillis() + ".thoth");
                try { startActivityForResult(create, SAVE_ARCHIVE); }
                catch (RuntimeException ex) { complete("error"); }
            });
    }

    private void complete(String result) {
        if (archive != null) archive.delete();
        archive = null;
        JavaScriptReplyProxy target = reply;
        reply = null;
        if (target != null && !isDestroyed()) target.postMessage(result);
    }

    @Override protected void onActivityResult(int code, int result, Intent data) {
        if (code != SAVE_ARCHIVE) {
            super.onActivityResult(code, result, data);
            return;
        }
        if (result != RESULT_OK || reply == null) { complete("cancelled"); return; }
        Uri uri = data == null ? null : data.getData();
        if (uri == null || !"content".equals(uri.getScheme())) { complete("error"); return; }
        final File file = archive;
        new Thread(() -> {
            try (InputStream in = new FileInputStream(file);
                 OutputStream out = getContentResolver().openOutputStream(uri, "wt")) {
                if (out == null) throw new IOException();
                byte[] buffer = new byte[65536];
                int count;
                while ((count = in.read(buffer)) != -1) out.write(buffer, 0, count);
            } catch (Exception ex) {
                runOnUiThread(() -> complete("error"));
                return;
            }
            runOnUiThread(() -> complete("saved"));
        }).start();
    }

    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        WindowCompat.setDecorFitsSystemWindows(getWindow(), false);
        View container = findViewById(R.id.main_container);
        ViewCompat.setOnApplyWindowInsetsListener(container, (view, insets) -> {
            Insets safe = insets.getInsets(WindowInsetsCompat.Type.systemBars()
                    | WindowInsetsCompat.Type.displayCutout() | WindowInsetsCompat.Type.ime());
            view.setPadding(safe.left, safe.top, safe.right, safe.bottom);
            return WindowInsetsCompat.CONSUMED;
        });
        ViewCompat.requestApplyInsets(container);

        WebView web = findViewById(R.id.webview);
        web.setBackgroundColor(android.graphics.Color.TRANSPARENT);
        getOnBackPressedDispatcher().addCallback(this, new OnBackPressedCallback(true) {
            @Override
            public void handleOnBackPressed() {
                // Only leave the notebook if the frontend declines this Back action.
                web.evaluateJavascript(
                    "window.dispatchEvent(new Event('thoth:back', {cancelable:true}))",
                    result -> {
                        if ("true".equals(result)) {
                            if (web.canGoBack()) web.goBack();
                            else moveTaskToBack(true);
                        }
                    });
            }
        });
    }

    // Older Android versions call this directly. Bypass the template's
    // WebView-only history check so they use the same dispatcher.
    @Override
    public void onBackPressed() {
        getOnBackPressedDispatcher().onBackPressed();
    }
}
