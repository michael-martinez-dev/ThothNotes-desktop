package com.wails.app;

import android.os.Bundle;
import android.view.View;
import android.webkit.WebView;
import androidx.activity.OnBackPressedCallback;
import androidx.core.graphics.Insets;
import androidx.core.view.ViewCompat;
import androidx.core.view.WindowCompat;
import androidx.core.view.WindowInsetsCompat;

public final class ThothActivity extends MainActivity {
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
