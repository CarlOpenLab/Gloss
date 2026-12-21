package main

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestRecentReposPersistenceAndPalette(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	tt := ui.NewTester(a.view, 1280, 860)
	tt.Frame()
	settle(t, a)
	tt.Frame()

	// 确认当前仓库被存入了 store 的 LastRepo 与 RecentRepos
	st := a.store.State()
	if st.LastRepo != a.repoPath {
		t.Fatalf("LastRepo 应为当前仓库 %q, 实际为 %q", a.repoPath, st.LastRepo)
	}
	if len(st.RecentRepos) == 0 || st.RecentRepos[0] != a.repoPath {
		t.Fatalf("RecentRepos 首位应为当前仓库 %q", a.repoPath)
	}

	// 验证命令面板中包含了打开最近项目的命令
	cmds := a.commands()
	found := false
	wantLabel := "打开最近项目: " + filepath.Base(a.repoPath)
	for _, cmd := range cmds {
		if cmd.label == wantLabel {
			found = true
			if cmd.hint != a.repoPath {
				t.Errorf("命令提示应该是仓库路径 %q，实际为 %q", a.repoPath, cmd.hint)
			}
			break
		}
	}
	if !found {
		t.Errorf("命令面板中未找到命令 %q", wantLabel)
	}
}

// 0.4.0 统一顶栏：收起侧栏后，居中胶囊依然同时展示项目名与当前分支名，
// 应用菜单仍保留「最近打开的项目」入口。
func TestHeaderRepoMenuWithoutBranchChip(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	tt := ui.NewTester(a.view, 1280, 860)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	settle(t, a)
	tt.Frame()

	// 测试主菜单中的「最近打开的项目」
	menu := buildAppMenu(a)
	recentItem := menuItem(t, menu, "最近打开的项目")
	if recentItem == nil {
		t.Fatal("菜单中应该包含「最近打开的项目」")
	}

	a.sidebarOn = false
	tt.Frame()
	tt.Frame()

	if _, ok := tt.Find(a.repoName); !ok {
		t.Fatalf("工具栏上找不到项目名 %q", a.repoName)
	}
	branchBox, ok := tt.Find(a.branch)
	if !ok || branchBox.Y >= nativeToolbarH {
		t.Errorf("侧栏收起后顶栏居中胶囊该仍显示当前分支 %q（ok=%v box=%+v）", a.branch, ok, branchBox)
	}
}

// toolbarRepoPoint 给出工具栏上那枚仓库名按钮的点击位置。
func toolbarRepoPoint(tt *ui.Tester, repo string) (x, y float32, ok bool) {
	btn, found := tt.Find(repo)
	if !found {
		return 0, 0, false
	}
	return btn.X + btn.W/2, btn.Y + btn.H/2, true
}

func TestHeaderRepoDropdownPopover(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	a.openInNewTab(a.repoPath)
	a.sidebarOn = false
	tt := ui.NewTester(a.view, 1280, 860)
	tt.Frame()
	settle(t, a)
	tt.Frame()

	// 1) 点击居中「项目 / 分支」胶囊弹出本地分支下拉
	if a.branchDropdownOpen {
		t.Fatal("初始状态 branchDropdownOpen 应该为 false")
	}
	repoX, repoY, ok := toolbarRepoPoint(tt, a.repoName)
	if !ok {
		t.Fatalf("工具栏上找不到仓库名 %q：%q", a.repoName, tt.Texts())
	}
	tt.ClickAt(repoX, repoY)
	tt.Frame()

	if !a.branchDropdownOpen {
		t.Fatalf("点击项目/分支胶囊（x=%.0f, y=%.0f）后 branchDropdownOpen 应该为 true", repoX, repoY)
	}
	if !tt.HasText("本地分支") || !tt.HasText("新建分支…") {
		t.Errorf("分支下拉内应显示「本地分支」与「新建分支…」：%q", tt.Texts())
	}
	titleBox, okTitle := tt.Find("本地分支")
	if !okTitle || titleBox.Y <= repoY {
		t.Errorf("分支下拉应出现在胶囊下方：ok=%v titleBox.Y=%.1f repoY=%.1f", okTitle, titleBox.Y, repoY)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.branchDropdownOpen {
		t.Error("按 Escape 后 branchDropdownOpen 应该为 false")
	}

	// 2) 点击右侧 [+]「添加项目」按钮弹出最近打开的项目下拉
	plusBox, ok := tt.Find(T("添加项目", "Add Project"))
	if !ok {
		t.Fatalf("工具栏上找不到「添加项目」按钮：%q", tt.Texts())
	}
	tt.ClickAt(plusBox.X+plusBox.W/2, plusBox.Y+plusBox.H/2)
	tt.Frame()
	if !a.newTabMenuOpen {
		t.Fatal("点击「添加项目」后 newTabMenuOpen 应该为 true")
	}
	if !tt.HasText("最近打开的项目") {
		t.Error("弹窗内应显示标题「最近打开的项目」")
	}
	if !tt.HasText("已打开") {
		t.Error("弹窗内当前仓库应显示「已打开」徽章")
	}
	recentBox, okRecent := tt.Find("最近打开的项目")
	if !okRecent || recentBox.Y <= plusBox.Y {
		t.Errorf("最近项目弹窗应出现在按钮下方：ok=%v recentBox.Y=%.1f plusY=%.1f", okRecent, recentBox.Y, plusBox.Y)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.newTabMenuOpen {
		t.Error("按 Escape 后 newTabMenuOpen 应该为 false")
	}
}

// 最近打开的项目，一条一条删得掉。
//
// 删的是「这一条记录」，不是「关掉这个项目」：正开着的标签页照旧开着，
// 也不会顺手把这一条打开，只是下一次不再从最近列表里冒出来。
func TestRecentRepoRemovedFromPlusMenu(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	// 再塞两条历史进去（richApp 已经把当前仓库记进去了）。
	dirA := filepath.Join(t.TempDir(), "old-a")
	dirB := filepath.Join(t.TempDir(), "old-b")
	a.store.AddRecentRepo(dirA)
	a.store.AddRecentRepo(dirB)
	a.persist()
	tabsBefore := len(a.tabs)

	tt := ui.NewTester(a.view, 1280, 860)
	still(tt)
	tt.Frame()

	// 开 [+] 的下拉。
	if err := tt.Click(T("添加项目", "Add Project")); err != nil {
		t.Fatalf("点不开 [+] 的下拉：%v", err)
	}
	tt.Frame()
	if _, ok := tt.Find(dirA); !ok {
		t.Fatalf("下拉里找不到 %s：%q", dirA, tt.Texts())
	}

	// 点 dirA 那一行的 ×。按标签点：每行的 × 都带着自己那条的名称，
	// 所以点的是哪一条不含糊（ro 坐标会落在行上的文字里，等于点了这一行）。
	if err := tt.Click(Tf("从最近列表移除 %s", "Remove %s from recent", filepath.Base(dirA))); err != nil {
		t.Fatalf("点不到 %s 那行的 ×：%v\n%q", dirA, err, tt.Texts())
	}
	tt.Frame()

	got := a.store.State().RecentRepos
	for _, p := range got {
		if p == dirA {
			t.Errorf("删掉了 %s，它还在最近列表里：%q", dirA, got)
		}
	}
	found := false
	for _, p := range got {
		if p == dirB {
			found = true
		}
	}
	if !found {
		t.Errorf("只该删掉那一条，但 %s 也不见了：%q", dirB, got)
	}
	if _, ok := tt.Find(dirA); ok {
		t.Errorf("删完这一行还画在面板上：%q", tt.Texts())
	}
	if _, ok := tt.Find(dirB); !ok {
		t.Errorf("另一条不该跟着消失：%q", tt.Texts())
	}
	// 点 × 只是删记录：不该顺手把 dirA 打开成一个新标签页。
	if len(a.tabs) != tabsBefore {
		t.Errorf("删一条最近记录开了标签页：%d -> %d", tabsBefore, len(a.tabs))
	}
}
