package main

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/CarlOpenLab/Gloss/internal/gitrepo"
)

// 窗口用的是隐藏标题栏，红绿灯直接浮在内容上。侧栏顶到窗口最上边，
// 顶上那条带子得空出来，否则关闭按钮正好压在筛选框上。
//
// 无头渲染默认没有窗口控件（TitleBar 是零值），所以这里显式摆上真实
// 尺寸 —— 在本机量出来的那组数，见 screenshot_test.go 的 realTitleBar。
func TestSidebarClearsTitleBar(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	tt := ui.NewTester(a.view, 1280, 860)
	tt.SetTitleBar(realTitleBar)
	tt.Frame()
	tt.Frame()

	box, ok := tt.Find("筛选分支")
	if !ok {
		t.Fatalf("找不到侧栏的筛选框：%q", tt.Texts())
	}
	if box.Y < realTitleBar.Height {
		t.Errorf("筛选框顶边 y=%.0f，红绿灯占到 y=%.0f —— 被压住了",
			box.Y, realTitleBar.Height)
	}
}

// 红绿灯浮在窗口左上角。侧栏开关（现在在工具栏左端，见 toolbar）要让开它们，
// 项目行则从标题栏下沿开始，不能和窗口按钮抢同一块地方。
func TestSidebarChromeClearsTrafficLights(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	tt := ui.NewTester(a.view, 1280, 860)
	tt.SetTitleBar(realTitleBar)
	tt.Frame()
	tt.Frame()

	hide, ok := tt.Find("隐藏侧栏")
	if !ok {
		t.Fatalf("工具栏上找不到隐藏侧栏按钮：%q", tt.Texts())
	}
	if minX := realTitleBar.Left + 8; hide.X < minX {
		t.Errorf("侧栏开关左边 x=%.0f，离窗口按钮（右沿 x=%.0f）太近了，至少该到 %.0f",
			hide.X, realTitleBar.Left, minX)
	}

	tab, ok := tt.Find(a.repoName)
	if !ok {
		t.Fatalf("侧栏里找不到项目行：%q", tt.Texts())
	}
	if tab.Y < realTitleBar.Height {
		t.Errorf("项目行顶边 y=%.0f 压在标题栏里（高 %.0f）", tab.Y, realTitleBar.Height)
	}
}

// 项目路径不占侧栏的常驻位置。
//
// 常驻显示完整路径会让侧栏项目行变得很长，也会把项目名挤到看不清。现在
// 路径只在项目行的悬停提示里：不占地方，想看时悬停就有。
func TestProjectPathOnlyOnRowTooltip(t *testing.T) {
	t.Parallel()
	a := richApp(t)

	tt := ui.NewTester(a.view, 1280, 860)
	tt.SetTitleBar(realTitleBar)
	tt.Frame()
	tt.Frame()

	tab, ok := tt.Find(a.repoName)
	if !ok {
		t.Fatalf("侧栏里找不到项目行：%q", tt.Texts())
	}
	if tab.X >= a.sidebarWidth(nil) {
		t.Fatalf("找到的 %q 不在项目侧栏里（x=%.0f）：%q", a.repoName, tab.X, tt.Texts())
	}
	// 完整路径不该常驻；只有悬停提示才该给出它。
	if tt.HasText(a.repoPath) {
		t.Errorf("项目路径不该常驻显示：%q", tt.Texts())
	}

	tt.Move(tab.X+tab.W/2, tab.Y+tab.H/2)
	// 框架的 tooltip 要悬停满 600ms 才画（ui/tooltip.go 的 tooltipDelay）。
	//
	// 等它靠 Advance 而不是 time.Sleep：Tester 的时钟是冻住的（v0.9.0 起
	// rt.clock 指向 Tester.Now，只有 Advance 推得动它），睡再久钟面也不走，
	// 悬停时长永远是 0。
	tt.Advance(700 * time.Millisecond)
	if !tt.HasText(a.repoPath) {
		t.Errorf("悬停在项目标签上该给出完整路径 %q：%q", a.repoPath, tt.Texts())
	}
}

// 项目行上只有项目名。分支属于下面的独立行和分支树，不该被拼进项目名里。
func TestProjectRowShowsNameOnly(t *testing.T) {
	t.Parallel()
	a := richApp(t)

	tt := ui.NewTester(a.view, 1280, 860)
	tt.SetTitleBar(realTitleBar)
	tt.Frame()
	tt.Frame()

	if _, ok := tt.Find(a.repoName); !ok {
		t.Fatalf("侧栏里找不到项目行：%q", tt.Texts())
	}
	for _, s := range tt.Texts() {
		if strings.Contains(s, a.repoName) && strings.Contains(s, a.branch) {
			t.Errorf("项目行不该把分支名拼进项目名，实际 %q", s)
		}
	}
}

// 切换激活项目时，项目行的宽高不能跟着变。
//
// 项目行不再有展开内容，激活只换底色和文字颜色；这条盯的是横向抖动：
// 曾经激活态把名字换成 semibold，字宽多一个多百分点，横向边界就会跟着跳。
func TestProjectSwitchKeepsRowWidthStill(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	a.openInNewTab(a.repoPath)

	dir2 := t.TempDir()
	runGit(t, dir2, "init", "-b", "main")
	runGit(t, dir2, "config", "user.email", "test@example.com")
	runGit(t, dir2, "config", "user.name", "Test")
	writeFile(t, filepath.Join(dir2, "a.go"), "package main\n")
	runGit(t, dir2, "add", ".")
	runGit(t, dir2, "commit", "-m", "init")
	a.openInNewTab(dir2)
	settle(t, a)

	// 名字换成不会和别处撞车的两串，好在测试里定位这两个标签
	a.tabs[0].name = "zz-alpha"
	a.tabs[1].name = "zz-beta-longer"

	tt := ui.NewTester(a.view, 1280, 860)
	still(tt)
	tt.Frame()
	tt.SetTitleBar(realTitleBar)

	boxes := func() map[string]ui.Rect {
		tt.Frame()
		out := map[string]ui.Rect{}
		for _, s := range []string{"zz-alpha", "zz-beta-longer", T("添加项目", "Add Project")} {
			r, ok := tt.Find(s)
			if !ok {
				t.Fatalf("界面上找不到 %q：%q", s, tt.Texts())
			}
			out[s] = r
		}
		return out
	}

	before := boxes()
	for _, active := range []int{0, 1} {
		a.activeTab = active
		after := boxes()
		for name, r := range before {
			got := after[name]
			if got.X != r.X || got.W != r.W || got.H != r.H {
				t.Errorf("激活第 %d 个项目后 %q 横向尺寸变了：%+v → %+v",
					active, name, r, got)
			}
		}
	}
}

// 工具栏在主工作卡片里：侧栏收起时要给红绿灯留出位置，侧栏开着时则贴着
// 侧栏右边缘，不再额外缩进。
func TestToolbarHugsSidebarEdge(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	a.sidebarOn = false

	tt := ui.NewTester(a.view, 1280, 860)
	// 侧栏宽度是一条 260ms 的动画：这里量的是「摆定之后」的位置，不是
	// 动画的半途。无头渲染每帧的耗时随内容变，靠「画两帧」等它落定不成立，
	// 直接关掉动效。
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.SetTitleBar(realTitleBar)
	tt.Frame()
	tt.Frame()

	// 侧栏收起时工具栏左端是 [命令面板][设置][显示侧栏] 三颗，第一颗因此
	// 是命令面板。
	first, ok := tt.Find(T("命令面板", "Command Palette"))
	if !ok {
		t.Fatalf("侧栏收起时找不到命令面板：%q", tt.Texts())
	}
	if minX := realTitleBar.Left + shellCardGap; first.X < minX {
		t.Errorf("侧栏收起时第一个工具栏控件左边 x=%.0f，该给系统红绿灯留到 %.0f", first.X, minX)
	}

	show, ok := tt.Find(T("显示侧栏", "Show Sidebar"))
	if !ok {
		t.Fatalf("侧栏收起时找不到显示按钮：%q", tt.Texts())
	}
	seg, ok := tt.Find("改动")
	if !ok {
		t.Fatalf("找不到工具栏的视图切换：%q", tt.Texts())
	}
	if seg.X <= show.X {
		t.Errorf("视图切换 x=%.0f 没有排在显示侧栏按钮 x=%.0f 右边", seg.X, show.X)
	}

	// 侧栏开着的时候，那三颗回到侧栏顶栏，工具栏左端直接是视图切换 ——
	// 它该贴着侧栏右边缘起排，不再额外缩进。
	a.sidebarOn = true
	tt.Frame()
	tt.Frame()
	seg2, ok := tt.Find("改动")
	if !ok {
		t.Fatalf("侧栏开着时找不到工具栏的视图切换：%q", tt.Texts())
	}
	if want := float32(sidebarWidth) + shellCardGap + 12; seg2.X < want || seg2.X > want+8 {
		t.Errorf("侧栏开着时工具栏第一个控件左边 x=%.0f，该贴着侧栏右边缘的 %.0f",
			seg2.X, want)
	}
}

// 命令面板、设置、侧栏开关三颗，顺序固定，两颗始终紧挨着开关。
//
// 展开时它们在侧栏顶栏（红绿灯右边）；侧栏一收起整块滑走，三颗一并搬到
// 工具栏左端 —— 不放那儿就一个都点不到，也没有把侧栏放回来的入口了。
func TestUtilityClusterFollowsSidebar(t *testing.T) {
	a := richApp(t)
	tt := ui.NewTester(a.view, 1280, 860)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.SetTitleBar(realTitleBar)
	tt.Frame()
	settle(t, a)
	tt.Frame()

	// 展开态：三颗在侧栏顶栏，顺序 [命令面板][设置][隐藏侧栏]，都在侧栏
	// 那一栏里（x 不超过侧栏宽度），并给红绿灯让出位置。
	search, ok := tt.Find(T("命令面板", "Command Palette"))
	if !ok {
		t.Fatalf("侧栏顶栏找不到命令面板：%q", tt.Texts())
	}
	settings, ok := tt.Find(T("模型设置…", "Model Settings…"))
	if !ok {
		t.Fatalf("侧栏顶栏找不到模型设置：%q", tt.Texts())
	}
	hide, ok := tt.Find(T("隐藏侧栏", "Hide Sidebar"))
	if !ok {
		t.Fatalf("侧栏顶栏找不到侧栏开关：%q", tt.Texts())
	}
	if !(search.X < settings.X && settings.X < hide.X) {
		t.Errorf("三颗该按 [命令面板][设置][开关] 排，实际 x=%.0f / %.0f / %.0f",
			search.X, settings.X, hide.X)
	}
	if want := float32(sidebarWidth) - 3*(shellIconButtonW+shellIconButtonGap) + shellIconButtonGap - 9; search.X != want {
		t.Errorf("展开态图标组左边 x=%.0f，该贴齐侧栏右侧并留 9px 内距（want %.0f）", search.X, want)
	}
	if wantY := (max(float32(shellTopBar), realTitleBar.Height) - shellIconButtonH) / 2; search.Y != wantY || settings.Y != wantY || hide.Y != wantY {
		t.Errorf("展开态三颗图标应固定在标题栏垂直中线 y=%.0f，实际 %.0f / %.0f / %.0f",
			wantY, search.Y, settings.Y, hide.Y)
	}
	if hide.X+hide.W > sidebarWidth {
		t.Errorf("开关右边 x=%.0f 探出侧栏（宽 %d）了", hide.X+hide.W, sidebarWidth)
	}
	if minX := realTitleBar.Left + 8; search.X < minX {
		t.Errorf("第一颗左边 x=%.0f，该给系统红绿灯留到 %.0f", search.X, minX)
	}
	// 第三颗（侧栏开关）和「项目」行那颗 + 对齐：下面那个 + 是这一栏右端
	// 唯一的参照，开关挂在它正上方，两行右边才收在一处。
	plus, ok := tt.Find(T("添加项目", "Add Project"))
	if !ok {
		t.Fatalf("项目行找不到 + 按钮：%q", tt.Texts())
	}
	if d := (hide.X + hide.W/2) - (plus.X + plus.W/2); d > 1 || d < -1 {
		t.Errorf("侧栏开关中心 x=%.1f 和 + 中心 x=%.1f 没对齐（差 %.1f）",
			hide.X+hide.W/2, plus.X+plus.W/2, d)
	}

	// 收起态：三颗搬到工具栏左端，顺序不变。
	a.setSidebar(false)
	tt.Frame()
	tt.Frame()
	if tt.HasText(T("隐藏侧栏", "Hide Sidebar")) {
		t.Error("收起后侧栏顶栏该整块滑走")
	}
	search2, ok := tt.Find(T("命令面板", "Command Palette"))
	if !ok {
		t.Fatalf("收起后工具栏找不到命令面板：%q", tt.Texts())
	}
	settings2, ok := tt.Find(T("模型设置…", "Model Settings…"))
	if !ok {
		t.Fatalf("收起后工具栏找不到模型设置：%q", tt.Texts())
	}
	show, ok := tt.Find(T("显示侧栏", "Show Sidebar"))
	if !ok {
		t.Fatalf("收起后工具栏找不到显示侧栏开关：%q", tt.Texts())
	}
	if !(search2.X < settings2.X && settings2.X < show.X) {
		t.Errorf("收起后三颗该还是这个顺序，实际 x=%.0f / %.0f / %.0f",
			search2.X, settings2.X, show.X)
	}
	if want := sidebarControlsLeft(realTitleBar); search2.X != want {
		t.Errorf("收起态图标组左边 x=%.0f，该固定在标题栏位置 %.0f", search2.X, want)
	}
	if search2.Y != search.Y || settings2.Y != settings.Y || show.Y != hide.Y {
		t.Errorf("收起侧栏时三颗图标的垂直位置不该跳：展开 %.0f / %.0f / %.0f，收起 %.0f / %.0f / %.0f",
			search.Y, settings.Y, hide.Y, search2.Y, settings2.Y, show.Y)
	}

	// 收起态两颗都点得开，开关点得回来。
	installSettingsWindowStub(t)
	if err := tt.Click(T("模型设置…", "Model Settings…")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.settingsOn {
		t.Error("收起态点设置该打开设置窗口")
	}
	// 设置在它自己的窗口里，Esc 也归那个窗口收（见 settings.go 的 settingsDialog）
	a.closeSettings()
	tt.Frame()
	if err := tt.Click(T("命令面板", "Command Palette")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.palette.on {
		t.Error("收起态点命令面板该打开命令栏")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if err := tt.Click(T("显示侧栏", "Show Sidebar")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if !a.sidebarOn {
		t.Error("点显示侧栏该把侧栏放回来")
	}
}

// 「Fork 式布局」的形式化定义：提交列表在上、文件列表在下 —— 也就是上下分，
// 不是左右分。
//
// 锚点得挑屏幕上唯一的文本。两栏栏头里那句「N 个文件」工具栏上也有一个
// （工作区的文件数），Find 返回先遍历到的那个，拿它当锚点会量到工具栏上去。
// 所以上栏用「N 个提交」，下栏用筛选框。
//
// 两栏左边缘**不再要求相等**：历史 tab 里文件列表左边多一栏提交详情
// （commitdetail.go），文件列表因此整体右移一栏。这里守的是「文件列表在
// 提交列表下面、且不探到它左边」，那才是「上下分」的本意 —— 具体右移多少
// 由详情栏的宽度说，那一栏在改动 tab 里根本不出现。
func TestForkLayoutPanesStack(t *testing.T) {
	t.Parallel()
	a := graphApp(t)
	tt := ui.NewTester(a.view, 1280, 1100)
	a.setTab(1)
	settle(t, a)
	tt.Frame()
	tt.Frame()

	cmBox, ok := tt.Find(strconv.Itoa(len(a.commits)) + " 个提交")
	if !ok {
		t.Fatalf("找不到提交栏头（%d 个提交）：%q", len(a.commits), tt.Texts())
	}
	fileBox, ok := tt.Find("筛选文件")
	if !ok {
		t.Fatalf("找不到文件栏的筛选框：%q", tt.Texts())
	}

	if cmBox.Y >= fileBox.Y {
		t.Errorf("提交列表顶边 y=%.0f 不低于文件列表的 y=%.0f —— 该是上下分",
			cmBox.Y, fileBox.Y)
	}
	if fileBox.X < cmBox.X {
		t.Errorf("文件列表探到提交列表左边去了（%.0f < %.0f）—— 那是左右分",
			fileBox.X, cmBox.X)
	}
	if want := float32(sidebarWidth) + shellCardGap + 12; cmBox.X != want {
		t.Errorf("主区左边缘 x=%.0f, want %.0f（侧栏 %d + 卡片间距 %d + 内边距 12）",
			cmBox.X, want, sidebarWidth, shellCardGap)
	}
	// 文件列表右移的那一栏正是提交详情，中间隔着那条 1px 分隔条
	if want := float32(sidebarWidth) + shellCardGap + 12 + detailPaneW + paneSplitterW; fileBox.X != want {
		t.Errorf("文件列表左边缘 x=%.0f, want %.0f（侧栏 + 卡片间距 + 详情栏 %v + 分隔条 %v + 内边距 12）",
			fileBox.X, want, detailPaneW, paneSplitterW)
	}

	// 下半区内部：文件列表在 diff 左边。「已 review」是 diff 文件头里的勾选框，
	// 别处没有，正好当 diff 那一侧的坐标。
	diffBox, ok := tt.Find("已 review")
	if !ok {
		t.Fatalf("diff 的文件头没画出来：%q", tt.Texts())
	}
	if diffBox.X <= fileBox.X {
		t.Errorf("diff（x=%.0f）不在文件列表（x=%.0f）右边", diffBox.X, fileBox.X)
	}
}

// 分组行整行可点：点哪儿都是收起/展开，不是只有一个 12px 的小三角能点。
//
// 顺带盯住收起之后「分组自己还在」—— 收起的是内容，不是把整节一起藏掉。
func TestRefGroupToggles(t *testing.T) {
	t.Parallel()
	a := graphApp(t)
	tt := ui.NewTester(a.view, 1280, 1100)
	tt.Frame()
	settle(t, a)
	tt.Frame()

	if !tt.HasText("feat1") {
		t.Fatalf("展开态该看得到分支：%q", tt.Texts())
	}

	if err := tt.Click("本地分支"); err != nil {
		t.Fatalf("点不到分组行：%v", err)
	}
	tt.Frame()
	if !tt.HasText("本地分支") {
		t.Errorf("收起之后分组标题不该跟着消失：%q", tt.Texts())
	}
	// 判据只用 feat1/feat2：工具栏那个分支 chip 也写着 main，拿 main 当
	// 探针收不收起都是「找得到」。
	for _, gone := range []string{"feat1", "feat2"} {
		if tt.HasText(gone) {
			t.Errorf("收起之后不该还看得到 %q：%q", gone, tt.Texts())
		}
	}

	if err := tt.Click("本地分支"); err != nil {
		t.Fatalf("再点一次：%v", err)
	}
	tt.Frame()
	if !tt.HasText("feat1") {
		t.Errorf("再点一下该展开回来：%q", tt.Texts())
	}
}

// 选中/悬停的底色块是一颗独立的胶囊：上下各留一道缝，左右对称地收进来。
//
// 这条是扫像素的 —— 因为它盯的那个 bug 肉眼不容易说清、却一眼看得出来：
// 底色块原来用 FillHeight（height:100%），而百分比高度会把上下 Margin 顶掉，
// 写 Margin(1) 量出来还是整整 24。于是每一行的底色首尾相连，一列扫下来是
// 一整块板子，不是一颗颗选中项。
func TestTreeSelectionIsPill(t *testing.T) {
	t.Parallel()
	a := graphApp(t)
	settle(t, a)
	// 这条量的是选中底带压在侧栏上的亮度差，阈值按实色底调的：关掉亚克力
	// 的默认 30%，别让窗口底的 alpha 把这套像素读数搅进来。
	a.bgOpacity = 1
	for _, ref := range a.refs {
		if ref.Name == "feat1" {
			a.refSel = refLeaf + ref.Full
		}
	}
	if a.refSel == "" {
		t.Fatal("夹具里没有 feat1")
	}

	tt := ui.NewTester(a.view, 1280, 860)
	tt.SetDark(true)
	tt.Frame()
	tt.Frame()
	// 选中底带带 120ms 的颜色过渡（widgets.go 的 fadeColors），而 Tester 的
	// 时钟是冻住的（v0.9.0 起只有 Advance 推得动它）：不推过这 120ms，量到的
	// 是过渡进行到一半的那个色，比静息的底带暗一档，0.132 那道门槛就把它
	// 判成「没有底色」。
	tt.Advance(300 * time.Millisecond)
	img := tt.Image()

	// 像素是预乘的：取色前先除以 alpha 还原成直通色（底带边缘的抗锯齿
	// 像素带 alpha，不还原会量成偏暗）。
	rgb := func(x, y int) (float32, float32, float32) {
		r, g, b, al := img.At(x, y).RGBA()
		if al == 0 {
			return 0, 0, 0
		}
		return float32(r*255/al) / 255, float32(g*255/al) / 255, float32(b*255/al) / 255
	}

	// lum 是同一套还原之后的相对亮度。
	lum := func(x, y int) float32 {
		r, g, b := rgb(x, y)
		return 0.2126*r + 0.7152*g + 0.0722*b
	}

	// bandLum 是「亮到算底带」的门槛。
	//
	// 判据从「偏蓝」换成亮度了：设计规范把选中底带从中性的灰阶里取色
	// （见 palette.selection），不再用强调色淡染，所以 b-r 这条老判据
	// 在底带上约等于 0，量不出任何东西。亮度这一头分得很开 —— 窗口底
	// #141418 的亮度约 0.080、悬停约 0.126、选中底带约 0.138，0.132 落在
	// 悬停和选中之间，既认得出选中，又不会把悬停误当选中。
	const bandLum = 0.132

	// bandRow 判断 y 这一行是不是选中底带：数整行里「够亮」的像素占比。
	//
	// 占比而不是「有没有」——分组行的灰字和折叠箭头也够亮，但那只是一条细线，
	// 铺不满一行；底带铺满整行，占比接近 1。老判据靠色相把灰字排除在外，
	// 换成亮度之后灰字和底带同色了，只能改用「铺开没有」来分。
	bandRow := func(y int) bool {
		lit := 0
		for x := treePadX; x < sidebarWidth-treePadX; x++ {
			if lum(x, y) > bandLum {
				lit++
			}
		}
		return float32(lit)/float32(sidebarWidth-2*treePadX) > 0.5
	}

	label, ok := tt.Find("feat1")
	if !ok {
		t.Fatalf("侧栏里找不到 feat1：%q", tt.Texts())
	}
	// 名字左边 20 是箭头那一槽：在胶囊里面，又没有文字干扰
	col := int(label.X) - 20
	if col < 0 {
		t.Fatalf("feat1 的 x=%.0f 太靠左，量不了", label.X)
	}

	top, bot := -1, -1
	for y := int(label.Y) - 20; y < int(label.Y+label.H)+20; y++ {
		if bandRow(y) { // 整行都亮 = 底带
			if top < 0 {
				top = y
			}
			bot = y
		}
	}
	if top < 0 {
		t.Fatal("选中行没画出底色")
	}
	if h := bot - top + 1; h != treeRowH-2*treeSelInset {
		t.Errorf("选中底色高 %d，want %d —— 顶满整行就又连成一整块板子了",
			h, treeRowH-2*treeSelInset)
	}
	if mid := float32(top+bot) / 2; mid < label.Y+label.H/2-1 || mid > label.Y+label.H/2+1 {
		t.Errorf("底色中心 y=%.0f 和这一行文字的中心 y=%.0f 没对齐",
			mid, label.Y+label.H/2)
	}

	// 左右边界：两边都该收进来 treePadX，且左右对称
	y := (top + bot) / 2
	left, right := -1, -1
	for x := range sidebarWidth {
		if lum(x, y) > bandLum {
			if left < 0 {
				left = x
			}
			right = x
		}
	}
	if left != treePadX {
		t.Errorf("底色左边 x=%d，want %d", left, treePadX)
	}
	if want := sidebarWidth - treePadX - 1; right != want {
		t.Errorf("底色右边 x=%d，want %d（两侧留白要对称）", right, want)
	}
}

// 目录行同理：整行可点，收起后里面的文件就不列了。
func TestFileDirToggles(t *testing.T) {
	t.Parallel()
	a := scrollApp(t)
	tt := ui.NewTester(a.view, 1280, 1100)
	a.setTab(1)
	settle(t, a)
	tt.Frame()

	if !tt.HasText("target.txt") {
		t.Fatalf("展开态该看得到文件：%q", tt.Texts())
	}

	if err := tt.Click("m"); err != nil {
		t.Fatalf("点不到目录行：%v", err)
	}
	tt.Frame()
	if !tt.HasText("m") {
		t.Errorf("收起之后目录名不该跟着消失：%q", tt.Texts())
	}
	if tt.HasText("target.txt") {
		t.Errorf("收起之后不该还列出目录里的文件：%q", tt.Texts())
	}

	// 收起状态下点文件树里的别的文件，不该把收起的目录又弹开
	if err := tt.Click("huge1.txt"); err != nil {
		t.Fatalf("点不到 huge1.txt：%v", err)
	}
	tt.Frame()
	if tt.HasText("target.txt") {
		t.Errorf("点别处不该把收起的目录弹开：%q", tt.Texts())
	}
}

// 窄窗口下工具栏把摆不下的控件收进「»」—— 收的该是次要的：窗口最小宽度
// （720）下，「改动 / 历史」还得在。
//
// 这条曾经是反的：左边那块「仓库名 + 路径」有 300 的宽度上限，而窗口收到
// 720 时主区只剩 440 —— 它一个人就吃掉大半条带子，于是连 tab 切换都被挤
// 进「»」菜单里，那是主区唯一的导航。
func TestToolbarKeepsTabsWhenNarrow(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	tt := ui.NewTester(a.view, 720, 620)
	still(tt)
	tt.Frame()
	tt.SetTitleBar(realTitleBar)
	tt.Frame()

	for _, want := range []string{"改动", "历史"} {
		if !tt.HasText(want) {
			t.Errorf("最小宽度下 %q 不该被收进「»」：%q", want, tt.Texts())
		}
	}
	if !tt.HasText(a.repoName) {
		t.Errorf("仓库名任何宽度下都该在：%q", tt.Texts())
	}
}

// 「几个文件」只在文件栏栏头报一次。曾经工具栏上也报一遍，两行隔几十像素
// 摆同一个数字，不是强调，是啰嗦。
func TestFileCountReportedOnce(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	tt := ui.NewTester(a.view, 1280, 860)
	still(tt)
	tt.Frame()
	tt.SetTitleBar(realTitleBar)
	tt.Frame()

	if n := countText(tt.Texts(), strconv.Itoa(len(a.files))+" 个文件"); n != 1 {
		t.Errorf("「%d 个文件」该只出现一次，实际 %d 次：%q", len(a.files), n, tt.Texts())
	}
}

// 顶栏按语义归组：刷新和远程（抓取 / 拉取 / 推送）是一组，紧跟在四格视图
// 切换右边；统一 / 左右对照另起一组，在远程组右边。右侧不再摆这些按钮。
func TestToolbarGroupsRepositoryActionsLeftOfSplitToggle(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	a.remotes = []string{"origin"}
	tt := ui.NewTester(a.view, 1280, 860)
	still(tt)
	tt.Frame()

	refresh, okRefresh := tt.Find("刷新")
	fetch, okFetch := tt.Find("抓取")
	pull, okPull := tt.Find("拉取")
	push, okPush := tt.Find("推送")
	split, okSplit := tt.Find("Split")
	if !okRefresh || !okFetch || !okPull || !okPush || !okSplit {
		t.Fatalf("顶栏缺按钮：刷新=%v 抓取=%v 拉取=%v 推送=%v Split=%v（%q）",
			okRefresh, okFetch, okPull, okPush, okSplit, tt.Texts())
	}
	order := []struct {
		name string
		x    float32
	}{
		{"刷新", refresh.X},
		{"抓取", fetch.X},
		{"拉取", pull.X},
		{"推送", push.X},
		{"左右对照", split.X},
	}
	for i := 1; i < len(order); i++ {
		if order[i].x <= order[i-1].x {
			t.Errorf("%s 该在 %s 右边：%s x=%.0f，%s x=%.0f",
				order[i].name, order[i-1].name,
				order[i-1].name, order[i-1].x, order[i].name, order[i].x)
		}
	}
	// 整组都在左半边：旧布局里刷新与远程组贴着窗口右沿。
	if split.X > 760 {
		t.Errorf("刷新/远程/对照三组该收到左侧，左右对照 x=%.0f", split.X)
	}
}

// 刷新过程中工具栏按钮零偏移：无论是在 ready 还是 loading 态，
// 刷新和设置按钮的 X 坐标严格一致，不产生任何横向抖动。
func TestRefreshLoadingLayoutDoesNotShift(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	tt := ui.NewTester(a.view, 1280, 860)
	tt.Frame()

	refreshReady, ok1 := tt.Find("刷新")
	settingsReady, ok2 := tt.Find("模型设置…")
	if !ok1 || !ok2 {
		t.Fatalf("找不到工具栏按钮: %v %v", ok1, ok2)
	}

	// 切换到刷新中状态
	a.state = loadLoading
	tt.Frame()

	refreshLoading, _ := tt.Find("刷新")
	settingsLoading, _ := tt.Find("模型设置…")

	if refreshLoading.X != refreshReady.X {
		t.Errorf("刷新按钮 X 坐标偏移：ready=%.1f, loading=%.1f", refreshReady.X, refreshLoading.X)
	}
	if settingsLoading.X != settingsReady.X {
		t.Errorf("设置按钮 X 坐标偏移：ready=%.1f, loading=%.1f", settingsReady.X, settingsLoading.X)
	}
}

// 暂存/取消暂存时不展示工具栏操作文字，避免剧烈拉扯工具栏造成页面抖动。
func TestStageOpDoesNotShowInToolbar(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	tt := ui.NewTester(a.view, 1280, 860)
	tt.Frame()

	// 模拟正在暂存
	a.op = gitrepo.OpStage
	a.opName = "正在暂存 README.md"
	tt.Frame()

	if tt.HasText("正在暂存 README.md") {
		t.Error("暂存属于瞬时操作，不应在工具栏插入长文字导致抖动")
	}

	// 模拟耗时写操作（如拉取），应展示在 Spacer 之前
	a.op = gitrepo.OpPull
	a.opName = "正在拉取…"
	tt.Frame()

	if !tt.HasText("正在拉取…") {
		t.Error("远程写操作应在工具栏提示")
	}
}

// 刷新同一个仓库时，侧栏分支树、筛选框与底部提交栏必须平稳保留，
// 绝不能在加载期间卸载闪烁或变成空状态。
func TestReloadKeepsSidebarAndCommitBoxMounted(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	tt := ui.NewTester(a.view, 1280, 860)
	settle(t, a)
	tt.Frame()

	// 确认准备就绪时存在分支树与提交栏
	if !tt.HasText("筛选分支") {
		t.Fatal("准备就绪时侧栏应有分支筛选框")
	}
	if !tt.HasText("提交信息") {
		t.Fatal("准备就绪时应有底部提交框")
	}

	// 触发重新加载同一个仓库（模拟刷新中）
	a.state = loadLoading
	a.loadingPath = a.repoPath
	a.refsState = loadLoading
	tt.Frame()

	// 刷新期间侧栏与提交栏继续平稳驻留，绝不卸载
	if !tt.HasText("筛选分支") {
		t.Errorf("刷新期间侧栏分支筛选框被卸载闪烁：%q", tt.Texts())
	}
	if tt.HasText("正在读分支…") {
		t.Errorf("已有分支时刷新期间不该闪现「正在读分支…」：%q", tt.Texts())
	}
	if !tt.HasText("提交信息") {
		t.Errorf("刷新期间底部提交框被卸载闪烁：%q", tt.Texts())
	}

	// 模拟真实 a.reload() 调用
	settle(t, a)
	a.reload()
	tt.Frame()
	t.Logf("Texts after a.reload(): %v", tt.Texts())
	if !tt.HasText("筛选分支") {
		t.Errorf("调用 a.reload() 第一帧侧栏分支筛选框被卸载闪烁：%q", tt.Texts())
	}
	if tt.HasText("正在读分支…") {
		t.Errorf("调用 a.reload() 第一帧已有分支时不该闪现「正在读分支…」：%q", tt.Texts())
	}
	if !tt.HasText("提交信息") {
		t.Errorf("调用 a.reload() 第一帧底部提交框被卸载闪烁：%q", tt.Texts())
	}

	settle(t, a)
	tt.Frame()
	t.Logf("Texts after settle: %v", tt.Texts())
	if !tt.HasText("筛选分支") {
		t.Errorf("刷新完成侧栏分支筛选框缺失：%q", tt.Texts())
	}
	if !tt.HasText("main") {
		t.Errorf("刷新完成分支 main 缺失：%q", tt.Texts())
	}
}

// 测试快速暂存写操作（OpStage / OpUnstage）期间，提交按钮和快捷键提示不闪烁禁用。
func TestStagingOpKeepsCommitButtonAndHintStable(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	tt := ui.NewTester(a.view, 1280, 860)
	settle(t, a)
	tt.Frame()

	// 模拟已暂存 1 个文件并输入提交信息
	a.commitMsg = "test commit"
	a.allFiles[0].Section = gitrepo.SectionStaged
	tt.Frame()

	if !a.canCommit() {
		t.Fatal("有暂存和消息时应允许提交")
	}
	// 快捷键文案过 K()：屏幕上显示的是平台翻译后的（Windows 是 Ctrl+Enter），
	// 断言写死 ⌘⏎ 的话只在 macOS 上成立。
	if !tt.HasText(K("⌘⏎")) {
		t.Fatal("允许提交时应显示提交快捷键提示")
	}

	// 模拟点击暂存另一个文件，触发 OpStage
	a.op = gitrepo.OpStage
	tt.Frame()

	if !a.canCommit() {
		t.Error("暂存写操作进行中，canCommit 不应闪退禁用导致透明度闪烁")
	}
	if !tt.HasText(K("⌘⏎")) {
		t.Error("暂存写操作进行中，提交快捷键提示不应闪退消失")
	}
}

// 测试干净仓库（无改动）刷新时，主区提示稳定不出现闪烁。
func TestCleanRepoReloadDoesNotFlickerEmptyMessage(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	// 将所有文件标记为无改动（空列表）
	a.files = nil
	a.allFiles = nil
	a.tree = nil
	tt := ui.NewTester(a.view, 1280, 860)
	settle(t, a)
	tt.Frame()

	if !tt.HasText("没有未提交的改动") {
		t.Fatalf("干净仓库主区应显示无未提交改动：%q", tt.Texts())
	}

	// 刷新第一帧
	a.state = loadLoading
	a.loadingPath = a.repoPath
	tt.Frame()

	if !tt.HasText("没有未提交的改动") {
		t.Errorf("刷新第一帧不该将干净仓库提示换成转圈或空白：%q", tt.Texts())
	}
	if tt.HasText("正在读取仓库…") {
		t.Errorf("已有仓库刷新时不应在主区居中闪现「正在读取仓库…」：%q", tt.Texts())
	}
}

// 文件栏栏头在「部分暂存」（既有已暂存又有未暂存）时不该折行。
//
// 这条曾经是坏的：栏头把勾选框、文件数、两颗文字药丸和一组增删总数挤在
// 300px 里，半暂存时四样一起出现，摆不下就各自折成两行，整条栏头看着像
// 碎了。现在栏头只留勾选框与文件数，多余的都去掉了。
func TestFileHeaderNoWrapWhenHalfStaged(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	runGit(t, a.repoPath, "add", "README.md")
	a.reload()
	settle(t, a)

	tt := ui.NewTester(a.view, 1280, 860)
	still(tt)
	tt.Frame()
	tt.SetTitleBar(realTitleBar)
	tt.Frame()

	box, ok := tt.Find(strconv.Itoa(len(a.files)) + " 个文件")
	if !ok {
		t.Fatalf("找不到文件栏头：%q", tt.Texts())
	}
	// 单行 11px 的字高在 13 上下；折成两行会到 26 往上。
	if box.H > 20 {
		t.Errorf("部分暂存时文件栏头折行了：高 %.0f", box.H)
	}
}

// 增删总数只在栏脚「总计」里报一次。曾经栏头也摆一份，两处相隔几十像素
// 报同一个数字 —— 和「几个文件」是同一条规则。
func TestFileTotalsReportedOnce(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	tt := ui.NewTester(a.view, 1280, 860)
	still(tt)
	tt.Frame()
	tt.SetTitleBar(realTitleBar)
	tt.Frame()

	add := "+" + strconv.Itoa(a.totalAdd())
	if n := countText(tt.Texts(), add); n != 1 {
		t.Errorf("「%s」该只在栏脚报一次，实际 %d 次：%q", add, n, tt.Texts())
	}
}

// 窄窗口下提交栏底部的动作按钮不能被顶出窗口右边。
//
// 主区放不下「状态 + 预检 + AI 生成 + 提交」一行时，提交栏要折成两行，
// 而不是让提交按钮跑到窗口外面去 —— 那是用户唯一必须够得着的一颗按钮。
func TestCommitBarKeepsActionsWhenNarrow(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	tt := ui.NewTester(a.view, 720, 620)
	still(tt)
	tt.Frame()
	tt.SetTitleBar(realTitleBar)
	tt.Frame()

	btn, ok := tt.Find("提交")
	if !ok {
		t.Fatalf("窄窗口下找不到提交按钮：%q", tt.Texts())
	}
	if btn.X+btn.W > 720+1 {
		t.Errorf("提交按钮右边缘 x=%.0f 出了 720 的窗口", btn.X+btn.W)
	}
	if btn.Y+btn.H > 620+1 {
		t.Errorf("提交按钮下边缘 y=%.0f 出了 620 的窗口", btn.Y+btn.H)
	}
}

// 窄窗口下分支对比弹窗整块收进窗口：标题、基准/对比选择器、退出按钮都还在
// 可视区内。以前它是一条钉在卡片里的对比栏（compareBar），720 宽下选择器把
// 「退出对比」顶到窗口外；现在是走 specModalSticky 的模态，MaxWidth/MaxHeight
// 按窗口收，这件事由它自己保证。
func TestCompareModalFitsNarrowWindow(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	a.startCompare("main", "feature")
	a.compare.state = loadReady

	tt := ui.NewTester(a.view, 720, 620)
	still(tt)
	tt.Frame()
	tt.SetTitleBar(realTitleBar)
	tt.Frame()

	exit, ok := tt.Find("退出对比")
	if !ok {
		t.Fatalf("窄窗口下找不到退出对比按钮：%q", tt.Texts())
	}
	if exit.X+exit.W > 720+1 {
		t.Errorf("退出对比右边缘 x=%.0f 出了 720 的窗口", exit.X+exit.W)
	}
	if exit.Y+exit.H > 620+1 {
		t.Errorf("退出对比下边缘 y=%.0f 出了 620 的窗口", exit.Y+exit.H)
	}
	// 标题也得在：模态面板被窗口尺寸夹过之后，整块该是完整的一块。
	if !tt.HasText("分支对比") {
		t.Errorf("窄窗口下该有「分支对比」标题：%q", tt.Texts())
	}
}

// 设置面板在主窗口收到最小时也要收进屏幕。
//
// 以前这里盯的是主窗口：面板 bounds 是拿主窗口尺寸算的，主窗口一窄，底部
// 的保存 / 取消就被推出可视区、点不到。现在设置是它自己的窗口（issue #7
// 问题四），尺寸固定、不随主窗口变，所以这一条反过来盯**主窗口** ——
// 它收到最小的时候，设置窗口照旧是 940×680，保存 / 取消在它自己那一屏里
// 四边都出不去。
func TestSettingsFitsWhenNarrow(t *testing.T) {
	a := richApp(t)

	tt := ui.NewTester(a.view, 720, 620)
	still(tt)
	tt.Frame()
	tt.SetTitleBar(realTitleBar)
	tt.Frame()

	st := settingsTester(t, a, settingsWindowW, settingsWindowH)
	const w, h = settingsWindowW, settingsWindowH

	save, ok := st.Find("保存")
	if !ok {
		t.Fatalf("设置面板里找不到保存按钮：%q", st.Texts())
	}
	if save.X+save.W > float32(w)+1 || save.Y+save.H > float32(h)+1 {
		t.Errorf("保存按钮出屏：x=%.0f..%.0f y=%.0f..%.0f",
			save.X, save.X+save.W, save.Y, save.Y+save.H)
	}
}

// 工作区导航（改动 / 历史 / 终端 / 编辑器）在工具栏那一段四选一。
//
// 侧栏现在只有项目与分支，不再摆改动 / 历史的入口；判据是这四格必须落在
// 侧栏右边缘之后，排成一行，并从左到右依次排列。哪一格缩回侧栏或顺序变了
// 都会失败。
func TestWorkspaceNavLivesInToolbar(t *testing.T) {
	t.Parallel()
	a := richApp(t)

	tt := ui.NewTester(a.view, 1280, 860)
	still(tt)
	tt.Frame()
	tt.Frame()

	sw := a.sidebarWidth(nil)
	order := []string{"改动", "历史", "终端", "编辑器"}
	rects := make([]ui.Rect, 0, len(order))
	for _, label := range order {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("工具栏上找不到「%s」这一格：%q", label, tt.Texts())
		}
		rects = append(rects, r)
		if r.X < sw {
			t.Errorf("「%s」的左沿 x=%.0f 落在侧栏里（侧栏宽 %.0f）—— 它该在工具栏上",
				label, r.X, sw)
		}
	}
	for i := 1; i < len(rects); i++ {
		if rects[i].X <= rects[i-1].X {
			t.Errorf("四格的顺序不对：%s 没排在 %s 右边（x=%.0f，前一格 x=%.0f）",
				order[i], order[i-1], rects[i].X, rects[i-1].X)
		}
		if rects[i].Y != rects[i-1].Y {
			t.Errorf("四格没排在一行：「%s」y=%.0f，「%s」y=%.0f",
				order[i-1], rects[i-1].Y, order[i], rects[i].Y)
		}
	}
}

// 顶栏删掉了分支 chip 和「打开仓库…」：现在「main」只在侧栏分支树里出现
// 一次，打开仓库的入口只有侧栏项目标题的 +、菜单和命令面板。
func TestToolbarNoLongerShowsBranchChipOrOpenRepo(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	tt := ui.NewTester(a.view, 1280, 860)
	still(tt)
	tt.Frame()
	tt.Frame()

	if _, ok := tt.Find("打开仓库…"); ok {
		t.Errorf("工具栏不该再有「打开仓库…」按钮：%q", tt.Texts())
	}
	if n := countText(tt.Texts(), "main"); n != 1 {
		t.Errorf("「main」该只在侧栏出现一次，实际 %d 次：%q", n, tt.Texts())
	}
}

// 分支 chip 删掉之后，变基中的警示不能跟着消失 —— 它现在是一枚不可点击的
// 小标签，而且终端视图里也要在（终端视图没有 pending 状态条）。分离 HEAD
// 不再占一枚标签。
func TestToolbarKeepsAbnormalStateWarning(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	tt := ui.NewTester(a.view, 1280, 860)
	still(tt)

	a.pending = gitrepo.Pending{Kind: gitrepo.PendingRebase, Branch: "main"}
	tt.Frame()
	if !tt.HasText("变基中") {
		t.Errorf("普通视图该有变基中警示标签：%q", tt.Texts())
	}

	a.setViewMode(viewModeTerm)
	tt.Frame()
	if !tt.HasText("变基中") {
		t.Errorf("终端视图也该有变基中警示标签：%q", tt.Texts())
	}
}
