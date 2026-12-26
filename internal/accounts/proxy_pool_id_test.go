package accounts

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/Mag1cFall/Gemini-Web2API/internal/auth"
	"github.com/Mag1cFall/Gemini-Web2API/internal/balancer"
)

// TestSetProxyResolvesPoolProxyPassword 验证选中代理池中带密码的代理后，账号文件保存的是真实密码地址而非脱敏的 xxxxx
func TestSetProxyResolvesPoolProxyPassword(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "acc", "storage-state.json")
	state := auth.StorageState{
		Cookies: []auth.StateCookie{
			{Name: "SAPISID", Value: "s", Domain: ".google.com", Path: "/", Secure: true},
			{Name: "__Secure-1PSID", Value: "p", Domain: ".google.com", Path: "/", Secure: true},
		},
		Metadata: auth.Metadata{ID: "acc", Disabled: true},
	}
	f, err := auth.New(statePath, state)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Write(); err != nil {
		t.Fatal(err)
	}
	loaded, err := auth.Load(statePath)
	if err != nil {
		t.Fatal(err)
	}

	rawProxy := "http://alice:real-secret@127.0.0.1:18081"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pool := balancer.NewAccountPool(time.Minute, time.Hour)
	mgr := New(ctx, pool, Settings{
		InitTimeout:   time.Second,
		RetryInterval: time.Minute,
		Proxy:         rawProxy,
		AuthDir:       dir,
	})
	mgr.Start([]auth.LoadedAccount{loaded.Account()})

	statuses := mgr.ProxyStatus()
	if len(statuses) != 1 {
		t.Fatalf("statuses = %+v", statuses)
	}
	// 前端下拉传唯一标识 statuses[0].ID，由服务端解析为真实地址并写入账号文件
	selected := statuses[0].ID
	if selected == "" || selected == statuses[0].URL {
		t.Fatalf("expected opaque pool proxy ID, got %+v", statuses[0])
	}
	if err := mgr.SetProxy("acc", selected); err != nil {
		t.Fatalf("SetProxy err = %v", err)
	}
	reloaded, err := auth.Load(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.Metadata().Proxy; got != rawProxy {
		t.Fatalf("saved proxy = %q, want real proxy %q", got, rawProxy)
	}
	mgr.Close()
}

func TestManagerPauseResumeAndClose(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pool := balancer.NewAccountPool(time.Minute, time.Hour)
	mgr := New(ctx, pool, Settings{
		InitTimeout:   200 * time.Millisecond,
		RetryInterval: time.Minute,
		AuthDir:       t.TempDir(),
	})
	mgr.Start(nil)
	mgr.Pause()
	mgr.mu.Lock()
	paused := mgr.paused
	proxyCancel := mgr.proxyCancel
	guest := mgr.guest
	mgr.mu.Unlock()
	if !paused || proxyCancel != nil || guest != nil {
		t.Fatalf("expected manager paused with proxy watcher & guest stopped, got paused=%v proxyCancel=%v guest=%v", paused, proxyCancel != nil, guest != nil)
	}

	mgr.Resume(false)
	mgr.mu.Lock()
	pausedAfter := mgr.paused
	hasWatcher := mgr.proxyCancel != nil
	mgr.mu.Unlock()
	if pausedAfter || !hasWatcher {
		t.Fatalf("expected manager resumed with proxy watcher running, got paused=%v hasWatcher=%v", pausedAfter, hasWatcher)
	}

	mgr.Close()
	mgr.mu.Lock()
	closedWatcher := mgr.proxyCancel == nil
	mgr.mu.Unlock()
	if !closedWatcher {
		t.Fatalf("expected Close to stop proxy watcher")
	}
}

func TestSetEnabledWriteErrorRestartsAccountWorker(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("chmod read-only dir test requires non-root POSIX")
	}
	dir := t.TempDir()
	accDir := filepath.Join(dir, "acc")
	statePath := filepath.Join(accDir, "storage-state.json")
	state := auth.StorageState{
		Cookies: []auth.StateCookie{
			{Name: "SAPISID", Value: "s", Domain: ".google.com", Path: "/", Secure: true},
			{Name: "__Secure-1PSID", Value: "p", Domain: ".google.com", Path: "/", Secure: true},
		},
		Metadata: auth.Metadata{ID: "acc", Disabled: false},
	}
	f, err := auth.New(statePath, state)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Write(); err != nil {
		t.Fatal(err)
	}
	loaded, err := auth.Load(statePath)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pool := balancer.NewAccountPool(time.Minute, time.Hour)
	mgr := New(ctx, pool, Settings{
		InitTimeout:   150 * time.Millisecond,
		RetryInterval: time.Minute,
		AuthDir:       dir,
	})
	defer mgr.Close()
	mgr.Start([]auth.LoadedAccount{loaded.Account()})

	// Make account directory read-only so CreateTemp inside writeLocked fails.
	if err := os.Chmod(accDir, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(accDir, 0o700)

	if err := mgr.SetEnabled("acc", false); err == nil {
		t.Fatal("expected SetEnabled to fail when storage dir is read-only")
	}
	if loaded.Metadata().Disabled {
		t.Fatal("expected auth.File in-memory Disabled flag rolled back to false on write failure")
	}
	mgr.mu.Lock()
	entry := mgr.accounts["acc"]
	hasWorker := entry != nil && entry.cancel != nil
	mgr.mu.Unlock()
	if !hasWorker {
		t.Fatal("expected account lifecycle goroutine to be restarted after SetEnabled write failure")
	}
}
