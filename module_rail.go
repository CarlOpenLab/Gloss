package main

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/CarlOpenLab/Gloss/internal/gitrepo"
)

// Fork / Tower 原生统一架构尺寸常量：
// - 顶部唯一原生工具栏：44px（红绿灯居中、左侧同步组、居中项目/分支胶囊 + 单项目时的 [+] 按钮、右侧上下文动作 + ⌘K + 设置）
// - 条件多项目全宽标签条：30px（2 个及以上项目时展开，关闭按钮贴齐右侧，右端常驻 [+] 新增项目）
// - 左侧统一原生侧栏：232px（可 ⌘⇧B 收起；上方 4 模块入口 + 下方上下文树）
const (
	nativeToolbarH   = float32(44)
	repoTabStripH    = float32(30)
	repoTabMinW      = float32(168)
	repoTabGap       = float32(4)
	repoTabStripPadX = float32(6)
	repoTabDividerW  = float32(1)
	repoTabPlusW     = float32(28)
	unifiedSidebarW  = float32(232)
)

// nativeToolbar 是窗口顶部唯一的 44px 原生融合工具栏。
func (a *app) nativeToolbar(c *ui.Context, pal palette) {
	t := c.Theme()
	bar := c.TitleBar()
	h := max(bar.Height, nativeToolbarH)
	padLeft := titleBarLead(bar)
	padRight := float32(16)
	if bar.Right > 0 {
		padRight = bar.Right + 14
	}
	if reserved := a.windowControlsReservedRight(); reserved > padRight {
		padRight = reserved
	}
	noRepo := !a.repoReady()

	ui.Row(c).Key("native-toolbar").Height(h).FillWidth().Shrink(0).
		Padding(0, padRight, 0, padLeft).Gap(8).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(pal.hairline).
		DragWindow().Children(func() {
		// 左侧：侧栏开关 + Git 同步组
		if toolIconToggle(c, pal, T("侧栏", "Sidebar"),
			Tf("显示或隐藏左侧栏 %s", "Toggle sidebar %s", K("⌘⇧B")),
			a.sidebarOn, func(p *ui.Painter, r ui.Rect, col ui.Color) {
				p.Icon(iconSidebar, r, col)
			}) {
			a.toggleSidebar()
		}

		toolbarDivider(c, pal)

		refreshing := a.state == loadLoading
		refreshTip := Tf("刷新仓库状态 %s", "Refresh Repository %s", K("⌘R"))
		if refreshing {
			refreshTip = T("正在刷新仓库状态…", "Refreshing repository…")
		}
		if toolIconButton(c, pal, T("刷新", "Refresh"), refreshTip, noRepo, refreshing, drawRefreshIcon) {
			a.reload()
		}
		if len(a.remotes) > 0 {
			a.remoteBar(c, pal)
		}

		ui.Spacer(c)

		// 居中：Fork / Tower 标志性「项目 / 分支」状态胶囊（单项目时旁附轻量 [+] 图标入口）
		a.centerRepoBranchPill(c, pal)
		if len(a.tabs) <= 1 {
			a.toolbarAddProjectButton(c, pal)
		}
		a.abnormalStateChip(c, t, pal)
		if a.toolbarOpVisible() {
			opChip := ui.Box(c).Radius(radiusPill).Padding(3, 10)
			glassPillSurface(opChip, pal, false).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
					ui.Spinner(c).Size(12, 12)
					ui.Text(c, a.opName).FontSize(uiFontSize(textCaption)).
						TextColor(pal.inkMuted).SingleLine()
				})
			})
		}

		ui.Spacer(c)

		// 右侧：按当前模块动态切换专属动作
		switch a.viewMode {
		case viewModeGit:
			if !noRepo {
				split := a.split
				mode := 0
				if split {
					mode = 1
				}
				toolbarSegmentedIcons(c, pal, &mode, noRepo,
					segmentedIconItem{label: "Unified", tip: Tf("统一视图（单栏） %s", "Unified View %s", K("⌘U")), icon: iconUnified},
					segmentedIconItem{label: "Split", tip: T("左右对照（分栏）", "Split View"), icon: iconSplit},
				)
				if (mode == 1) != split {
					a.setSplit(mode == 1)
				}
				if toolButton(c, pal, T("对比", "Compare"),
					Tf("分支差异对比 %s", "Compare branches %s", K("⌘⇧D")),
					false, false, func(p *ui.Painter, r ui.Rect, col ui.Color) {
						p.Icon(iconGitCompare, r, col)
					}) {
					a.openCompareDialog("")
				}
			}

		case viewModeTerm:
			if _, cur := a.activeTermChip(); cur != nil && a.activeSession() != nil {
				if toolIconButton(c, pal, T("向右分屏", "Split Right"),
					Tf("向右分出一个终端窗格 %s", "Split terminal pane right %s", K("⌘D")),
					false, false, func(p *ui.Painter, r ui.Rect, col ui.Color) { p.Icon(iconSplit, r, col) }) {
					a.splitTerminal(paneRight)
				}
				if toolIconButton(c, pal, T("向下分屏", "Split Down"),
					Tf("向下分出一个终端窗格 %s", "Split terminal pane down %s", K("⌘⇧D")),
					false, false, func(p *ui.Painter, r ui.Rect, col ui.Color) { p.Icon(iconSplitHorizontal, r, col) }) {
					a.splitTerminal(paneDown)
				}
				if len(paneLeaves(cur.root)) > 1 {
					if toolIconButton(c, pal, T("均分窗格", "Equalize Panes"),
						Tf("将所有分屏窗格恢复等宽/等高 %s", "Equalize all split panes %s", K("⌘⌃=")),
						false, false, func(p *ui.Painter, r ui.Rect, col ui.Color) { p.Icon(iconEqualize, r, col) }) {
						a.equalizeTerminal()
					}
					zoomIcon := iconMaximize
					zoomLabel := T("放大当前窗格", "Zoom Active Pane")
					if cur.zoom {
						zoomIcon = iconRestore
						zoomLabel = T("还原分屏布局", "Restore Split Layout")
					}
					if toolIconToggle(c, pal, zoomLabel,
						Tf("最大化或还原当前终端窗格 %s", "Toggle maximize for active terminal pane %s", K("⌘⇧⏎")),
						cur.zoom, func(p *ui.Painter, r ui.Rect, col ui.Color) { p.Icon(zoomIcon, r, col) }) {
						a.toggleTerminalZoom()
					}
				}
				toolbarDivider(c, pal)
				if toolIconButton(c, pal, T("清屏", "Clear"), T("清空终端屏幕", "Clear Terminal Screen"), false, false, drawTrashIcon) {
					a.clearCurrentTerminal()
				}
				if toolIconButton(c, pal, T("重启", "Restart"), T("重启终端 Shell 进程", "Restart Terminal Shell Process"), false, false, drawZapIcon) {
					a.restartCurrentTerminal()
				}
			}

		case viewModeEditor:
			if !noRepo {
				if toolIconButton(c, pal, T("快开文件", "Quick Open"),
					Tf("模糊快开文件 / :行号 / @符号 %s", "Quick Open file, :line, or @symbol %s", K("⌘P")),
					false, false, func(p *ui.Painter, r ui.Rect, col ui.Color) { p.Icon(iconSearch, r, col) }) {
					a.openQuickOpen("")
				}
			}
			if cur := a.activeEditorTab(); cur != nil {
				if cur.buffer != nil {
					if toolIconToggle(c, pal, T("查找与替换", "Find & Replace"),
						Tf("在当前文件中查找或替换 %s / %s", "Find or replace in current file %s / %s", K("⌘F"), K("⌘⌥F")),
						a.editorFind.on, func(p *ui.Painter, r ui.Rect, col ui.Color) { p.Icon(iconFindReplace, r, col) }) {
						if a.editorFind.on {
							a.closeEditorFind()
						} else {
							a.openEditorFind(false)
						}
					}
					dirty := cur.buffer.Modified()
					saveDisabled := !dirty || a.op != gitrepo.OpNone
					saveBtn := ui.ButtonBase(c).Height(28).Shrink(0).Radius(radiusPill).
						Padding(0, 11).Gap(5).AlignItems(ui.Center).
						Cursor(ui.CursorPointer).Disabled(saveDisabled).
						Label(T("保存", "Save")).
						Tooltip(Tf("保存当前文件 %s", "Save current file %s", K("⌘S")))
					fg := pal.inkTertiary
					if dirty && !saveDisabled {
						bg, bd := pal.selection, pal.accent.Alpha(0.45)
						fg = pal.accent
						if saveBtn.Hovered() {
							bg = pal.accent.Alpha(0.22)
						}
						saveBtn.Background(bg).Border(1, bd)
					} else {
						glassPillSurface(saveBtn, pal, false)
					}
					fadeColors(saveBtn)
					saveBtn.Children(func() {
						drawIcon(c, iconSave, 12, fg)
						ui.Text(c, T("保存", "Save")).FontSize(uiFontSize(textCaption)).FontWeight(weightMedium).TextColor(fg)
					})
					if saveBtn.Clicked() && !saveDisabled {
						a.saveEditorPane()
					}
					if dirtyAll := a.dirtyEditorTabsCount(); dirtyAll >= 2 {
						allDisabled := a.op != gitrepo.OpNone
						allBtn := ui.ButtonBase(c).Height(28).Shrink(0).Radius(radiusPill).
							Padding(0, 10).Center().Cursor(ui.CursorPointer).Disabled(allDisabled).
							Label(T("全部保存", "Save All")).
							Tooltip(Tf("保存所有 %d 个未保存文件 %s", "Save all %d dirty files %s", dirtyAll, K("⌘⌥S")))
						glassPillSurface(allBtn, pal, allBtn.Hovered() && !allDisabled)
						fadeColors(allBtn)
						allBtn.Children(func() {
							ui.Textf(c, T("全存(%d)", "All(%d)"), dirtyAll).FontSize(uiFontSize(textCaption)).FontWeight(weightMedium).TextColor(pal.accent)
						})
						if allBtn.Clicked() && !allDisabled {
							a.saveAllEditorTabs()
						}
					}
				}
				if toolIconToggle(c, pal, T("左右分栏编辑", "Split Editor"),
					Tf("并排对照编辑两个打开的文件 %s", "Edit two open files side by side %s", K("⌘⌥D")),
					a.editorPane.splitOn, func(p *ui.Painter, r ui.Rect, col ui.Color) { p.Icon(iconSplit, r, col) }) {
					a.toggleEditorSplit()
				}
				if toolIconToggle(c, pal, T("自动换行", "Soft Wrap"),
					T("长行折到下一行显示", "Wrap long lines at the view's width"),
					a.wrapCode, drawWrapIcon) {
					a.setCodeWrap(!a.wrapCode)
				}
				if toolIconToggle(c, pal, T("符号大纲", "Symbol Outline"),
					T("展开或收起右侧代码符号大纲", "Toggle right symbol outline panel"),
					a.editorOutlineOn, func(p *ui.Painter, r ui.Rect, col ui.Color) { p.Icon(iconOutline, r, col) }) {
					a.editorOutlineOn = !a.editorOutlineOn
				}
			}
		}

		toolbarDivider(c, pal)

		// 命令面板 ⌘K（macOS 26 液态玻璃胶囊）
		cmdBtn := ui.ButtonBase(c).Height(28).Radius(radiusPill).Padding(0, 11).Gap(6).
			Shrink(0).AlignItems(ui.Center).Cursor(ui.CursorPointer).
			Label(T("命令面板", "Command Palette")).
			Tooltip(Tf("快速搜索命令、文件或切换项目 %s", "Quickly search commands, files, or switch projects %s", K("⌘K")))
		cmdActive := cmdBtn.Hovered() || cmdBtn.Pressed()
		glassPillSurface(cmdBtn, pal, cmdActive)
		fadeColors(cmdBtn)
		cmdFg := pal.inkMuted
		if cmdActive {
			cmdFg = pal.ink
		}
		cmdBtn.Children(func() {
			drawIcon(c, iconSearch, 12, cmdFg)
			ui.Text(c, K("⌘K")).Font("monospace").FontSize(uiFontSize(textCaption)).TextColor(cmdFg)
		})
		if cmdBtn.Clicked() {
			a.openPalette()
		}

		// 设置 ⌘,
		if toolIconButton(c, pal, T("设置", "Settings"),
			Tf("偏好与模型设置 %s", "Preferences & Settings %s", K("⌘,")),
			false, false, func(p *ui.Painter, r ui.Rect, col ui.Color) {
				p.Icon(iconSettings, r, col)
			}) {
			a.openSettings()
		}
	})
}

// centerRepoBranchPill 是 Fork / Tower 风格的居中「项目 / 分支」胶囊。
func (a *app) centerRepoBranchPill(c *ui.Context, pal palette) {
	name := a.repoName
	if name == "" {
		name = "Gloss"
	}
	branch := a.branch
	if branch == "" && a.repoReady() {
		branch = "HEAD"
	}

	tip := Tf("%s · 点击切换本地分支", "%s · Click to switch local branch", name)
	if !a.repoReady() {
		tip = T("打开本地仓库", "Open local repository")
	}

	btn := ui.ButtonBase(c).Height(28).Shrink(0).Radius(radiusPill).
		Padding(0, 14).Gap(7).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).Label(name).Tooltip(tip)
	glassPillSurface(btn, pal, btn.Hovered() || a.branchDropdownOpen)
	fadeColors(btn)

	btn.Children(func() {
		ui.Text(c, name).FontSize(uiFontSize(textButton)).FontWeight(weightSemibold).
			SingleLine().MaxWidth(150).TextColor(pal.ink)
		if branch != "" {
			ui.Text(c, "/").FontSize(uiFontSize(textCaption)).TextColor(pal.inkTertiary)
			iconCol := pal.accentTeal
			if a.detached {
				iconCol = pal.warning
			}
			drawIcon(c, iconGitBranch, 12, iconCol)
			ui.Text(c, branch).FontSize(uiFontSize(textButton)).FontWeight(weightMedium).
				SingleLine().MaxWidth(150).TextColor(pal.inkMuted)
			if a.ahead > 0 || a.behind > 0 {
				track := ""
				if a.ahead > 0 {
					track += fmt.Sprintf("↑%d", a.ahead)
				}
				if a.behind > 0 {
					if track != "" {
						track += " "
					}
					track += fmt.Sprintf("↓%d", a.behind)
				}
				ui.Text(c, track).Font("monospace").FontFeatures("tnum").
					FontSize(uiFontSize(rowChipText)).TextColor(pal.inkSubtle).SingleLine()
			}
			drawIcon(c, iconChevronDown, 11, pal.inkSubtle)
		}
	})

	if btn.Clicked() {
		if !a.repoReady() {
			a.chooseFolder()
			return
		}
		a.newTabMenuOpen = false
		a.repoDropdownOpen = false
		a.branchDropdownOpen = !a.branchDropdownOpen
	}
	if a.branchDropdownOpen && a.repoReady() {
		ui.PopoverBase(c, btn, &a.branchDropdownOpen, func(panel ui.Element) {
			a.branchDropdownPanel(c, panel, pal)
		})
	}
}

// toolbarAddProjectButton 是单项目模式下紧贴居中胶囊右侧的圆形 [+] 玻璃按钮，
// 无需额外占一整行标签栏即可随时新增或切换项目。
func (a *app) toolbarAddProjectButton(c *ui.Context, pal palette) {
	plus := ui.ButtonBase(c).Size(28, 28).Shrink(0).Radius(radiusPill).Center().
		Cursor(ui.CursorPointer).Label(T("添加项目", "Add Project")).
		Tooltip(Tf("打开最近项目或本地仓库 %s / %s", "Open recent project or local repository %s / %s", K("⌘T"), K("⌘O")))
	active := plus.Hovered() || plus.Pressed() || a.newTabMenuOpen
	glassPillSurface(plus, pal, active)
	fadeColors(plus)
	fg := pal.inkMuted
	if active {
		fg = pal.ink
	}
	plus.Children(func() { drawIcon(c, iconPlus, 12, fg) })
	if plus.Clicked() {
		a.branchDropdownOpen = false
		a.repoDropdownOpen = false
		a.newTabMenuOpen = !a.newTabMenuOpen
	}
	if a.newTabMenuOpen {
		ui.PopoverBase(c, plus, &a.newTabMenuOpen, func(panel ui.Element) {
			a.newProjectMenuPanel(c, panel, pal)
		})
	}
}

// repoTabStrip 是 Safari / Fork 风格的条件全宽项目标签条（2 个及以上项目时显示）。
// 标签少时等宽铺满，标签多时保持最小可读宽度并在左侧横向滚动，右端常驻固定 [+] 新增项目按钮。
func (a *app) repoTabStrip(c *ui.Context, pal palette) {
	winW, _ := c.Size()
	viewportW := winW - repoTabStripPadX*2 - repoTabGap*2 - repoTabDividerW - repoTabPlusW
	tabW := repoTabMinW
	if n := len(a.tabs); n > 0 && viewportW > 0 {
		if evenW := float32(math.Floor(float64((viewportW - float32(n-1)*repoTabGap) / float32(n)))); evenW > tabW {
			tabW = evenW
		}
	}

	ui.Row(c).Key("repo-tab-strip").Height(repoTabStripH).FillWidth().Shrink(0).
		Padding(2, repoTabStripPadX).Gap(repoTabGap).AlignItems(ui.Stretch).
		BorderWidth(0, 0, 1, 0).BorderColor(pal.hairline).Children(func() {
		closeIdx := -1
		switchIdx := -1
		dropFrom, dropTo := -1, -1
		var activeEl ui.Element
		var activeOK bool

		scroll := ui.ScrollHorizontal(c).Key("repo-tab-scroll").
			Grow(1).MinWidth(0).FillHeight().Gap(repoTabGap).AlignItems(ui.Stretch).
			TrackScroll(&a.projectTabScroll)
		scroll.HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputScroll && ev.DX == 0 && ev.DY != 0 && a.projectTabScroll.MaxX > 0 {
				next := clamp(a.projectTabScroll.X+ev.DY, 0, a.projectTabScroll.MaxX)
				if next != a.projectTabScroll.X {
					a.projectTabScroll.X = next
					return true
				}
			}
			return false
		})
		scroll.Children(func() {
			for i, tab := range a.tabs {
				active := i == a.activeTab
				dirty := tab.dirtyCount
				if active {
					dirty = len(a.workFiles)
				}
				branch := tab.branch
				if active && a.branch != "" {
					branch = a.branch
				}
				name := tab.name
				if name == "" {
					name = "Gloss"
				}

				el := ui.ButtonBase(c).Width(tabW).Shrink(0).FillHeight().Radius(radiusSM).
					Padding(0, 6, 0, 8).Gap(4).AlignItems(ui.Center).
					Cursor(ui.CursorPointer).Label(name).Tooltip(tab.path)

				fg := pal.inkSubtle
				switch {
				case active:
					fg = pal.ink
					glassPillSurface(el, pal, true)
				case el.Hovered():
					fg = pal.ink
					el.Background(pal.rowHover).Border(1, ui.Transparent)
				default:
					el.Border(1, ui.Transparent)
				}
				fadeColors(el)

				el.ContextMenu(func(m *ui.Menu) {
					if m.Item(T("打开项目…", "Open Project…")).Chosen() {
						a.chooseFolder()
					}
					m.Separator()
					if m.Item(T("关闭项目", "Close Project")).Chosen() {
						a.closeTab(i)
					}
				})

				realTab := tab
				el.Drag(tabDrag{from: i, tab: realTab})
				if el.Dragging() {
					el.Cursor(ui.CursorGrabbing).Opacity(0.5)
				}
				if d, ok := ui.Drop[tabDrag](el); ok && d.tab != nil {
					if from := a.tabIndex(d.tab); from >= 0 && from != i {
						dropFrom = from
						if i > from {
							dropTo = i + 1
						} else {
							dropTo = i
						}
					}
				}

				var xClicked bool
				el.Children(func() {
					// 左侧对称占位：确保标题在 tab 内视觉居中，同时关闭按钮始终贴齐最右侧
					ui.Box(c).Width(16).Shrink(0)
					ui.Row(c).Grow(1).MinWidth(0).Gap(6).AlignItems(ui.Center).Justify(ui.Center).ClipX().Children(func() {
						iconCol := pal.inkSubtle
						if active {
							iconCol = pal.accent
						}
						drawIcon(c, iconFolder, 12, iconCol)
						ui.Text(c, name).FontSize(uiFontSize(textCaption)).FontWeight(weightMedium).
							SingleLine().MinWidth(0).Shrink(1).TextColor(fg)
						if branch != "" {
							ui.Textf(c, "(%s)", branch).Font("monospace").FontSize(uiFontSize(rowChipText)).
								SingleLine().MinWidth(0).Shrink(2).MaxWidth(110).TextColor(pal.inkSubtle)
						}
						if dirty > 0 {
							ui.Box(c).Height(15).Padding(0, 4).Radius(radiusPill).Center().Shrink(0).
								Background(pal.accent.Alpha(0.16)).Children(func() {
								ui.Textf(c, "%d", dirty).Font("monospace").FontFeatures("tnum").
									FontSize(uiFontSize(rowChipText)).FontWeight(weightMedium).TextColor(pal.accent)
							})
						}
					})
					closeBtn := ui.ButtonBase(c).Size(16, 16).Radius(radiusXS).Center().Shrink(0).
						Cursor(ui.CursorPointer).
						Label(Tf("关闭项目 %s", "Close project %s", name))
					if closeBtn.Hovered() {
						closeBtn.Background(pal.rowSelected)
					}
					fadeColors(closeBtn)
					closeBtn.Children(func() { drawIcon(c, iconX, 10, pal.inkSubtle) })
					if closeBtn.Clicked() {
						xClicked = true
						closeIdx = i
					}
				})

				if active {
					activeEl, activeOK = el, true
				}
				if el.Clicked() && !xClicked && !active {
					switchIdx = i
				}
			}
		})

		if activeOK && a.projectTabReveal {
			activeEl.ScrollIntoView()
			a.projectTabReveal = false
		}

		if closeIdx >= 0 {
			a.closeTab(closeIdx)
		} else if switchIdx >= 0 {
			a.switchTab(switchIdx)
		} else if dropFrom >= 0 && dropTo >= 0 {
			a.moveTab(dropFrom, dropTo)
		}

		// 分隔滚动标签区与右侧固定 [+] 按钮，防止标签滚动裁切时在视觉上与按钮粘连。
		ui.Box(c).Width(repoTabDividerW).Height(14).Shrink(0).AlignSelf(ui.Center).
			Background(pal.hairline)

		// 右端固定紧凑 [+] 图标按钮
		plus := ui.ButtonBase(c).Width(repoTabPlusW).FillHeight().Radius(radiusSM).Center().Shrink(0).
			Cursor(ui.CursorPointer).Label(T("添加项目", "Add Project")).
			Tooltip(Tf("打开最近项目或本地仓库 %s / %s", "Open recent project or local repository %s / %s", K("⌘T"), K("⌘O")))
		if plus.Hovered() || a.newTabMenuOpen {
			plus.Background(pal.rowHover)
		}
		fadeColors(plus)
		plus.Children(func() { drawIcon(c, iconPlus, 12, pal.inkMuted) })
		if plus.Clicked() {
			a.branchDropdownOpen = false
			a.repoDropdownOpen = false
			a.newTabMenuOpen = !a.newTabMenuOpen
		}
		if a.newTabMenuOpen {
			ui.PopoverBase(c, plus, &a.newTabMenuOpen, func(panel ui.Element) {
				a.newProjectMenuPanel(c, panel, pal)
			})
		}
	})
}

// unifiedSidebarShell 为左侧统一侧栏提供平滑的展开/收起过渡动画。
// 内部面板始终维持固定宽度 unifiedSidebarW，外层通过 ClipX + 负右边距裁切滑出，
// 配合透明度缓动，彻底避免收起中途文字折行或布局抖动。
func (a *app) unifiedSidebarShell(c *ui.Context, pal palette, progress float32) {
	shown := clamp(progress, 0, 1)
	sideW := a.sidebarWidth(c)
	w := float32(math.Round(float64(sideW * shown)))

	ui.Row(c).Key("unified-sidebar-shell").Width(w).Shrink(0).FillHeight().MinHeight(0).
		AlignItems(ui.Stretch).ClipX().Children(func() {
		if w <= 0.5 {
			return
		}
		ui.Column(c).Width(sideW).Shrink(0).FillHeight().MinHeight(0).
			Margin(0, w-sideW, 0, 0).
			Opacity(0.35 + 0.65*shown).
			Children(func() { a.unifiedSidebar(c, pal, sideW) })
	})
}

// unifiedSidebar 是 Fork / Tower 风格的左侧统一原生侧栏：
// 上半固定 4 个工作区模块入口（改动 / 历史 / 终端 / 编辑器），
// 下半按当前模块自动呈现对应上下文（分支与引用 / 终端会话 / 工作区文件树）。
func (a *app) unifiedSidebar(c *ui.Context, pal palette, sideW float32) {
	t := c.Theme()
	noRepo := !a.repoReady()
	sec := a.section()

	dirtyCount := len(a.workFiles)
	termActive := false
	if tab := a.currentTab(); tab != nil && len(tab.terms) > 0 {
		termActive = true
	}
	editorDirty := editorTabsDirty(&a.editorPane)

	sb := ui.Column(c).Key("unified-sidebar").Width(sideW).Shrink(0).FillHeight().MinHeight(0).
		BorderWidth(0, 1, 0, 0).BorderColor(pal.hairline)
	glassSidebarSurface(sb, pal).Children(func() {
		// 上半：工作区 4 模块导航
		ui.Column(c).Shrink(0).FillWidth().Padding(10, 8, 8, 8).Gap(2).
			BorderWidth(0, 0, 1, 0).BorderColor(pal.hairline).Children(func() {
			ui.Box(c).Padding(0, 6, 4, 6).Children(func() {
				shellSectionLabel(c, pal, T("工作区", "WORKSPACE"))
			})
			a.unifiedNavRow(c, pal, unifiedNavSpec{
				label: T("改动", "Changes"), kbd: K("⌘1"), icon: iconFileDiff, activeIcon: iconFileDiffActive,
				active: sec == sectionChanges, off: noRepo, badge: dirtyCount,
				onClick: func() { a.setSection(sectionChanges) },
			})
			a.unifiedNavRow(c, pal, unifiedNavSpec{
				label: T("历史", "History"), kbd: K("⌘2"), icon: iconHistory, activeIcon: iconHistoryActive,
				active: sec == sectionHistory, off: noRepo,
				onClick: func() { a.setSection(sectionHistory) },
			})
			a.unifiedNavRow(c, pal, unifiedNavSpec{
				label: T("终端", "Terminal"), kbd: K("⌘3"), icon: iconTerminal, activeIcon: iconTerminalActive,
				active: sec == sectionTerminal, showDot: termActive, dotCol: pal.success,
				onClick: func() { a.setSection(sectionTerminal) },
			})
			a.unifiedNavRow(c, pal, unifiedNavSpec{
				label: T("编辑器", "Editor"), kbd: K("⌘4"), icon: iconCode, activeIcon: iconCodeActive,
				active: sec == sectionEditor, showDot: editorDirty, dotCol: pal.accent,
				onClick: func() { a.setSection(sectionEditor) },
			})
		})

		// 下半：上下文面板
		switch a.viewMode {
		case viewModeGit:
			ui.Column(c).Grow(1).FillWidth().MinHeight(0).Children(func() {
				ui.Row(c).Height(32).Shrink(0).FillWidth().Padding(0, 10, 0, 14).Gap(6).AlignItems(ui.Center).Children(func() {
					shellSectionLabel(c, pal, T("分支与引用", "BRANCHES & REFS"))
					ui.Spacer(c)
					if !noRepo {
						plus := ui.ButtonBase(c).Size(22, 22).Radius(radiusXS).Center().
							Cursor(ui.CursorPointer).Label(T("新建分支…", "New Branch…")).
							Tooltip(Tf("新建分支… %s", "New Branch… %s", K("⌘⇧N")))
						if plus.Hovered() {
							plus.Background(pal.rowHover)
						}
						fadeColors(plus)
						plus.Children(func() { drawIcon(c, iconGitBranchPlus, 13, pal.inkMuted) })
						if plus.Clicked() {
							a.newBranchAtHead()
						}
					}
				})
				if !noRepo {
					ui.Box(c).Shrink(0).Padding(0, 10, 6, 10).Children(func() {
						a.refFilterInput(c, pal)
					})
				}
				ui.Box(c).Grow(1).FillWidth().MinHeight(0).Children(func() {
					a.refsView(c, pal)
				})
			})

		case viewModeTerm:
			a.sidebarTermSessions(c, pal)

		case viewModeEditor:
			ui.Column(c).Grow(1).FillWidth().MinHeight(0).Children(func() {
				a.workspaceFilePaneInner(c, pal, t)
			})
		}
	})
}

type unifiedNavSpec struct {
	label      string
	kbd        string
	icon       *ui.SVG
	activeIcon *ui.SVG
	active     bool
	off        bool
	badge      int
	showDot    bool
	dotCol     ui.Color
	onClick    func()
}

func (a *app) unifiedNavRow(c *ui.Context, pal palette, sp unifiedNavSpec) {
	btn := ui.ButtonBase(c).Height(30).FillWidth().Radius(radiusMD).
		Padding(0, 10).Gap(8).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).Label(sp.label).Disabled(sp.off)

	fg := pal.inkMuted
	switch {
	case sp.off:
		fg = pal.inkTertiary
		btn.Cursor(ui.CursorDefault)
	case sp.active:
		fg = pal.ink
		glassActiveRow(btn, pal)
	case btn.Hovered():
		fg = pal.ink
		btn.Background(pal.rowHover)
	}
	fadeColors(btn)

	btn.Children(func() {
		iconCol := pal.inkSubtle
		iconSVG := sp.icon
		if sp.active && !sp.off {
			iconCol = pal.accent
			if sp.activeIcon != nil {
				iconSVG = sp.activeIcon
			}
		} else if sp.off {
			iconCol = pal.inkTertiary
		}
		drawIcon(c, iconSVG, 14, iconCol)
		txt := ui.Text(c, sp.label).FontSize(uiFontSize(textBodySM)).SingleLine().
			Grow(1).MinWidth(0).TextColor(fg)
		if sp.active {
			txt.FontWeight(weightMedium)
		}
		if sp.badge > 0 && !sp.off {
			badgeTxt := fmt.Sprintf("%d", sp.badge)
			if sp.badge > 99 {
				badgeTxt = "99+"
			}
			ui.Box(c).Height(15).Padding(0, 5).Radius(radiusPill).Center().Shrink(0).
				Background(pal.accent.Alpha(0.16)).Children(func() {
				ui.Text(c, badgeTxt).Font("monospace").FontFeatures("tnum").
					FontSize(uiFontSize(rowChipText)).FontWeight(weightMedium).TextColor(pal.accent)
			})
		} else if sp.showDot && !sp.off {
			ui.Box(c).Size(6, 6).Shrink(0).Radius(radiusPill).Background(sp.dotCol)
		}
		kbdCol := pal.inkSubtle
		if sp.active && !sp.off {
			kbdCol = pal.inkMuted
		} else if sp.off {
			kbdCol = pal.inkTertiary
		}
		ui.Text(c, sp.kbd).Font("monospace").FontSize(uiFontSize(rowChipText)).TextColor(kbdCol).Shrink(0)
	})

	if btn.Clicked() && !sp.off && sp.onClick != nil {
		sp.onClick()
	}
}

// sidebarTermSessions 在终端模式下把会话列表放到左侧统一侧栏，
// 让右侧终端画布免去顶部会话条，享有 100% 垂直高度。
func (a *app) sidebarTermSessions(c *ui.Context, pal palette) {
	tab := a.currentTab()
	ui.Column(c).Grow(1).FillWidth().MinHeight(0).Children(func() {
		ui.Row(c).Height(32).Shrink(0).FillWidth().Padding(0, 10, 0, 14).Gap(6).AlignItems(ui.Center).Children(func() {
			shellSectionLabel(c, pal, T("终端会话", "TERMINAL SESSIONS"))
			ui.Spacer(c)
			if tab != nil {
				plus := ui.ButtonBase(c).Size(22, 22).Radius(radiusXS).Center().
					Cursor(ui.CursorPointer).Label(T("新建终端", "New Terminal")).
					Tooltip(Tf("新建终端会话 %s", "New terminal session %s", K("⌘⇧T")))
				if plus.Hovered() {
					plus.Background(pal.rowHover)
				}
				fadeColors(plus)
				plus.Children(func() { drawIcon(c, iconPlus, 13, pal.inkMuted) })
				if plus.Clicked() {
					a.newTerminalSession(tab)
				}
			}
		})

		if tab == nil || len(tab.terms) == 0 {
			ui.Box(c).Grow(1).Padding(8, 14).Children(func() {
				ui.Text(c, T("暂无运行中的终端", "No active terminals")).
					FontSize(uiFontSize(textCaption)).TextColor(pal.inkTertiary)
			})
		} else {
			closeIdx := -1
			dropFrom, dropTo := -1, -1
			ui.Scroll(c).Grow(1).FillWidth().Padding(2, 8).Gap(2).Children(func() {
				for i, s := range tab.terms {
					active := i == tab.termActive
					title := ""
					if s != nil && s.active != nil && s.active.pane != nil && s.active.pane.term != nil {
						title = strings.TrimSpace(s.active.pane.term.Title())
					}
					if title == "" {
						ord := i + 1
						if s != nil {
							ord = s.ord
						}
						title = Tf("终端 %d", "Terminal %d", ord)
					}
					nPanes := 1
					if s != nil {
						nPanes = max(1, len(paneLeaves(s.root)))
					}

					row := ui.ButtonBase(c).Height(30).FillWidth().Radius(radiusMD).
						Padding(0, 10).Gap(6).AlignItems(ui.Center).
						Cursor(ui.CursorPointer).Label(title)
					fg := pal.inkMuted
					switch {
					case active:
						fg = pal.ink
						glassActiveRow(row, pal)
					case row.Hovered():
						fg = pal.ink
						row.Background(pal.rowHover)
					}
					fadeColors(row)

					row.Drag(chipDrag{from: i})
					if row.Dragging() {
						row.Cursor(ui.CursorGrabbing).Opacity(0.5)
					}
					if d, ok := ui.Drop[chipDrag](row); ok && d.from != i {
						dropFrom = d.from
						if i > d.from {
							dropTo = i + 1
						} else {
							dropTo = i
						}
					}

					var xClicked bool
					row.Children(func() {
						dotCol := pal.inkTertiary
						if s != nil && s.active != nil && s.active.pane != nil && s.active.pane.term != nil {
							dotCol = pal.success
						}
						ui.Box(c).Size(6, 6).Shrink(0).Radius(radiusPill).Background(dotCol)
						ui.Text(c, title).FontSize(uiFontSize(textCaption)).SingleLine().
							Grow(1).MinWidth(0).TextColor(fg)
						if nPanes > 1 {
							ui.Textf(c, "%d格", nPanes).Font("monospace").FontSize(uiFontSize(rowChipText)).TextColor(pal.inkTertiary).Shrink(0)
						}
						xBtn := ui.ButtonBase(c).Size(16, 16).Radius(radiusXS).Center().Shrink(0).
							Cursor(ui.CursorPointer).Label(T("关闭终端", "Close Terminal"))
						if xBtn.Hovered() {
							xBtn.Background(pal.rowSelected)
						}
						fadeColors(xBtn)
						xBtn.Children(func() { drawIcon(c, iconX, 9.5, pal.inkSubtle) })
						if xBtn.Clicked() {
							xClicked = true
							closeIdx = i
						}
					})
					if row.Clicked() && !xClicked {
						tab.termActive = i
						if s != nil {
							s.focusPending = true
						}
					}
				}
			})
			if closeIdx >= 0 {
				dropTerminalSession(tab, closeIdx)
			} else if dropFrom >= 0 && dropTo >= 0 {
				moveTerminalSession(tab, dropFrom, dropTo)
			}
		}

		// 底部快捷键小抄
		ui.Column(c).Shrink(0).FillWidth().Padding(8, 14, 10, 14).Gap(3).
			BorderWidth(1, 0, 0, 0).BorderColor(pal.hairline).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, T("向右 / 向下分屏", "Split Right / Down")).FontSize(uiFontSize(textCaption)).TextColor(pal.inkTertiary).Grow(1)
				ui.Text(c, K("⌘D · ⌘⇧D")).Font("monospace").FontSize(uiFontSize(rowChipText)).TextColor(pal.inkSubtle)
			})
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, T("放大当前窗格", "Zoom Active Pane")).FontSize(uiFontSize(textCaption)).TextColor(pal.inkTertiary).Grow(1)
				ui.Text(c, K("⌘⇧⏎")).Font("monospace").FontSize(uiFontSize(rowChipText)).TextColor(pal.inkSubtle)
			})
		})
	})
}

func (a *app) branchDropdownPanel(c *ui.Context, panel ui.Element, pal palette) {
	popoverSurface(panel, pal).Radius(radiusLG).
		Margin(4, 0, 0, 0).Padding(6).MinWidth(260).MaxWidth(360).Gap(2)

	local, _, _, _ := splitRefs(a.refs)
	busy := a.op != gitrepo.OpNone

	ui.Row(c).Padding(4, 8, 4, 8).Gap(6).AlignItems(ui.Center).Children(func() {
		drawIcon(c, iconGitBranch, 12, pal.inkSubtle)
		ui.Text(c, T("本地分支", "Local Branches")).FontSize(uiFontSize(textCaption)).
			FontWeight(weightSemibold).TextColor(pal.inkSubtle)
		ui.Spacer(c)
		ui.Textf(c, "%d", len(local)).Font("monospace").FontSize(uiFontSize(rowChipText)).TextColor(pal.inkTertiary)
	})

	if len(local) == 0 {
		ui.Box(c).Padding(8, 10).Children(func() {
			ui.Text(c, T("暂无本地分支", "No local branches")).
				FontSize(uiFontSize(textBodySM)).TextColor(pal.inkSubtle)
		})
	} else {
		ui.Scroll(c).MaxHeight(260).FillWidth().Children(func() {
			for _, ref := range local {
				refCopy := ref
				isCur := ref.Head || ref.Name == a.branch
				item := ui.ButtonBase(c).Height(30).Radius(radiusSM).Padding(0, 8).Gap(8).
					FillWidth().AlignItems(ui.Center).Cursor(ui.CursorPointer).
					Disabled(busy && !isCur).Label(ref.Name)
				bg := ui.Transparent
				switch {
				case isCur:
					bg = pal.selection
				case item.Hovered():
					bg = pal.rowHover
				}
				item.Background(bg)
				fadeColors(item)
				item.Children(func() {
					if isCur {
						drawIcon(c, iconCheck, 12, pal.accent)
					} else {
						ui.Box(c).Size(12, 12).Shrink(0)
					}
					txt := ui.Text(c, ref.Name).FontSize(uiFontSize(textBodySM)).SingleLine().
						Grow(1).MinWidth(0).TextColor(pal.ink)
					if isCur {
						txt.FontWeight(weightSemibold)
					}
					if track := trackLabel(ref); track != "" {
						ui.Text(c, track).Font("monospace").FontFeatures("tnum").
							FontSize(uiFontSize(rowChipText)).TextColor(pal.inkSubtle).Shrink(0)
					}
				})
				if item.Clicked() {
					a.branchDropdownOpen = false
					if !isCur && !busy {
						a.checkoutRef(refCopy)
					}
				}
			}
		})
	}

	ui.Box(c).Height(1).FillWidth().Margin(4, 2).Background(pal.hairline)

	newBtn := ui.ButtonBase(c).Height(28).Radius(radiusSM).Padding(0, 8).Gap(7).
		FillWidth().AlignItems(ui.Center).Cursor(ui.CursorPointer).
		Label(T("新建分支…", "New Branch…"))
	if newBtn.Hovered() {
		newBtn.Background(pal.rowHover)
	}
	fadeColors(newBtn)
	newBtn.Children(func() {
		drawIcon(c, iconGitBranchPlus, 13, pal.inkMuted)
		ui.Text(c, T("新建分支…", "New Branch…")).FontSize(uiFontSize(textButton)).
			TextColor(pal.ink).Grow(1).SingleLine()
		specChip(c, pal, K("⌘⇧N"), ui.Transparent, rowChipH, rowChipText)
	})
	if newBtn.Clicked() {
		a.branchDropdownOpen = false
		a.newBranchAtHead()
	}
}
