package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/CarlOpenLab/Gloss/internal/gitrepo"
)

func textEditorTab(text string) *editorTabState {
	buf := editor.NewBuffer(text)
	return &editorTabState{path: "sample.go", buffer: buf, code: &editor.State{Buffer: buf}}
}

func TestEditorFindTracksBufferChanges(t *testing.T) {
	s := textEditorTab("foo bar")
	a := &app{editorFind: editorFindState{query: "foo", replace: "baz"}}
	a.syncEditorFindMatches(s)
	s.buffer.Set("bar foo")
	a.replaceCurrentFindMatch(s)
	if got := s.buffer.String(); got != "bar baz" {
		t.Fatalf("等长编辑后替换了旧位置：%q", got)
	}
	if !s.buffer.Undo() || s.buffer.String() != "bar foo" {
		t.Fatal("单次替换无法撤销")
	}
	*s = *textEditorTab("foo bar")
	a.syncEditorFindMatches(s)
	*s = *textEditorTab("bar foo")
	a.replaceCurrentFindMatch(s)
	if got := s.buffer.String(); got != "bar baz" {
		t.Fatalf("重载后替换了旧位置：%q", got)
	}
}

func TestEditorFindNavigation(t *testing.T) {
	s := textEditorTab("abc abc")
	a := &app{editorFind: editorFindState{query: "abc", replace: "abcd"}}
	a.jumpEditorFind(s, 1)
	if s.code.SelectedText() != "abc" || s.code.Selection().Start() != 0 {
		t.Fatal("首次跳转不应跳过第一处")
	}
	a.jumpEditorFind(s, -1)
	if s.code.Selection().Start() != 4 {
		t.Fatal("上一处未循环到末尾")
	}
	a.jumpEditorFind(s, 1)
	a.replaceCurrentFindMatch(s)
	if got := s.code.Selection().Start(); got != 5 {
		t.Fatalf("应跳过新插入的匹配，实际位置 %d", got)
	}
	a.replaceCurrentFindMatch(s)
	if got := s.buffer.String(); got != "abcd abcd" {
		t.Errorf("连续替换结果 %q", got)
	}
}

func TestEditorFindFollowsSelection(t *testing.T) {
	s := textEditorTab("one one")
	a := &app{editorFind: editorFindState{query: "one", replace: "two"}}
	a.jumpEditorFind(s, 1)
	s.code.Select(7, 4)
	a.replaceCurrentFindMatch(s)
	if got := s.buffer.String(); got != "one two" {
		t.Fatalf("应替换手动选中的匹配，实际 %q", got)
	}
}

func TestEditorFindCount(t *testing.T) {
	s := textEditorTab(strings.Repeat("a", editorFindLimit+1))
	a := &app{editorFind: editorFindState{on: true, query: "a"}}
	tt := ui.NewTester(func(c *ui.Context) { a.editorFindBar(c, palette{}, s) }, 800, 100)
	tt.Frame()
	if !tt.HasText(T("共 2000+ 处", "Matches: 2000+")) {
		t.Fatalf("未选中时应只显示总数和截断提示：%q", tt.Texts())
	}
	a.jumpEditorFind(s, 1)
	tt.Frame()
	if !tt.HasText("1 / 2000+") {
		t.Fatalf("选中后应显示当前序号：%q", tt.Texts())
	}
}

func TestEditorReplaceAll(t *testing.T) {
	for _, tc := range []struct {
		text, query, want string
		matchCase, word   bool
	}{
		{"İ字 KeY key", "key", "İ字 X X", false, false},
		{"İ字 KeY key", "key", "İ字 KeY X", true, false},
		{"关键词 关键词库 前关键词 （关键词）", "关键词", "X 关键词库 前关键词 （X）", false, true},
		{"_id id3 élèveid id中 (id)", "id", "_id id3 élèveid id中 (X)", true, true},
		{strings.Repeat("a ", 2017), "a", strings.Repeat("X ", 2017), false, false},
	} {
		s := textEditorTab(tc.text)
		a := &app{editorFind: editorFindState{query: tc.query, replace: "X", matchCase: tc.matchCase, wholeWord: tc.word}}
		a.replaceAllFindMatches(s)
		if got := s.buffer.String(); got != tc.want {
			t.Errorf("查找 %q 后应有 %d 处 X，实际 %d，结果开头 %.48q", tc.query, strings.Count(tc.want, "X"), strings.Count(got, "X"), got)
		}
		if !s.buffer.Undo() || s.buffer.String() != tc.text {
			t.Errorf("%q 全部替换应能一步撤销", tc.query)
		}
	}
}

func TestEditorSymbolsTrackBufferAndPath(t *testing.T) {
	s := textEditorTab("func One() {}\n# Title")
	a := &app{editorPane: editorPaneState{tabs: []*editorTabState{s}}}
	a.quickOpen.query = "@"
	for _, want := range []string{"One", "Two", "Title"} {
		switch want {
		case "Two":
			s.buffer.Set("func Two() {}\n# Title")
		case "Title":
			s.path = "sample.md"
		}
		syms := s.symbols()
		items, _ := a.quickOpenItems(palette{})
		if len(syms) != 1 || syms[0].name != want || len(items) != 1 || items[0].title != want {
			t.Fatalf("大纲与快开应同时显示 %s，得到 %+v、%+v", want, syms, items)
		}
	}
}

func TestEditorLineNavigation(t *testing.T) {
	s := textEditorTab("first\n甲乙" + strings.Repeat("文", 80) + "\n")
	a := &app{editorPane: editorPaneState{tabs: []*editorTabState{s}}}
	a.quickOpen.query = ":2:3"
	items, _ := a.quickOpenItems(palette{})
	if len(items) != 1 || items[0].sub != "甲乙"+strings.Repeat("文", 70)+"…" {
		t.Fatalf("预览没有按字符截断：%+v", items)
	}
	a.runQuickOpenItem(items[0])
	syncEditorMetrics(s)
	if s.cachedCurLine != 2 || s.cachedCurCol != 3 || s.cachedLines != 3 || s.code.Cursor() != len("first\n甲乙") {
		t.Fatalf("跳行结果 %d:%d，字节位置 %d", s.cachedCurLine, s.cachedCurCol, s.code.Cursor())
	}
	s.code.Select(s.code.Cursor(), 1)
	syncEditorMetrics(s)
	if s.cachedCurLine != 1 || s.cachedCurCol != 2 || s.cachedSelLen != 7 {
		t.Fatalf("反向选择后行列或选中字符数错误：%d:%d (%d)", s.cachedCurLine, s.cachedCurCol, s.cachedSelLen)
	}
}

func BenchmarkEditorLargeFile(b *testing.B) {
	s := textEditorTab(strings.Repeat("func Sample() { return }\n", 40000))
	a := &app{editorPane: editorPaneState{tabs: []*editorTabState{s}}}
	a.editorFind.query = "missing"
	a.quickOpen.query = ":39999:8"
	syncEditorMetrics(s)
	a.syncEditorFindMatches(s)
	b.Run("IdleMetricsAndFind", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			syncEditorMetrics(s)
			a.syncEditorFindMatches(s)
		}
	})
	b.Run("LinePreview", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			a.quickOpenItems(palette{})
		}
	})
}

// selectEditorFile 把文件栏选中挪到某个文件上，并让编辑器跟上 —— 复刻用户在
// 左栏点一下的那条路（treeRowIn 的点击处理里就是这么调的：改选中、再同步编辑器）。
//
// 编辑器视图的左栏列的是整个工作区，别的视图里是改动 —— 跟着视图挑那份列表。
func selectEditorFile(t *testing.T, a *app, path string) {
	t.Helper()
	list, sel := &a.files, &a.fileSel
	if a.viewMode == viewModeEditor {
		list, sel = &a.wsFiles, &a.wsSel
	}
	for i := range *list {
		if pathOf((*list)[i]) == path {
			*sel = i
			a.openEditorSelection()
			return
		}
	}
	t.Fatalf("文件栏里没有 %s", path)
}

// 进「编辑器」视图该把左栏那个文件读进来，并配好 git 基线。
func TestEditorViewLoadsSelectedFile(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	selectEditorFile(t, a, "internal/server/handler.go")
	a.setViewMode(viewModeEditor)
	settle(t, a)

	s := a.activeEditorTab()
	if s == nil || s.code == nil || s.buffer == nil {
		var errText string
		if s != nil {
			errText = s.err
		}
		t.Fatalf("编辑器没读到文件：%q", errText)
	}
	if got := s.buffer.String(); !strings.Contains(got, "line 3: CHANGED AGAIN") {
		t.Errorf("读到的不是工作区那一份：%q", got)
	}
	if s.base == nil {
		t.Error("未暂存的文件该有 index 基线（行号槽要显示相对 index 的改动）")
	}
}

// 换文件（左栏选中变了）编辑器要跟着换缓冲区。
func TestEditorViewFollowsFileSelection(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	a.setViewMode(viewModeEditor)
	settle(t, a)

	selectEditorFile(t, a, "README.md")
	settle(t, a)

	if got := a.activeEditorTab(); got == nil || got.path != "README.md" {
		t.Fatalf("编辑器该跟到 README.md，实际 %+v", got)
	}
	if got := a.activeEditorTab().buffer.String(); !strings.Contains(got, "新的一行") {
		t.Errorf("README 内容不对：%q", got)
	}
}

// 保存只写工作区、不动 index；而且编辑器视图存完要继续留着（不像「编辑代码」
// 对话框那样存完就关）。
func TestEditorViewSaveWritesWorktreeOnly(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	selectEditorFile(t, a, "README.md")
	a.setViewMode(viewModeEditor)
	settle(t, a)
	s := a.activeEditorTab()
	if s == nil || s.code == nil {
		var errText string
		if s != nil {
			errText = s.err
		}
		t.Fatalf("编辑器没打开：%q", errText)
	}

	s.buffer.Set("编辑器视图改的\n")
	a.saveEditorPane()
	settle(t, a)

	if got := readDisk(t, filepath.Join(a.repoPath, "README.md")); got != "编辑器视图改的\n" {
		t.Errorf("磁盘上是 %q", got)
	}
	if got := indexContents(t, a.repoPath, "README.md"); strings.Contains(got, "编辑器视图改的") {
		t.Errorf("保存不该动 index，实际 %q", got)
	}
	if a.activeEditorTab() != s || s.code == nil {
		t.Error("编辑器视图保存后该继续留着")
	}
	if s.buffer.Modified() {
		t.Error("存完不该再显示未保存圆点")
	}
	if got := listedFile(t, a, "README.md").Section; got != gitrepo.SectionUnstaged {
		t.Errorf("保存后该回到未暂存段，实际 %v", got)
	}
}

// 换仓库要把编辑器缓冲区丢掉 —— 否则下一次保存会把上一个仓库的内容写进新仓库
// （保存用的是 a.repoPath 底下的相对路径）。
func TestSwitchRepoClosesEditorPane(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	a.setViewMode(viewModeEditor)
	settle(t, a)
	s := a.activeEditorTab()
	if s == nil || s.code == nil {
		t.Fatal("前置条件：编辑器该已打开")
	}

	a.openEditorFind(true)
	a.syncEditorFindMatches(s)
	a.openQuickOpen(":")
	a.openRepo(newRepoDir(t))
	settle(t, a)

	if a.editorFind.on || a.editorFind.lastBuffer != nil || a.quickOpen.on {
		t.Error("换仓库后不应保留旧项目的查找栏、缓冲区引用或快开面板")
	}
	if len(a.editorPane.tabs) != 0 {
		t.Error("换仓库后文件 tab 该清空")
	}
	if !s.dead {
		t.Error("换仓库后旧 tab 该标 dead，迟到的读盘结果才不会写回来")
	}
}

// 「编辑器」视图的统一顶栏提供「保存」胶囊按钮（未修改时置灰禁用），不摆「还原」按钮。
func TestEditorViewToolbarHasNoSaveOrRevert(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	a.setViewMode(viewModeEditor)
	settle(t, a)

	tt := ui.NewTester(a.view, 1280, 860)
	tt.Frame()
	if tt.HasText("还原") {
		t.Errorf("编辑器顶栏不该再有 %q，实际文本：%q", "还原", tt.Texts())
	}
	saveInfo, ok := tt.Access("保存")
	if !ok {
		t.Fatalf("编辑器顶栏该有「保存」按钮：%q", tt.Texts())
	}
	if !saveInfo.Disabled {
		t.Errorf("文件未修改时「保存」按钮应为禁用态")
	}
}

// 「编辑器」视图整屏该同时出现左栏文件列表和右边的编辑器栏头。
func TestEditorViewRendersFileListAndHeader(t *testing.T) {
	t.Parallel()
	a := richApp(t)
	a.setViewMode(viewModeEditor)
	settle(t, a)

	tt := ui.NewTester(a.view, 1280, 860)
	tt.Frame()
	active := a.activeEditorTab()
	if active == nil {
		t.Fatal("编辑器视图该自动打开一个文件")
	}
	for _, want := range []string{"README.md", active.path} {
		if !tt.HasText(want) {
			t.Errorf("界面上找不到 %q，实际文本：%q", want, tt.Texts())
		}
	}
}
