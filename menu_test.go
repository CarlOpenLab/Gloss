package main

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// menuItems 把菜单（含各层子菜单）摊平成一个列表。
func menuItems(m *mygo.Menu) []*mygo.MenuItem {
	var out []*mygo.MenuItem
	var walk func(items []*mygo.MenuItem)
	walk = func(items []*mygo.MenuItem) {
		for _, it := range items {
			out = append(out, it)
			walk(it.Submenu)
		}
	}
	walk(m.Items())
	return out
}

// menuItem 按标签找一项，找不到就直接失败 —— 标签是测试唯一认识它的方式。
func menuItem(t *testing.T, m *mygo.Menu, label string) *mygo.MenuItem {
	t.Helper()
	for _, it := range menuItems(m) {
		if it.Label == label {
			return it
		}
	}
	t.Fatalf("菜单里没有 %q", label)
	return nil
}

// clickMenuItem 点一下菜单里的某项（和用户点菜单走的是同一条路）。
func clickMenuItem(t *testing.T, m *mygo.Menu, label string) {
	t.Helper()
	it := menuItem(t, m, label)
	it.Click(it, nil)
}

func wantChecked(t *testing.T, m *mygo.Menu, label string, want bool) {
	t.Helper()
	if got := menuItem(t, m, label).IsChecked(); got != want {
		t.Errorf("菜单「%s」的勾 = %v, want %v", label, got, want)
	}
}

func wantEnabled(t *testing.T, m *mygo.Menu, label string, want bool) {
	t.Helper()
	if got := menuItem(t, m, label).IsEnabled(); got != want {
		t.Errorf("菜单「%s」可用 = %v, want %v", label, got, want)
	}
}

// 菜单里那几个键，和 keys.go 里 handleKeys 认的必须是同一组。
//
// 这两半没法互相验证 —— 真实 macOS 应用里菜单先把键吃掉，视图那条路根本
// 走不到，测试走的又只有视图那条。所以在这里把对应关系钉死：改了菜单上的
// 键，这条测试会红，提醒你去 keys.go 改另一半（反过来也一样）。
func TestMenuAccelerators(t *testing.T) {
	t.Parallel()
	m := buildAppMenu(newApp())

	want := map[string]string{
		"打开仓库…":   "CmdOrCtrl+O",
		"查看改动":    "CmdOrCtrl+1",
		"查看历史":    "CmdOrCtrl+2",
		"打开终端":    "CmdOrCtrl+3",
		"打开代码编辑器": "CmdOrCtrl+4",
		"模型设置…":   "CmdOrCtrl+,",
		"刷新":      "CmdOrCtrl+R",
		"显示侧栏":    "CmdOrCtrl+Shift+B",
		"放大代码字号":  "CmdOrCtrl+Plus",
		"缩小代码字号":  "CmdOrCtrl+-",
		"恢复默认字号":  "CmdOrCtrl+0",
		"命令栏…":    "CmdOrCtrl+K",
		"筛选文件":    "CmdOrCtrl+P",
		"新建分支…":   "CmdOrCtrl+Shift+N",
		"抓取":      "CmdOrCtrl+Shift+F",
		"拉取":      "CmdOrCtrl+Shift+P",
		"推送":      "CmdOrCtrl+Shift+U",
	}
	for label, accel := range want {
		if got := menuItem(t, m, label).Accelerator; got != accel {
			t.Errorf("「%s」的键 = %q, want %q", label, got, accel)
		}
	}

	// 一个键只能有一个主人。默认菜单坏就坏在这里：⌘R / ⌘0 / ⌘+ / ⌘−
	// 被它自己的「重新载入 / 缩放」占着，而那几个角色在原生界面上什么
	// 都不做 —— 按下去等于按了个空。
	seen := map[string]string{}
	for _, it := range menuItems(m) {
		if it.Accelerator == "" {
			continue
		}
		if prev, dup := seen[it.Accelerator]; dup {
			t.Errorf("「%s」和「%s」抢同一个键 %s", prev, it.Label, it.Accelerator)
		}
		seen[it.Accelerator] = it.Label
	}

	// 更根本的一条：网页的那几个角色根本不该出现在菜单里。它们天生带着
	// 上面说的那几个键，而且是给网页用的。
	for _, it := range menuItems(m) {
		switch it.Role {
		case mygo.RoleReload, mygo.RoleForceReload, mygo.RoleResetZoom,
			mygo.RoleZoomIn, mygo.RoleZoomOut:
			t.Errorf("菜单里不该有 %q 这个角色：它会抢走 ⌘R / ⌘0 / ⌘+ / ⌘−，"+
				"而且在这个原生界面上什么都不做", it.Role)
		}
	}
}

// 菜单里的勾和可用性跟着应用状态走：用快捷键切了 tab、收了侧栏，
// 拉开菜单时勾必须已经在新位置上。
func TestMenuMirrorsState(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	tt := ui.NewTester(a.view, 1280, 860)
	m := buildAppMenu(a)
	tt.Frame()

	wantChecked(t, m, "查看改动", true)
	wantChecked(t, m, "查看历史", false)
	wantChecked(t, m, "显示侧栏", true)
	wantChecked(t, m, "统一视图", false)
	wantChecked(t, m, "左右对照", true)
	wantEnabled(t, m, "刷新", true)

	// 这些状态都不是为菜单改的，菜单这边没人被主动通知过 ——
	// 全靠每帧那一次 syncMenu 自己追上。
	tt.Key(ui.Cmd, ui.Key2)
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyB)
	tt.Frame()
	a.setSplit(false)
	tt.Frame()
	settle(t, a)

	wantChecked(t, m, "查看改动", false)
	wantChecked(t, m, "查看历史", true)
	wantChecked(t, m, "显示侧栏", false)
	wantChecked(t, m, "统一视图", true)
	wantChecked(t, m, "左右对照", false)
}

// 没有仓库时，刷新和两个 tab 都没有作用对象，灰掉；打开仓库和字号
// 不依赖仓库，照常可点。
func TestMenuWithoutRepo(t *testing.T) {
	t.Parallel()
	m := buildAppMenu(newApp())

	wantEnabled(t, m, "刷新", false)
	wantEnabled(t, m, "查看改动", false)
	wantEnabled(t, m, "查看历史", false)
	wantEnabled(t, m, "统一视图", false)
	wantEnabled(t, m, "左右对照", false)
	wantEnabled(t, m, "新建分支…", false)
	wantEnabled(t, m, "储藏工作区改动…", false)
	wantEnabled(t, m, "打开仓库…", true)
	wantEnabled(t, m, "放大代码字号", true)
	wantEnabled(t, m, "筛选文件", true)

	// 远程三条：连仓库都没有，更谈不上远程。
	wantEnabled(t, m, "抓取", false)
	wantEnabled(t, m, "拉取", false)
	wantEnabled(t, m, "推送", false)
}

// 打开失败和没打开过是一个口径：这时候 repoPath 也记着东西（试的是哪个
// 文件夹，标题栏要摆），但刷新和两个 tab 一样没有作用对象 —— 菜单、工具栏、
// setTab 三处必须同一套判断，不然灰的灰、亮的点了没反应。
func TestMenuAfterFailedOpen(t *testing.T) {
	t.Parallel()
	a := newApp()
	a.openRepo(t.TempDir())
	settle(t, a)
	if a.state != loadFailed {
		t.Fatalf("该是失败态，实际 %v", a.state)
	}
	m := buildAppMenu(a)
	ui.NewTester(a.view, 1280, 860).Frame()

	wantEnabled(t, m, "刷新", false)
	wantEnabled(t, m, "查看改动", false)
	wantEnabled(t, m, "查看历史", false)
	wantEnabled(t, m, "储藏工作区改动…", false)
	wantEnabled(t, m, "打开仓库…", true)
}

// 点菜单里的条目和按对应的快捷键是同一条命令。
func TestMenuCommands(t *testing.T) {
	a := richApp(t)
	tt := ui.NewTester(a.view, 1280, 860)
	m := buildAppMenu(a)
	tt.Frame()

	clickMenuItem(t, m, "查看历史")
	settle(t, a)
	tt.Frame()
	if a.tab != 1 {
		t.Fatalf("点「查看历史」之后 tab = %d, want 1", a.tab)
	}

	clickMenuItem(t, m, "放大代码字号")
	settle(t, a)
	if got := a.codeSizeValue(); got != defSize+codeSizeStep {
		t.Errorf("点「放大代码字号」之后字号 = %v, want %v", got, defSize+codeSizeStep)
	}

	clickMenuItem(t, m, "显示侧栏")
	settle(t, a)
	tt.Frame()
	if a.sidebarOn {
		t.Error("点「显示侧栏」应该把侧栏收起来")
	}

	// 设置不再是主窗口里的一块模态浮层，而是它自己的窗口（issue #7 问题四）：
	// 主窗口整个露在外面，快捷键照旧归它。这正是用户要的 —— 「修改字号的
	// 时候已经生效了，但是被遮挡」，改完想看看效果，得先把设置关掉。
	//
	// 而菜单那条路仍然让位：它在系统层收键，framework 挡不到，得自己判
	// （menuDo 的 modalOn）。两边的分工照旧，只是快捷键这一边不再被挡。
	installSettingsWindowStub(t)
	a.settingsOn = true
	tt.Frame()
	a.setSection(sectionHistory)
	tt.Frame()
	before := a.tab
	tt.Key(ui.Cmd, ui.Key1)
	tt.Frame()
	if a.tab == before {
		t.Fatalf("设置窗口开着时主窗口该还活着：⌘1 要能切回改动（tab = %d）", a.tab)
	}
	if a.tab != sectionChanges {
		t.Errorf("⌘1 该切到改动，tab = %d, want %d", a.tab, sectionChanges)
	}
	// 菜单这一边相反：点「查看改动」什么都不该发生，tab 停在 ⌘1 刚给的
	// 那个位置上。菜单在系统层收键，框架的模态挡不到它，所以让位是 menuDo
	// 自己判的（modalOn）—— 少了那一判，用户在设置窗口里点一下菜单，
	// 背后的 tab 就换了。
	clickMenuItem(t, m, "查看改动")
	settle(t, a)
	tt.Frame()
	if a.tab != sectionChanges {
		t.Errorf("设置窗口开着时菜单不该在背后切 tab：tab = %d, want %d", a.tab, sectionChanges)
	}
}

// 「检查更新…」那一项归 mygo 的自动更新插件，插件只在真实的 App.Run 之前
// 注册（main.go）。测试里换成一个替身 —— 菜单里那一格照旧，但不再去碰一个
// 没装插件的调用：它要么 panic，要么卡在等主线程队列上（见 updaterMenuItem）。
func init() {
	updaterMenuItem = func() *mygo.MenuItem {
		return &mygo.MenuItem{Label: T("检查更新…", "Check for Updates…")}
	}
}
