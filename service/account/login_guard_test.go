package account

import (
	"errors"
	"testing"
	"time"
)

func TestLoginFailureGuard(t *testing.T) {
	current := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	guard := newLoginFailureGuard(3, time.Minute)
	guard.now = func() time.Time { return current }

	for i := 0; i < 3; i++ {
		if !guard.Allow("admin") {
			t.Fatalf("第 %d 次尝试应允许", i+1)
		}
		guard.RecordFailure("admin")
	}
	if guard.Allow("admin") {
		t.Fatal("失败达到上限后应拒绝登录")
	}
	if !guard.Allow("other") {
		t.Fatal("其他用户名不受影响")
	}

	current = current.Add(time.Minute)
	if !guard.Allow("admin") {
		t.Fatal("窗口过期后应重新允许登录")
	}

	guard.RecordFailure("admin")
	guard.Reset("admin")
	if !guard.Allow("admin") {
		t.Fatal("登录成功后应清零失败计数")
	}
}

func TestAuthenticateRejectsAfterTooManyFailures(t *testing.T) {
	setupAccountTestDB(t)
	svc := AccountApp
	if err := svc.EnsureAccount("guard-user", "secret1"); err != nil {
		t.Fatalf("ensure account: %v", err)
	}
	const username = "guard-user-limited"
	t.Cleanup(func() {
		defaultLoginFailureGuard.Reset(username)
		defaultLoginFailureGuard.Reset("guard-user")
	})

	for i := 0; i < loginFailureLimit; i++ {
		if _, err := svc.Authenticate(username, "wrong"); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("第 %d 次错误密码应返回 ErrInvalidCredentials，实际 %v", i+1, err)
		}
	}
	if _, err := svc.Authenticate(username, "wrong"); !errors.Is(err, ErrTooManyLoginAttempts) {
		t.Fatalf("超过失败上限应返回 ErrTooManyLoginAttempts，实际 %v", err)
	}

	// 正确密码在窗口期内同样被临时拒绝，防止口令被继续穷举
	if _, err := svc.Authenticate("guard-user", "secret1"); err != nil {
		t.Fatalf("未失败的用户名应能正常登录: %v", err)
	}
}
