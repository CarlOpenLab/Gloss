package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 0.4.0 统一顶栏：侧栏收起时，「项目 / 分支」状态胶囊居中位于顶栏，
// 左侧是同步组（刷新），右侧是视图切换（Split）与对比/命令/设置。
func TestFoldedRepoHeaderMovesToTheFarRight(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	a.sidebarOn = false

	tt := ui.NewTester(a.view, 1280, 860)
	still(tt)
	tt.Frame()
	tt.SetTitleBar(realTitleBar)
	tt.Frame()
	tt.Frame()

	repo, ok := tt.Find(a.repoName)
	if !ok {
		t.Fatalf("侧栏收起时工具栏上找不到仓库名 %q：%q", a.repoName, tt.Texts())
	}
	refresh, ok := tt.Find("刷新")
	if !ok {
		t.Fatalf("工具栏上找不到刷新按钮：%q", tt.Texts())
	}
	split, ok := tt.Find("Split")
	if !ok {
		t.Fatalf("工具栏上找不到显示方式切换：%q", tt.Texts())
	}
	if repo.X <= refresh.X || repo.X+repo.W >= split.X {
		t.Errorf("仓库胶囊 %q（x=%.0f..%.0f）应居中位于刷新（x=%.0f）与 Split（x=%.0f）之间",
			a.repoName, repo.X, repo.X+repo.W, refresh.X, split.X)
	}
}

// 挪到最右端之后，仓库名不能压住右上角那三颗窗口按钮（Windows / Linux）。
//
// 右边这一头现在有两个住户：自绘的窗口按钮（windowButtons，浮在内容之上的
// overlay）和仓库名。工具栏右端给窗口按钮留的位是 windowControlsReservedRight
// —— 仓库名排在它左边，两颗才不至于叠在一处。
func TestFoldedRepoHeaderClearsTheWindowButtons(t *testing.T) {
	t.Parallel()
	previous := windowControlsAtRight
	windowControlsAtRight = true
	defer func() { windowControlsAtRight = previous }()

	a := richApp(t)
	a.sidebarOn = false
	tt := ui.NewTester(a.view, 1280, 860)
	still(tt)
	tt.Frame()
	tt.Frame()
	tt.Frame()

	repo, ok := tt.Find(a.repoName)
	if !ok {
		t.Fatalf("侧栏收起时工具栏上找不到仓库名 %q：%q", a.repoName, tt.Texts())
	}
	for _, label := range []string{T("关闭窗口", "Close Window"), T("最小化窗口", "Minimize Window")} {
		btn, ok := tt.Find(label)
		if !ok {
			t.Fatalf("找不到窗口按钮 %q：%q", label, tt.Texts())
		}
		if repo.X+repo.W > btn.X {
			t.Errorf("仓库名右端 x=%.0f 压住窗口按钮 %q（左边 x=%.0f）了 —— "+
				"工具栏该按 windowControlsReservedRight 让位",
				repo.X+repo.W, label, btn.X)
		}
	}
}

// 侧栏开着时，项目名同样固定在统一顶栏居中的「项目 / 分支」胶囊中（y < nativeToolbarH）。
func TestExpandedSidebarKeepsRepoNameOutOfTheToolbar(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	tt := ui.NewTester(a.view, 1280, 860)
	still(tt)
	tt.Frame()
	tt.Frame()

	repo, ok := tt.Find(a.repoName)
	if !ok {
		t.Fatalf("找不到项目名 %q：%q", a.repoName, tt.Texts())
	}
	if repo.Y >= nativeToolbarH {
		t.Errorf("项目名 %q 应在统一顶栏里（y < %.0f），实际 y=%.0f",
			a.repoName, nativeToolbarH, repo.Y)
	}
	if repo.X <= a.sidebarWidth(nil) {
		t.Errorf("项目名胶囊 %q 应居中在顶栏主区上方（x > %.0f），实际 x=%.0f",
			a.repoName, a.sidebarWidth(nil), repo.X)
	}
}
