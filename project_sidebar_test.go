package main

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 多项目标签条可点击关闭按钮关掉项目；只剩最后一个项目时（标签条收起），
// 经 ⌘W / closeTab 也能关掉并落回空状态。
func TestProjectSidebarClosesLastProject(t *testing.T) {
	t.Parallel()
	dir1 := newRepoDir(t)
	dir2 := newRepoDir(t)
	a := newApp()
	a.openInNewTab(dir1)
	a.openInNewTab(dir2)
	settle(t, a)

	tt := ui.NewTester(a.view, 1280, 860)
	tt.Frame()
	tt.Frame()

	if len(a.tabs) != 2 {
		t.Fatalf("应先有两个项目，实际 %d", len(a.tabs))
	}

	// 先通过多项目标签条上的关闭按钮关掉第二个项目。
	closeLabel := Tf("关闭项目 %s", "Close project %s", filepath.Base(dir2))
	closeBtn, ok := tt.Find(closeLabel)
	if !ok {
		t.Fatalf("多项目标签条里找不到关闭按钮 %q：%q", closeLabel, tt.Texts())
	}
	tt.ClickAt(closeBtn.X+closeBtn.W/2, closeBtn.Y+closeBtn.H/2)
	tt.Frame()
	settle(t, a)
	tt.Frame()

	if len(a.tabs) != 1 {
		t.Fatalf("关掉第二个项目后应剩 1 个，实际 %d", len(a.tabs))
	}

	// 最后一个项目经 ⌘W 也能关光并回到空状态。
	tt.Key(ui.Cmd, ui.KeyW)
	tt.Frame()
	settle(t, a)
	tt.Frame()

	if len(a.tabs) != 0 {
		t.Fatalf("最后一个项目也应该能关掉，实际还剩 %d 个", len(a.tabs))
	}
	if a.repoPath != "" {
		t.Errorf("关光项目后 repoPath 应为空，实际 %q", a.repoPath)
	}
	if !tt.HasText("还没有打开仓库") {
		t.Errorf("没有项目时该显示空状态：%q", tt.Texts())
	}
}
