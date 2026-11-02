//go:build windows

package main

import (
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestDesktopIsNotMinimizeTarget(t *testing.T) {
	desktop, _, _ := procGetDesktopWindow.Call()
	shell, _, _ := procGetShellWindow.Call()
	for _, hwnd := range []uintptr{0, desktop, shell} {
		if canMinimizeWindow(windows.Handle(hwnd)) {
			t.Errorf("桌面和空窗口不应作为最小化目标: 0x%X", hwnd)
		}
	}
}

func TestMinimizeFiltersDesktopAndTaskbarClasses(t *testing.T) {
	minimizedWindowsMu.Lock()
	previous := append([]windows.Handle(nil), minimizedWindows...)
	minimizedWindows = nil
	minimizedWindowsMu.Unlock()
	t.Cleanup(func() {
		minimizedWindowsMu.Lock()
		minimizedWindows = previous
		minimizedWindowsMu.Unlock()
	})
	for _, tc := range []struct {
		className string
		minimize  bool
	}{
		{"KeyFlowMinimizeTestWindow", true},
		{"Progman", false},
		{"WorkerW", false},
		{"Shell_TrayWnd", false},
		{"Shell_SecondaryTrayWnd", false},
	} {
		t.Run(tc.className, func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			// 使用本进程的隐藏窗口模拟系统窗口类，不操作真实桌面和任务栏。
			className, err := windows.UTF16PtrFromString(tc.className)
			if err != nil {
				t.Fatal(err)
			}
			instance, _, _ := procGetModuleHandleW.Call(0)
			wc := wndClassW{WndProc: cursorFeedbackWndProcPtr, Instance: windows.Handle(instance), ClassName: className}
			if atom, _, err := procRegisterClassW.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
				t.Fatalf("注册测试窗口类失败: %v", err)
			}
			defer user32.NewProc("UnregisterClassW").Call(uintptr(unsafe.Pointer(className)), instance)
			hwnd, _, err := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(className)), 0, cursorWSPopup, 0, 0, 200, 100, 0, 0, instance, 0)
			if hwnd == 0 {
				t.Fatalf("创建测试窗口失败: %v", err)
			}
			defer procDestroyWindow.Call(hwnd)
			minimizedWindowsMu.Lock()
			before := len(minimizedWindows)
			minimizedWindowsMu.Unlock()
			if err := executeWindowActionForWindow(Action{Type: ActionWindow, WindowCommand: "minimize"}, windows.Handle(hwnd)); err != nil {
				t.Fatal(err)
			}
			iconic, _, _ := procIsIconic.Call(hwnd)
			if (iconic != 0) != tc.minimize {
				t.Errorf("窗口最小化状态 = %v，期望 %v", iconic != 0, tc.minimize)
			}
			minimizedWindowsMu.Lock()
			added := len(minimizedWindows) - before
			minimizedWindowsMu.Unlock()
			want := 0
			if tc.minimize {
				want = 1
			}
			if added != want {
				t.Errorf("新增恢复记录 = %d，期望 %d", added, want)
			}
		})
	}
}
