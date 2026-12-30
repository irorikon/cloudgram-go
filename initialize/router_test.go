package initialize

import (
	"strings"
	"testing"
)

// TestContentSecurityPolicyFonts 字体预览使用 blob: URL 加载 FontFace，
// 入口页 CSP 必须同时允许 data: 与 blob:，否则浏览器会拦截字体加载
func TestContentSecurityPolicyFonts(t *testing.T) {
	if !strings.Contains(contentSecurityPolicy, "font-src 'self' data: blob:") {
		t.Fatalf("content security policy must allow blob: fonts, got %q", contentSecurityPolicy)
	}
	if !strings.Contains(contentSecurityPolicy, "script-src 'self'") || !strings.Contains(contentSecurityPolicy, "object-src 'none'") {
		t.Fatalf("unexpected content security policy: %q", contentSecurityPolicy)
	}
}
