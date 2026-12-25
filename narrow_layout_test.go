package main

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 窄窗口下的排版回归：文件 tab 栏和终端会话栏都不能把关键控件挤成零宽。

// 760 宽（应用最小 720）时编辑器栏只剩两百来像素：文件 tab 仍要摆得下，
// 当前那一枚的关闭 × 不能是零宽。
func TestEditorTabStripUsableInNarrowWindow(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	a.openInNewTab(a.repoPath)
	settle(t, a)
	a.setViewMode(viewModeEditor)
	settle(t, a)
	for _, p := range []string{"internal/server/handler.go", "README.md", "internal/server/router.go"} {
		selectEditorFile(t, a, p)
		settle(t, a)
	}

	tt := ui.NewTester(a.view, 760, 800)
	tt.Frame()

	// 三枚 tab 在 760 宽下放不全，栏本身横向滚动；当前激活的那枚必须完整
	// 可见、关闭 × 可点。
	closeRect, ok := tt.Find("关闭文件标签页 router.go")
	if !ok {
		t.Fatalf("界面上找不到当前文件 tab 的关闭按钮：%q", tt.Texts())
	}
	if closeRect.W <= 0 || closeRect.H <= 0 {
		t.Errorf("窄窗口下当前文件 tab 的关闭按钮被挤没了：%+v", closeRect)
	}
	if closeRect.X < 0 || closeRect.X+closeRect.W > 760.5 {
		t.Errorf("当前文件 tab 的关闭按钮不在窗口里：x=%.1f w=%.1f", closeRect.X, closeRect.W)
	}
}

// 会话多到超过栏宽时，清屏/重启仍要留在窗口里：芯片带自己横向滚动，
// 动作键固定在右端。
func TestTerminalActionsStayVisibleWithManySessions(t *testing.T) {
	stubTerminal(t)
	a := richApp(t)
	a.openInNewTab(a.repoPath)
	settle(t, a)
	a.setViewMode(viewModeTerm)
	tab := a.currentTab()
	if tab == nil {
		t.Fatal("前置条件：该有一个项目")
	}
	for i := 0; i < 8; i++ {
		a.newTerminalSession(tab)
	}

	tt := ui.NewTester(a.view, 900, 800)
	tt.Frame()

	clear, okClear := tt.Find("清屏")
	restart, okRestart := tt.Find("重启")
	if !okClear || !okRestart {
		t.Fatalf("找不到清屏/重启：%q", tt.Texts())
	}
	for name, r := range map[string]ui.Rect{"清屏": clear, "重启": restart} {
		if r.W <= 0 || r.H <= 0 {
			t.Errorf("%s 被挤出栏外（零宽）：%+v", name, r)
		}
		if r.X < 0 || r.X+r.W > 900.5 {
			t.Errorf("%s 不在窗口里：x=%.1f w=%.1f", name, r.X, r.W)
		}
	}
	a.closeAllTerminals()
}

// 关掉活动项目、落到一个还没加载过的项目上时，要像 switchTab 一样把它
// 打开 —— 否则界面停在空状态，保存按钮亮着但 startOp 拒绝执行（静默失败）。
func TestCloseActiveProjectLoadsIdleNeighbor(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	a.openInNewTab(a.repoPath)
	settle(t, a)
	first := a.repoPath

	other := newRepoDir(t)
	a.openInNewTab(other)
	settle(t, a)

	a.switchTab(0)
	settle(t, a)
	// 复刻「在别的项目里保存过」留下的快照：项目还在，但整体状态要重读。
	// 直接写快照，走 switchTab 会被 saveActiveTab 用当前活状态盖回去。
	a.switchTab(1)
	settle(t, a)
	a.tabs[0].state = loadIdle

	a.closeTab(1)
	settle(t, a)

	if a.repoPath != first {
		t.Fatalf("该落到 %q，实际 %q", first, a.repoPath)
	}
	if a.state != loadReady {
		t.Errorf("落到未加载的项目上该自动打开，state = %v", a.state)
	}
}

// 项目多到超出栏宽时，项目标签不能无限挤压：每枚保持最小可读宽度并可横向
// 滚动，右侧的 [+] 新增项目按钮始终固定在最右端。
func TestProjectTabStripScrollsAndKeepsPlusFixedRight(t *testing.T) {
	t.Parallel()
	const winW = float32(900)
	a := newApp()
	base := t.TempDir()
	for i := 0; i < 12; i++ {
		a.openInNewTab(filepath.Join(base, fmt.Sprintf("proj-%02d", i)))
	}

	tt := ui.NewTester(a.view, int(winW), 800)
	still(tt)
	tt.Frame()
	tt.Frame()

	// 12 个项目在 900px 宽下一定超出可视区域，必须可横向滚动。
	if a.projectTabScroll.MaxX <= 0 {
		t.Fatalf("12 个项目标签应触发横向滚动，实际 MaxX=%.1f", a.projectTabScroll.MaxX)
	}

	// 右侧 [+] 按钮始终固定在最右端，不能被挤压或推到窗口外。
	plus, ok := tt.Find(T("添加项目", "Add Project"))
	if !ok {
		t.Fatalf("找不到右侧「添加项目」按钮：%q", tt.Texts())
	}
	wantPlusX := winW - repoTabStripPadX - repoTabPlusW
	if plus.W != repoTabPlusW || plus.X < wantPlusX-1 || plus.X > wantPlusX+1 {
		t.Errorf("右侧 [+] 按钮应固定在最右端（x≈%.1f w=%.1f），实际 %+v", wantPlusX, repoTabPlusW, plus)
	}

	// 新打开并激活的最后一个项目标签应自动滚进视野，且保持最小宽度不被挤压。
	lastTab, ok := findBelowToolbar(tt, "proj-11")
	if !ok {
		t.Fatalf("找不到激活项目标签 proj-11：%q", tt.Texts())
	}
	if lastTab.W < repoTabMinW-0.5 {
		t.Errorf("项目标签被挤压过窄：w=%.1f，至少应 %.1f", lastTab.W, repoTabMinW)
	}
	if lastTab.X < 0 || lastTab.X+lastTab.W > plus.X+0.5 {
		t.Errorf("激活项目标签应在滚动区可视范围内（0..%.1f），实际 x=%.1f w=%.1f", plus.X, lastTab.X, lastTab.W)
	}

	// 滚动回最左侧（切换到第 0 个项目）：第 0 个标签进入视野且不被挤压，[+] 位置纹丝不动。
	a.switchTab(0)
	tt.Frame()
	tt.Frame()
	firstTab, ok := findBelowToolbar(tt, "proj-00")
	if !ok {
		t.Fatalf("切换回首项后找不到 proj-00：%q", tt.Texts())
	}
	if firstTab.W < repoTabMinW-0.5 {
		t.Errorf("首项标签被挤压过窄：w=%.1f，至少应 %.1f", firstTab.W, repoTabMinW)
	}
	if firstTab.X < 0 || firstTab.X+firstTab.W > plus.X+0.5 {
		t.Errorf("首项标签应在滚动区可视范围内（0..%.1f），实际 x=%.1f w=%.1f", plus.X, firstTab.X, firstTab.W)
	}
	closeBtn, ok := tt.Find(Tf("关闭项目 %s", "Close project %s", "proj-00"))
	if !ok || closeBtn.W <= 0 || closeBtn.H <= 0 {
		t.Errorf("首项关闭按钮应完整可点：ok=%v rect=%+v", ok, closeBtn)
	}
	if closeBtn.X+closeBtn.W > firstTab.X+firstTab.W+0.5 {
		t.Errorf("关闭按钮超出标签右边界：close=%+v tab=%+v", closeBtn, firstTab)
	}
	plusAfter, ok := tt.Find(T("添加项目", "Add Project"))
	if !ok || plusAfter.X != plus.X || plusAfter.W != plus.W {
		t.Errorf("滚动后右侧 [+] 位置不应漂移：before=%+v after=%+v", plus, plusAfter)
	}

	// 在标签条上用普通鼠标竖向滚轮也能平滑转成横向滚动，同时 [+] 仍纹丝不动。
	scrollBefore := a.projectTabScroll.X
	tt.Wheel(firstTab.X+firstTab.W/2, firstTab.Y+firstTab.H/2, 0, 120)
	tt.Frame()
	if a.projectTabScroll.X <= scrollBefore {
		t.Errorf("竖向滚轮应能驱动项目标签条横向滚动：before=%.1f after=%.1f", scrollBefore, a.projectTabScroll.X)
	}
	plusWheel, ok := tt.Find(T("添加项目", "Add Project"))
	if !ok || plusWheel.X != plus.X || plusWheel.W != plus.W {
		t.Errorf("滚轮滚动后右侧 [+] 位置不应漂移：before=%+v after=%+v", plus, plusWheel)
	}

	// 少量项目（2 个）时不出现多余横向滚动，右侧 [+] 仍固定在最右端。
	for len(a.tabs) > 2 {
		a.closeTab(len(a.tabs) - 1)
	}
	tt.Frame()
	tt.Frame()
	if a.projectTabScroll.MaxX > 0.5 {
		t.Errorf("2 个项目标签不应溢出滚动，实际 MaxX=%.1f", a.projectTabScroll.MaxX)
	}
	plusFew, ok := tt.Find(T("添加项目", "Add Project"))
	if !ok || plusFew.X != plus.X || plusFew.W != plus.W {
		t.Errorf("少量项目时右侧 [+] 也应固定在最右端：want=%+v got=%+v", plus, plusFew)
	}
}
