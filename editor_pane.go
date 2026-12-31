package main

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/CarlOpenLab/Gloss/internal/gitrepo"
)

// editorTabState 是「编辑器」视图里的一个文件 tab。
//
// 一个 tab 一条完整的编辑器状态：缓冲区、git 基线、语言、待兑现的搜索命中
// 都在它自己身上。切 tab 只换 active，不动这些；异步读盘写回的是 tab 对象
// 本身（seq + dead 认领），所以切走项目再回来不会永远转圈。
type editorTabState struct {
	path    string
	section gitrepo.Section // 打开时的段落，用于选 git 基线（index 还是 HEAD）
	loading bool
	err     string
	buffer  *editor.Buffer
	base    *editor.Buffer
	code    *editor.State
	// img 是图片文件的预览（见 imagereview.go）。图片进不了编辑器：
	// 没有文本缓冲区，这里摆的是解好的位图，保存/还原都不适用。
	img     *ui.Bitmap
	imgMeta string
	// pendingHit 是「打开后兑现」的一次性跳转请求（编辑器栏搜索结果的跳转
	// 用）：缓冲还在读盘时先记下点中的那条命中，dispatch 就位后选中它 ——
	// Line 为 0 表示没有待兑现的。
	pendingHit wsSearchHit
	// seq 给每次读盘编号；dead 标记这个 tab 已经被关掉/所属项目被清空。
	// 迟到的回调两者对不上就什么都不碰。
	seq  int
	dead bool

	metricsBuffer  *editor.Buffer
	metricsVersion uint64
	cachedSel      editor.Selection
	cachedLines    int
	cachedCurLine  int
	cachedCurCol   int
	cachedSelLen   int

	symbolBuffer  *editor.Buffer
	symbolVersion uint64
	symbolPath    string
	cachedSyms    []editorSymbol
}

// editorPaneState 是「编辑器」视图的一列文件 tab 加当前激活下标。
//
// active 为 -1 表示没有打开的文件。它和 codeEdit（文件右键「编辑代码」弹的
// 对话框）是两份独立状态：那边是一次性的，这边跟着项目走。
type editorPaneState struct {
	tabs          []*editorTabState
	active        int
	splitOn       bool
	splitIdx      int
	splitRatio    float32
	splitDragging bool
}

// activeEditorTab 返回当前激活的 tab，没有就 nil。
func (a *app) activeEditorTab() *editorTabState {
	s := a.editorPane
	if s.active < 0 || s.active >= len(s.tabs) {
		return nil
	}
	return s.tabs[s.active]
}

// editorTabIndex 按路径找已打开的 tab，没有返回 -1。
func (a *app) editorTabIndex(path string) int {
	for i, t := range a.editorPane.tabs {
		if t.path == path {
			return i
		}
	}
	return -1
}

// editorTabIndexPtr 按对象找 tab 现在的下标（确认框关 tab 时用：确认期间
// 列表可能已经变过，不能拿旧下标去删）。
func (a *app) editorTabIndexPtr(target *editorTabState) int {
	for i, t := range a.editorPane.tabs {
		if t == target {
			return i
		}
	}
	return -1
}

// openEditorTab 打开或激活一个文件。已在某个 tab 里打开的直接切过去，不
// 重复读盘；新打开追加到末尾并激活。
func (a *app) openEditorTab(f gitrepo.File) {
	if a.viewMode != viewModeEditor {
		return
	}
	path := pathOf(f)
	if i := a.editorTabIndex(path); i >= 0 {
		a.activateEditorTab(i)
		return
	}
	t := &editorTabState{path: path, section: f.Section, loading: true}
	a.editorPane.tabs = append(a.editorPane.tabs, t)
	a.activateEditorTab(len(a.editorPane.tabs) - 1)
	a.loadEditorTab(t, f)
	a.persistEditorTabs()
}

// activateEditorTab 切到第 i 个 tab。路径能在左栏找到时同步选中，避免
// 「tab 是 A、左栏高亮 B」。
func (a *app) activateEditorTab(i int) {
	if i < 0 || i >= len(a.editorPane.tabs) {
		return
	}
	a.editorPane.active = i
	a.editorReveal = true
	if a.viewMode != viewModeEditor {
		return
	}
	path := a.editorPane.tabs[i].path
	for j := range a.wsFiles {
		if pathOf(a.wsFiles[j]) == path {
			a.selectWorkspaceKey(path)
			break
		}
	}
}

// closeEditorTab 关闭第 i 个 tab；有未保存改动时先问一句。
func (a *app) closeEditorTab(i int) {
	if i < 0 || i >= len(a.editorPane.tabs) {
		return
	}
	target := a.editorPane.tabs[i]
	if target.buffer != nil && target.buffer.Modified() {
		a.askConfirm(confirmState{
			title: T("关闭这个文件标签页？", "Close this file tab?"),
			body: T("这个文件有还没保存的改动，关掉就丢了。先保存（⌘S），或者点「取消」。",
				"This file has unsaved changes; closing it discards them. Save (⌘S) first, or cancel."),
			yes: T("仍然关闭", "Close anyway"),
			onYes: func() {
				if idx := a.editorTabIndexPtr(target); idx >= 0 {
					a.closeEditorTabNow(idx)
				}
			},
		})
		return
	}
	a.closeEditorTabNow(i)
}

// closeEditorTabNow 立刻关掉第 i 个 tab。关闭激活 tab 后激活右邻（没有则
// 左邻）；全部关掉后回到空状态。
func (a *app) closeEditorTabNow(i int) {
	if i < 0 || i >= len(a.editorPane.tabs) {
		return
	}
	t := a.editorPane.tabs[i]
	t.dead = true
	t.seq++ // 迟到的读盘结果对不上号

	if a.editorFind.lastBuffer == t.buffer {
		a.editorFind.lastBuffer = nil
	}
	// 项目快照可能仍在使用这份切片，不能原地清空尾元素。
	a.editorPane.tabs = slices.Concat(a.editorPane.tabs[:i], a.editorPane.tabs[i+1:])
	switch {
	case len(a.editorPane.tabs) == 0:
		a.editorPane.active = -1
	case i < a.editorPane.active:
		a.editorPane.active--
	case i == a.editorPane.active:
		if i >= len(a.editorPane.tabs) {
			a.editorPane.active = len(a.editorPane.tabs) - 1
		}
	}
	if len(a.editorPane.tabs) < 2 {
		a.editorPane.splitOn = false
		a.editorPane.splitIdx = -1
	} else if i < a.editorPane.splitIdx {
		a.editorPane.splitIdx--
	} else if i == a.editorPane.splitIdx {
		a.editorPane.splitOn = false
	}
	a.editorReveal = true
	a.persistEditorTabs()
}

// discardEditorTabs 把一个项目里的所有 tab 标死并清空。换仓库、关项目时用：
// 缓冲区属于旧仓库，留着下一次保存就会写进新仓库。
func (a *app) discardEditorTabs(s *editorPaneState) {
	for _, t := range s.tabs {
		t.dead = true
		t.seq++
	}
	s.tabs = nil
	s.active = -1
}

// editorTabsDirty 报告这一列 tab 里有没有未保存的改动。
func editorTabsDirty(s *editorPaneState) bool {
	for _, t := range s.tabs {
		if t.buffer != nil && t.buffer.Modified() {
			return true
		}
	}
	return false
}

// editorTarget 取编辑器该显示哪个文件：左栏当前选中的那个，没选就退到第一个。
//
// 编辑器视图的左栏是整个工作区（wsFiles），别的视图里那份是改动（files）——
// 跟着视图走，两边各自记着自己的选中下标。树筛选把选中的文件筛出列表时
// （下标落空），搜索跳转钉住的文件（wsPinPath）顶上。
func (a *app) editorTarget() *gitrepo.File {
	list, sel := a.files, a.fileSel
	if a.viewMode == viewModeEditor {
		list, sel = a.wsFiles, a.wsSel
		if a.wsPinPath != "" && (sel < 0 || sel >= len(list)) {
			if f := wsFileByPath(a.wsAll, a.wsPinPath); f != nil {
				return f
			}
		}
	}
	if len(list) == 0 {
		return nil
	}
	i := sel
	if i < 0 || i >= len(list) {
		i = 0
	}
	return &list[i]
}

// syncEditorPane 是「进入编辑器视图时该显示什么」：一个 tab 都没有才把左栏
// 当前选中的文件打开；已经有 tab 就保持原样。
//
// 仓库刷新（applyModel）不调它 —— 刷新是更新文件列表，不是换一个文件来看。
// 方向键导航也不调它：移动选中和打开文件是两件事，一路按 ↓ 不该长出一串
// tab；要打开请点一下或者从搜索里跳。
func (a *app) syncEditorPane() {
	if a.viewMode != viewModeEditor {
		return
	}
	if len(a.editorPane.tabs) > 0 {
		return
	}
	if a.restoreEditorTabsIfNeeded() {
		return
	}
	if f := a.editorTarget(); f != nil {
		a.openEditorTab(*f)
	}
}

// ensureEditorTabOnEnter 在第一次进入编辑器视图时打开左栏选中的文件。
func (a *app) ensureEditorTabOnEnter() {
	a.syncEditorPane()
}

// openEditorSelection 是「用户点了左栏某个文件」：打开或激活它。已有 tab
// 时也照常动作 —— 点击本来就是明确的打开意图。
func (a *app) openEditorSelection() {
	if a.viewMode != viewModeEditor {
		return
	}
	if f := a.editorTarget(); f != nil {
		a.openEditorTab(*f)
	}
}

// loadEditorTab 读工作区里那一份进来，并配上和「编辑代码」同一套的 git 基线
// （基线决定行号槽的增删标记，也决定「相对哪一版」）。结果写回 t 本身，
// 不要求 t 还在当前项目的列表里。
func (a *app) loadEditorTab(t *editorTabState, f gitrepo.File) {
	t.seq++
	seq := t.seq
	t.dead = false
	t.section = f.Section
	t.loading = true
	t.err = ""
	path := t.path
	root := a.repoPath
	image := isImagePreview(f)
	a.run(func() {
		ctx := context.Background()
		repo, err := gitrepo.Open(ctx, root)
		var data, base []byte
		var side imageSide
		if err == nil {
			data, err = repo.Contents(path)
		}
		if err == nil && image {
			// 图片不进编辑器：解成位图摆出来。超过上限的连解都不解，
			// 直接把说明当错误显示（见 decodeImageSide）。
			side = decodeImageSide(data)
		}
		if err == nil && !image && looksBinary(data) {
			err = fmt.Errorf("%s 看起来不是文本文件", path)
		}
		if err == nil && !image {
			base = codeEditorBaseline(ctx, repo, path, t.section)
		}
		a.dispatch(func() {
			if t.seq != seq || t.dead {
				return // 读盘期间被关掉或被新的一次读盘顶掉了
			}
			t.loading = false
			t.metricsBuffer, t.symbolBuffer = nil, nil
			if a.editorFind.lastBuffer == t.buffer {
				a.editorFind.lastBuffer = nil
			}
			if err != nil {
				t.err = err.Error()
				t.code, t.buffer, t.base, t.img = nil, nil, nil, nil
				t.pendingHit = wsSearchHit{} // 没有缓冲可兑现，别让请求残留到下一个文件头上
				return
			}
			if image {
				if side.err != "" {
					t.err = side.err
					t.code, t.buffer, t.base, t.img = nil, nil, nil, nil
					t.pendingHit = wsSearchHit{}
					return
				}
				t.img, t.imgMeta = side.bitmap, side.meta
				t.code, t.buffer, t.base = nil, nil, nil
				t.err = ""
				t.pendingHit = wsSearchHit{}
				return
			}
			lang := editor.LanguageFor(path)
			buf := editor.NewBuffer(string(data))
			buf.SetLanguage(lang)
			st := &editor.State{Buffer: buf, Label: path}
			if len(base) > 0 {
				b := editor.NewBuffer(string(base))
				b.SetLanguage(lang)
				st.DiffBase = b
				t.base = b
			}
			st.Bindings = []editor.Binding{
				{Mods: ui.Cmd, Key: ui.KeyS, Command: editor.NoCommand},
				{Mods: ui.Cmd | ui.Alt, Key: ui.KeyS, Command: editor.NoCommand},
				{Mods: ui.Cmd, Key: ui.KeyF, Command: editor.NoCommand},
				{Mods: ui.Cmd | ui.Alt, Key: ui.KeyF, Command: editor.NoCommand},
				{Mods: ui.Cmd, Key: ui.KeyP, Command: editor.NoCommand},
				{Mods: ui.Ctrl, Key: ui.KeyG, Command: editor.NoCommand},
				{Mods: ui.Cmd | ui.Shift, Key: ui.KeyO, Command: editor.NoCommand},
			}
			t.buffer = buf
			t.code = st
			t.img, t.imgMeta = nil, ""
			t.err = ""
			if t.pendingHit.Line > 0 {
				revealWsHit(st, t.pendingHit)
				t.pendingHit = wsSearchHit{}
			}
		})
	})
}

// saveEditorPane 把当前激活 tab 的缓冲区写回工作区：只写盘、不动 index，
// 和「编辑代码」一致（暂不暂存由用户在文件栏里自己决定）。
func (a *app) saveEditorPane() {
	t := a.activeEditorTab()
	if t == nil || t.buffer == nil || t.err != "" {
		return
	}
	path := t.path
	text := t.buffer.String()
	buf := t.buffer
	dir := a.repoPath
	fmtOn := a.formatOnSave
	formattedText := text
	didFormat := false
	a.startOp(gitrepo.OpWrite, Tf("正在保存 %s", "Saving %s", path),
		func(_ context.Context, repo *gitrepo.Repo) (string, error) {
			if fmtOn {
				if out, ok := formatCodeForPath(path, text); ok {
					formattedText = out
					didFormat = true
				}
			}
			if err := repo.WriteContents(path, []byte(formattedText)); err != nil {
				return "", err
			}
			if didFormat {
				return Tf("已格式化并保存 %s", "Formatted & saved %s", path), nil
			}
			return Tf("已保存 %s", "Saved %s", path), nil
		}, func(ok bool) {
			if ok {
				if didFormat && buf.String() == text {
					buf.Set(formattedText)
				}
				buf.MarkSaved()
			}
			if a.repoPath == dir {
				a.reloadAfterOp()
				return
			}
			// 保存期间切到了别的项目：别刷新眼前这个，把发起保存的那个项目
			// 置回 loadIdle，下次切回去时整体重读。
			for _, tab := range a.tabs {
				if sameRepo(tab.path, dir) {
					tab.state = loadIdle
				}
			}
		})
}

// editorArea 是「编辑器」视图下的整块主区：左边仍是那栏文件列表，右边换成一个
// 可编辑的整文件编辑器 —— 「看哪几个文件变了」和「改文件」在同一屏里。
func (a *app) editorArea(c *ui.Context, pal palette) {
	t := c.Theme()

	if a.viewMode != viewModeEditor && !a.hasDiff() && (a.state == loadIdle || a.state == loadFailed) {
		ui.Box(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).Fill().Center().Gap(10).Padding(24).Children(func() {
				a.detailEmpty(c, t, pal)
			})
		})
		return
	}

	if a.viewMode == viewModeEditor {
		// Fork/Tower 统一侧栏已承载工作区文件树，主画布全宽专注代码编辑。
		ui.Column(c).Grow(1).FillWidth().MinWidth(0).FillHeight().Children(func() {
			a.editorPaneView(c, pal)
		})
		return
	}

	ui.Row(c).Grow(1).FillWidth().AlignItems(ui.Stretch).Children(func() {
		a.fileListPane(c, pal, t)
		a.filePaneSplitter(c, pal)
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			a.editorPaneView(c, pal)
		})
	})
}

// editorPaneView 画右边那一栏：文件 tab 栏加当前 tab 的编辑器。
func (a *app) editorPaneView(c *ui.Context, pal palette) {
	t := c.Theme()
	a.editorTabBar(c, pal)

	s := a.activeEditorTab()
	switch {
	case s == nil:
		ui.Box(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).Fill().Center().Gap(8).Padding(24).Children(func() {
				ui.Text(c, T("从左侧选择一个文件开始编辑", "Select a file on the left to start editing")).
					FontSize(uiFontSize(textBodySM)).TextColor(t.TextMuted)
			})
		})
		return
	case s.loading || (s.code == nil && s.img == nil && s.err == ""):
		ui.Box(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).Fill().Center().Gap(8).Children(func() {
				ui.Spinner(c).Size(18, 18)
				ui.Text(c, T("正在读取文件…", "Loading file…")).FontSize(uiFontSize(textBodySM)).TextColor(pal.inkMuted)
			})
		})
		return
	case s.err != "":
		ui.Box(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).Fill().Center().Gap(10).Padding(24).Children(func() {
				headline(c, pal, T("打不开这个文件", "Unable to Open File"))
				ui.Text(c, s.err).Font("monospace").FontSize(uiFontSize(textCaption)).
					SingleLine().TextColor(pal.inkMuted)
			})
		})
		return
	case s.img != nil:
		imagePanel(c, pal, "", imageSide{bitmap: s.img, meta: s.imgMeta})
		return
	}

	a.editorBreadcrumb(c, pal, s)
	a.editorFindBar(c, pal, s)

	th := a.codeEditorTheme(c, pal)
	fontFam := fontFamilyWithFallback(a.termFontFamily)
	if fontFam == "" {
		fontFam = "monospace"
	}
	edFont := ui.Font{Family: fontFam, Size: a.codeSizeValue()}
	s.code.Theme = th
	s.code.Font = edFont
	s.code.SoftWrap = a.wrapCode

	ui.Row(c).Grow(1).FillWidth().MinHeight(0).AlignItems(ui.Stretch).Children(func() {
		if a.editorPane.splitOn {
			ratio := a.editorSplitRatio()
			ui.Box(c).Grow(ratio).MinWidth(0).FillHeight().Children(func() {
				editor.View(c, s.code).Fill().AutoFocus()
			})
			a.editorSplitDivider(c, pal)
			a.editorSplitSecondaryView(c, pal, th, edFont, 1-ratio)
		} else {
			ui.Box(c).Grow(1).MinWidth(0).FillHeight().Children(func() {
				editor.View(c, s.code).Fill().AutoFocus()
			})
		}
		if a.editorOutlineOn {
			a.editorOutlinePanel(c, pal, s)
		}
	})

	a.editorStatusBar(c, pal, s)
}

// editorTabBar 是编辑器上方那条简洁的 30px 文件 tab 栏（保存/换行/大纲已收敛到顶部统一工具栏）。
func (a *app) editorTabBar(c *ui.Context, pal palette) {
	ui.Row(c).Shrink(0).FillWidth().Height(30).Padding(0, 10).Gap(6).
		AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(pal.hairline).Children(func() {
		if len(a.editorPane.tabs) == 0 {
			ui.Text(c, T("未选择文件", "No file selected")).Font("monospace").
				FontSize(uiFontSize(textCaption)).SingleLine().TextColor(pal.inkMuted)
			ui.Spacer(c)
			return
		}

		var activeEl ui.Element
		var activeOK bool
		closeAt := -1
		ui.ScrollHorizontal(c).Grow(1).MinWidth(0).Height(26).Gap(2).Children(func() {
			for i, tab := range a.editorPane.tabs {
				el, closeClicked := a.editorTabChip(c, pal, i, tab)
				if i == a.editorPane.active {
					activeEl, activeOK = el, true
				}
				if closeClicked {
					closeAt = i
				}
			}
		})
		if closeAt >= 0 {
			a.closeEditorTab(closeAt)
		}
		if activeOK && a.editorReveal {
			activeEl.ScrollIntoView()
			a.editorReveal = false
		}
	})
}

// editorBreadcrumb 画 26px 路径面包屑条，并附带当前文件的 Git 增删统计与一键跳转 Diff。
func (a *app) editorBreadcrumb(c *ui.Context, pal palette, s *editorTabState) {
	parts := strings.Split(filepath.ToSlash(s.path), "/")
	var gitFile *gitrepo.File
	for i := range a.workFiles {
		if pathOf(a.workFiles[i]) == s.path {
			gitFile = &a.workFiles[i]
			break
		}
	}

	ui.Row(c).Height(26).Shrink(0).FillWidth().Padding(0, 12).Gap(5).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(pal.hairline).Children(func() {
		if a.repoName != "" {
			ui.Text(c, a.repoName).FontSize(uiFontSize(textCaption)).SingleLine().TextColor(pal.inkSubtle)
			drawIcon(c, iconChevronRight, 10, pal.inkTertiary)
		}
		for i, seg := range parts {
			last := i == len(parts)-1
			col := pal.inkSubtle
			w := weightRegular
			if last {
				col = pal.ink
				w = weightMedium
			}
			ui.Text(c, seg).FontSize(uiFontSize(textCaption)).FontWeight(w).SingleLine().TextColor(col)
			if !last {
				drawIcon(c, iconChevronRight, 10, pal.inkTertiary)
			}
		}
		ui.Spacer(c)
		if gitFile != nil {
			if gitFile.AddCount > 0 {
				ui.Textf(c, "+%d", gitFile.AddCount).Font("monospace").FontSize(uiFontSize(textCaption)).
					FontFeatures("tnum").TextColor(pal.addBar)
			}
			if gitFile.DelCount > 0 {
				ui.Textf(c, "−%d", gitFile.DelCount).Font("monospace").FontSize(uiFontSize(textCaption)).
					FontFeatures("tnum").TextColor(pal.delBar)
			}
			diffBtn := ui.ButtonBase(c).Height(20).Shrink(0).Radius(radiusXS).Padding(0, 7).Gap(4).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).
				Label(T("查看 Diff", "View Diff")).
				Tooltip(T("跳到改动视图查看此文件的完整 Diff", "Jump to Changes view for this file"))
			bg := pal.chip
			if diffBtn.Hovered() {
				bg = pal.rowSelected
			}
			diffBtn.Background(bg).Border(1, pal.hairline)
			fadeColors(diffBtn)
			diffBtn.Children(func() {
				drawIcon(c, iconFileDiff, 11, pal.inkMuted)
				ui.Text(c, T("查看 Diff", "Diff")).FontSize(uiFontSize(textCaption)).FontWeight(weightMedium).TextColor(pal.inkMuted)
			})
			if diffBtn.Clicked() {
				fk := fileKey(*gitFile)
				a.setSection(sectionChanges)
				a.selectFileKey(fk)
			}
		}
	})
}

type editorSymbol struct {
	kind string
	name string
	line int
}

// extractEditorSymbols 从源码文本中轻量提取函数/类型/标题符号，供右侧大纲快速定位。
func extractEditorSymbols(path, text string) []editorSymbol {
	ext := strings.ToLower(filepath.Ext(path))
	var out []editorSymbol
	lineNo := 0
	for raw := range strings.Lines(text) {
		lineNo++
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		switch ext {
		case ".go":
			if strings.HasPrefix(line, "func ") {
				rest := strings.TrimSpace(strings.TrimPrefix(line, "func "))
				kind := "fn"
				if strings.HasPrefix(rest, "(") {
					if closeIdx := strings.Index(rest, ")"); closeIdx > 0 {
						rest = strings.TrimSpace(rest[closeIdx+1:])
						kind = "m"
					}
				}
				if cut := strings.IndexAny(rest, "(["); cut > 0 {
					name := strings.TrimSpace(rest[:cut])
					if name != "" {
						out = append(out, editorSymbol{kind: kind, name: name, line: lineNo})
					}
				}
			} else if strings.HasPrefix(line, "type ") {
				fields := strings.Fields(line)
				if len(fields) >= 2 {
					out = append(out, editorSymbol{kind: "T", name: fields[1], line: lineNo})
				}
			}
		case ".ts", ".tsx", ".js", ".jsx":
			clean := strings.TrimPrefix(line, "export ")
			clean = strings.TrimPrefix(clean, "default ")
			clean = strings.TrimPrefix(clean, "async ")
			switch {
			case strings.HasPrefix(clean, "function "):
				rest := strings.TrimSpace(strings.TrimPrefix(clean, "function "))
				if cut := strings.IndexAny(rest, "(<"); cut > 0 {
					out = append(out, editorSymbol{kind: "fn", name: strings.TrimSpace(rest[:cut]), line: lineNo})
				}
			case strings.HasPrefix(clean, "class "):
				fields := strings.Fields(clean)
				if len(fields) >= 2 {
					out = append(out, editorSymbol{kind: "C", name: strings.TrimRight(fields[1], "{"), line: lineNo})
				}
			case strings.HasPrefix(clean, "interface "), strings.HasPrefix(clean, "type "):
				fields := strings.Fields(clean)
				if len(fields) >= 2 {
					out = append(out, editorSymbol{kind: "T", name: strings.TrimRight(fields[1], "=<"), line: lineNo})
				}
			}
		case ".py":
			if strings.HasPrefix(line, "def ") || strings.HasPrefix(line, "async def ") {
				rest := strings.TrimPrefix(strings.TrimPrefix(line, "async "), "def ")
				if cut := strings.Index(rest, "("); cut > 0 {
					out = append(out, editorSymbol{kind: "fn", name: strings.TrimSpace(rest[:cut]), line: lineNo})
				}
			} else if strings.HasPrefix(line, "class ") {
				rest := strings.TrimPrefix(line, "class ")
				if cut := strings.IndexAny(rest, "(:"); cut > 0 {
					out = append(out, editorSymbol{kind: "C", name: strings.TrimSpace(rest[:cut]), line: lineNo})
				}
			}
		case ".rs":
			clean := strings.TrimPrefix(line, "pub(crate) ")
			clean = strings.TrimPrefix(clean, "pub ")
			clean = strings.TrimPrefix(clean, "async ")
			switch {
			case strings.HasPrefix(clean, "fn "):
				rest := strings.TrimSpace(strings.TrimPrefix(clean, "fn "))
				if cut := strings.IndexAny(rest, "(<"); cut > 0 {
					out = append(out, editorSymbol{kind: "fn", name: strings.TrimSpace(rest[:cut]), line: lineNo})
				}
			case strings.HasPrefix(clean, "struct "), strings.HasPrefix(clean, "enum "), strings.HasPrefix(clean, "trait "):
				fields := strings.Fields(clean)
				if len(fields) >= 2 {
					out = append(out, editorSymbol{kind: "T", name: strings.TrimRight(fields[1], "{<("), line: lineNo})
				}
			case strings.HasPrefix(clean, "impl "):
				rest := strings.TrimSpace(strings.TrimPrefix(clean, "impl "))
				if cut := strings.Index(rest, "{"); cut > 0 {
					rest = strings.TrimSpace(rest[:cut])
				}
				if rest != "" {
					out = append(out, editorSymbol{kind: "C", name: "impl " + rest, line: lineNo})
				}
			}
		case ".css", ".scss":
			if strings.HasSuffix(line, "{") && !strings.HasPrefix(line, "/*") && !strings.HasPrefix(line, "//") {
				name := strings.TrimSpace(strings.TrimSuffix(line, "{"))
				if name != "" && len(name) <= 48 {
					out = append(out, editorSymbol{kind: "H", name: name, line: lineNo})
				}
			}
		case ".sh", ".zsh", ".bash":
			if strings.HasPrefix(line, "function ") {
				fields := strings.Fields(line)
				if len(fields) >= 2 {
					out = append(out, editorSymbol{kind: "fn", name: strings.TrimRight(fields[1], "(){"), line: lineNo})
				}
			} else if strings.Contains(line, "()") && strings.HasSuffix(line, "{") {
				if cut := strings.Index(line, "()"); cut > 0 {
					name := strings.TrimSpace(line[:cut])
					if name != "" && !strings.ContainsAny(name, " \t") {
						out = append(out, editorSymbol{kind: "fn", name: name, line: lineNo})
					}
				}
			}
		case ".md", ".mdx":
			if strings.HasPrefix(line, "#") {
				name := strings.TrimSpace(strings.TrimLeft(line, "#"))
				if name != "" {
					out = append(out, editorSymbol{kind: "H", name: name, line: lineNo})
				}
			}
		}
		if len(out) >= 120 {
			break
		}
	}
	return out
}

func (s *editorTabState) symbols() []editorSymbol {
	version := s.buffer.Version()
	if s.symbolBuffer != s.buffer || s.symbolVersion != version || s.symbolPath != s.path {
		s.symbolBuffer, s.symbolVersion, s.symbolPath = s.buffer, version, s.path
		s.cachedSyms = extractEditorSymbols(s.path, s.buffer.String())
		for i := range s.cachedSyms {
			s.cachedSyms[i].name = strings.Clone(s.cachedSyms[i].name)
		}
	}
	return s.cachedSyms
}

func syncEditorMetrics(s *editorTabState) {
	if s == nil || s.buffer == nil {
		return
	}
	var sel editor.Selection
	if s.code != nil {
		sel = s.code.Selection()
	}
	snap := s.buffer.Snapshot()
	if s.metricsBuffer == s.buffer && s.metricsVersion == snap.Version() && s.cachedSel == sel {
		return
	}
	s.metricsBuffer, s.metricsVersion, s.cachedSel = s.buffer, snap.Version(), sel
	s.cachedLines = snap.LineCount()
	pos := snap.Pos(sel.Head)
	s.cachedCurLine = pos.Line + 1
	s.cachedCurCol = utf8.RuneCountInString(snap.Slice(sel.Head-pos.Col, sel.Head)) + 1
	s.cachedSelLen = 0
	snap.Chunks(sel.Start(), sel.End(), func(chunk string) bool {
		s.cachedSelLen += utf8.RuneCountInString(chunk)
		return true
	})
}

// editorOutlinePanel 画右侧 204px 可折叠符号大纲面板：支持光标联动高亮当前符号、轻量筛选与一键跳转。
func (a *app) editorOutlinePanel(c *ui.Context, pal palette, s *editorTabState) {
	syncEditorMetrics(s)
	allSyms := s.symbols()
	curLine := s.cachedCurLine
	// 找出当前光标所在的最近一个符号（行号 <= curLine 的最后一个）
	activeSymLine := -1
	for _, sym := range allSyms {
		if sym.line <= curLine {
			activeSymLine = sym.line
		}
	}
	q := strings.TrimSpace(a.editorOutlineFilter)
	var syms []editorSymbol
	if q == "" {
		syms = allSyms
	} else {
		qLow := strings.ToLower(q)
		for _, sym := range allSyms {
			if strings.Contains(strings.ToLower(sym.name), qLow) {
				syms = append(syms, sym)
			}
		}
	}

	ui.Column(c).Width(204).Shrink(0).FillHeight().
		BorderWidth(0, 0, 0, 1).BorderColor(pal.hairline).Children(func() {
		ui.Row(c).Height(28).Shrink(0).FillWidth().Padding(0, 10).Gap(6).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(pal.hairline).Children(func() {
			drawIcon(c, iconOutline, 11, pal.inkSubtle)
			ui.Text(c, T("大纲", "Outline")).FontSize(uiFontSize(textCaption)).
				FontWeight(weightSemibold).TextColor(pal.inkSubtle)
			ui.Spacer(c)
			ui.Textf(c, "%d", len(syms)).FontSize(uiFontSize(rowChipText)).FontFeatures("tnum").TextColor(pal.inkTertiary)
		})
		if len(allSyms) > 6 {
			ui.Box(c).Shrink(0).Padding(6, 8, 2, 8).Children(func() {
				searchField(c, pal, &a.editorOutlineFilter, T("筛选符号…", "Filter symbols…"))
			})
		}
		if len(syms) == 0 {
			ui.Box(c).Grow(1).Padding(12).Children(func() {
				msg := T("当前文件无可索引符号", "No symbols indexed")
				if q != "" {
					msg = T("无匹配符号", "No matching symbols")
				}
				ui.Text(c, msg).FontSize(uiFontSize(textCaption)).TextColor(pal.inkTertiary)
			})
			return
		}
		ui.Scroll(c).Grow(1).FillWidth().TrackScroll(&a.editorOutlineScroll).Padding(4, 6).Gap(1).Children(func() {
			for _, sym := range syms {
				isCur := sym.line == activeSymLine
				row := ui.ButtonBase(c).Height(24).FillWidth().Radius(radiusXS).Padding(0, 6).Gap(6).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(sym.name)
				bg, fg := ui.Transparent, pal.inkMuted
				if isCur {
					bg, fg = pal.selection, pal.ink
				} else if row.Hovered() {
					bg = pal.rowHover
				}
				row.Background(bg)
				fadeColors(row)
				badgeColor := pal.accentBlue
				switch sym.kind {
				case "T", "C":
					badgeColor = pal.accentAmber
				case "H":
					badgeColor = pal.accentTeal
				}
				row.Children(func() {
					ui.Text(c, sym.kind).Font("monospace").FontSize(uiFontSize(rowChipText)).FontWeight(weightSemibold).
						MinWidth(14).TextColor(badgeColor)
					nTxt := ui.Text(c, sym.name).FontSize(uiFontSize(textCaption)).SingleLine().
						Grow(1).MinWidth(0).TextColor(fg)
					if isCur {
						nTxt.FontWeight(weightMedium)
					}
					ui.Textf(c, "%d", sym.line).Font("monospace").FontSize(uiFontSize(rowChipText)).
						FontFeatures("tnum").TextColor(pal.inkTertiary)
				})
				if row.Clicked() && s.code != nil {
					s.code.GoTo(editor.Pos{Line: max(0, sym.line-1), Col: 0})
				}
			}
		})
	})
}

func editorLangLabel(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".go":
		return "Go"
	case ".ts":
		return "TypeScript"
	case ".tsx":
		return "TSX"
	case ".js":
		return "JavaScript"
	case ".jsx":
		return "JSX"
	case ".py":
		return "Python"
	case ".rs":
		return "Rust"
	case ".md", ".mdx":
		return "Markdown"
	case ".json":
		return "JSON"
	case ".yaml", ".yml":
		return "YAML"
	case ".html":
		return "HTML"
	case ".css":
		return "CSS"
	case ".sh", ".zsh":
		return "Shell"
	default:
		return T("纯文本", "Plain Text")
	}
}

// editorStatusBar 画编辑器底部 24px 交互式专业状态栏：分支、Git 基线、保存态、实时光标 Ln/Col（点击跳行）、总行数、语言、字号与自动换行开关。
func (a *app) editorStatusBar(c *ui.Context, pal palette, s *editorTabState) {
	syncEditorMetrics(s)
	lines := s.cachedLines
	ln, col, selLen := s.cachedCurLine, s.cachedCurCol, s.cachedSelLen
	baseline := "HEAD"
	if s.section == gitrepo.SectionUnstaged {
		baseline = "Index"
	}
	dirty := s.buffer.Modified()

	ui.Row(c).Height(24).Shrink(0).FillWidth().Padding(0, 12).Gap(10).AlignItems(ui.Center).
		Background(pal.chip).BorderWidth(1, 0, 0, 0).BorderColor(pal.hairline).Children(func() {
		if a.branch != "" {
			ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
				drawIcon(c, iconGitBranch, 10, pal.inkSubtle)
				ui.Text(c, a.branch).FontSize(uiFontSize(textCaption)).SingleLine().TextColor(pal.inkMuted)
			})
		}
		ui.Textf(c, T("基线 %s", "Base %s"), baseline).FontSize(uiFontSize(textCaption)).TextColor(pal.inkSubtle)
		if dirty {
			ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Box(c).Size(6, 6).Shrink(0).Radius(radiusPill).Background(pal.accentAmber)
				ui.Text(c, T("未保存", "Unsaved")).FontSize(uiFontSize(textCaption)).FontWeight(weightMedium).TextColor(pal.accentAmber)
			})
		} else {
			ui.Text(c, T("已保存", "Saved")).FontSize(uiFontSize(textCaption)).TextColor(pal.inkSubtle)
		}

		ui.Spacer(c)

		// 实时光标位置（点击弹出跳行 :N）
		posLabel := fmt.Sprintf("Ln %d, Col %d", ln, col)
		if selLen > 0 {
			posLabel = Tf("Ln %d, Col %d (%d 选中)", "Ln %d, Col %d (%d selected)", ln, col, selLen)
		}
		posBtn := ui.ButtonBase(c).Height(20).Radius(radiusXS).Padding(0, 6).Center().Shrink(0).
			Cursor(ui.CursorPointer).Label(posLabel).
			Tooltip(Tf("点击跳转到指定行号 %s", "Click to jump to line %s", K("⌃G")))
		if posBtn.Hovered() {
			posBtn.Background(pal.rowHover)
		}
		fadeColors(posBtn)
		posBtn.Children(func() {
			ui.Text(c, posLabel).Font("monospace").FontFeatures("tnum").FontSize(uiFontSize(textCaption)).TextColor(pal.inkMuted)
		})
		if posBtn.Clicked() {
			a.openQuickOpen(":")
		}

		ui.Textf(c, T("%d 行", "%d lines"), lines).FontSize(uiFontSize(textCaption)).
			FontFeatures("tnum").TextColor(pal.inkSubtle)
		ui.Text(c, editorLangLabel(s.path)).FontSize(uiFontSize(textCaption)).TextColor(pal.inkMuted)

		// 可点击切换代码主题（Vitesse / GitHub / Tokyo Night / Catppuccin）
		themeLabel := codeThemeLabel(a.codeTheme)
		themeBtn := ui.ButtonBase(c).Height(20).Radius(radiusXS).Padding(0, 6).Center().Shrink(0).
			Cursor(ui.CursorPointer).Label(themeLabel).
			Tooltip(T("点击切换代码高亮主题（Vitesse / GitHub / Tokyo Night / Catppuccin）", "Click to cycle code theme"))
		if themeBtn.Hovered() {
			themeBtn.Background(pal.rowHover)
		}
		fadeColors(themeBtn)
		themeBtn.Children(func() {
			ui.Text(c, themeLabel).FontSize(uiFontSize(textCaption)).TextColor(pal.inkMuted)
		})
		if themeBtn.Clicked() {
			a.cycleCodeTheme()
		}

		// 可点击切换保存时自动格式化（Fmt）
		fmtLabel := T("格式化: 关", "Fmt: Off")
		fmtCol := pal.inkSubtle
		if a.formatOnSave {
			fmtLabel = T("格式化: 开", "Fmt: On")
			fmtCol = pal.accent
		}
		fmtBtn := ui.ButtonBase(c).Height(20).Radius(radiusXS).Padding(0, 6).Center().Shrink(0).
			Cursor(ui.CursorPointer).Label(fmtLabel).
			Tooltip(T("保存（⌘S）时自动格式化代码（Go / JSON / TS / JS / Python / Rust）", "Toggle Format on Save (⌘S)"))
		if fmtBtn.Hovered() {
			fmtBtn.Background(pal.rowHover)
		}
		fadeColors(fmtBtn)
		fmtBtn.Children(func() {
			ui.Text(c, fmtLabel).FontSize(uiFontSize(textCaption)).TextColor(fmtCol)
		})
		if fmtBtn.Clicked() {
			a.setFormatOnSave(!a.formatOnSave)
		}

		ui.Textf(c, "%.0fpx", a.codeSizeValue()).Font("monospace").FontSize(uiFontSize(rowChipText)).TextColor(pal.inkTertiary)
		ui.Text(c, "UTF-8 · LF").Font("monospace").FontSize(uiFontSize(rowChipText)).TextColor(pal.inkTertiary)

		wrapLabel := T("不换行", "No Wrap")
		if a.wrapCode {
			wrapLabel = T("自动换行", "Wrap")
		}
		wrapBtn := ui.ButtonBase(c).Height(20).Radius(radiusXS).Padding(0, 6).Center().Shrink(0).
			Cursor(ui.CursorPointer).Label(wrapLabel).Tooltip(T("点击切换自动换行", "Click to toggle Soft Wrap"))
		if wrapBtn.Hovered() {
			wrapBtn.Background(pal.rowHover)
		}
		fadeColors(wrapBtn)
		wrapBtn.Children(func() {
			ui.Text(c, wrapLabel).FontSize(uiFontSize(textCaption)).TextColor(pal.inkSubtle)
		})
		if wrapBtn.Clicked() {
			a.setCodeWrap(!a.wrapCode)
		}
	})
}

// editorTabChip 画一枚文件 tab（带语言色标圆点与完整右键菜单），返回元素和关闭 × 点击态。
func (a *app) editorTabChip(c *ui.Context, pal palette, idx int, tab *editorTabState) (ui.Element, bool) {
	t := c.Theme()
	active := idx == a.editorPane.active
	name := filepath.Base(tab.path)
	dirty := tab.buffer != nil && tab.buffer.Modified()

	chip := ui.ButtonBase(c).Height(24).Shrink(0).MinWidth(104).MaxWidth(220).
		Radius(radiusSM).Padding(0, 6).Gap(5).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).Label(name).Tooltip(tab.path)

	bg, fg, bd := ui.Transparent, pal.inkMuted, ui.Transparent
	switch {
	case active:
		bg, fg, bd = pal.rowSelected, pal.ink, pal.hairlineStrong
	case chip.Hovered():
		bg = pal.rowHover
	}
	chip.Background(bg).Border(1, bd)
	fadeColors(chip)

	// 完整专业右键菜单
	chip.ContextMenu(func(m *ui.Menu) {
		if m.Item(T("关闭", "Close")).Chosen() {
			a.closeEditorTab(idx)
		}
		if m.Item(T("关闭其他标签页", "Close Others")).Disabled(len(a.editorPane.tabs) <= 1).Chosen() {
			a.closeOtherEditorTabs(idx)
		}
		if m.Item(T("关闭右侧标签页", "Close to the Right")).Disabled(idx >= len(a.editorPane.tabs)-1).Chosen() {
			a.closeEditorTabsToRight(idx)
		}
		if m.Item(T("全部关闭", "Close All")).Chosen() {
			a.closeAllEditorTabs()
		}
		m.Separator()
		if m.Item(T("在右侧分栏打开", "Open in Split Editor")).Disabled(len(a.editorPane.tabs) < 2).Chosen() {
			a.openInEditorSplit(idx)
		}
		if dirty {
			if m.Item(T("还原未保存的改动", "Revert Unsaved Changes")).Chosen() {
				a.revertEditorTab(tab)
			}
		}
		if m.Item(T("从磁盘重新加载", "Reload from Disk")).Chosen() {
			a.reloadEditorTabFromDisk(tab)
		}
		m.Separator()
		if m.Item(T("重命名…", "Rename…")).Chosen() {
			a.openWsRenameDialog(tab.path)
		}
		if m.Item(T("删除文件…", "Delete File…")).Chosen() {
			a.confirmDeleteWorkspaceFile(tab.path)
		}
		m.Separator()
		if m.Item(T("复制相对路径", "Copy Relative Path")).Chosen() {
			a.copyText = tab.path
		}
		if a.revealPath != nil && a.repoPath != "" {
			if m.Item(T("在访达中显示", "Reveal in Finder")).Chosen() {
				a.revealPath(filepath.Join(a.repoPath, filepath.FromSlash(tab.path)))
			}
		}
	})

	var closeClicked bool
	chip.Children(func() {
		if dirty {
			ui.Box(c).Size(6, 6).Shrink(0).Radius(radiusPill).
				Background(t.Accent).Label(T("未保存的改动", "Unsaved changes"))
		} else {
			ui.Box(c).Size(6, 6).Shrink(0).Radius(radiusPill).
				Background(editorFileColor(tab.path, pal))
		}
		ui.Text(c, name).FontSize(uiFontSize(textCaption)).SingleLine().
			Grow(1).MinWidth(0).TextColor(fg)
		closeBtn := ui.ButtonBase(c).Size(16, 16).Shrink(0).Radius(radiusXS).
			Cursor(ui.CursorPointer).
			Label(Tf("关闭文件标签页 %s", "Close File Tab %s", name))
		if closeBtn.Hovered() {
			closeBtn.Background(pal.rowSelected)
		}
		fadeColors(closeBtn)
		closeBtn.Children(func() {
			ui.Row(c).AlignItems(ui.Center).Justify(ui.Center).Fill().Children(func() {
				drawIcon(c, iconX, 10, pal.inkSubtle)
			})
		})
		if closeBtn.Clicked() {
			closeClicked = true
		}
	})
	if chip.Clicked() && !closeClicked {
		a.activateEditorTab(idx)
	}
	return chip, closeClicked
}

// 「编辑器」视图原先在顶栏右侧摆「保存 / 还原」两颗按钮，现在不摆了：
// 保存只剩 ⌘S（见 keys.go），还原交给「关掉这个 tab」那条会先问一句的路。
// 顶栏因此只留视图切换与仓库级动作。
