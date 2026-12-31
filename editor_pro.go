package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/CarlOpenLab/Gloss/internal/filetree"
	"github.com/CarlOpenLab/Gloss/internal/gitrepo"
)

// —— 专业编辑器增强：Quick Open / 跳行 / 符号快跳 / 查找替换 / 文件管理 / 左右分栏 ——

type quickOpenState struct {
	on        bool
	query     string
	lastQuery string
	sel       int
	scrollSel bool
}

type editorFindMatch struct {
	start int
	end   int
}

type editorFindState struct {
	on          bool
	replaceOpen bool
	query       string
	replace     string
	matchCase   bool
	wholeWord   bool
	cur         int
	focusInput  bool
	lastBuffer  *editor.Buffer
	lastVersion uint64
	lastQuery   string
	lastCase    bool
	lastWord    bool
	matches     []editorFindMatch
	truncated   bool
}

type wsFileDlgKind int

const (
	wsDlgNewFile wsFileDlgKind = iota
	wsDlgNewFolder
	wsDlgRename
)

type wsFileDialogState struct {
	on      bool
	kind    wsFileDlgKind
	oldPath string
	input   string
	errMsg  string
}

// editorFileColor 按文件扩展名返回语义色标，让文件标签与快查列表一眼区分语言。
func editorFileColor(path string, pal palette) ui.Color {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".go":
		return pal.accentTeal
	case ".ts", ".tsx":
		return pal.accentBlue
	case ".js", ".jsx", ".mjs", ".cjs":
		return pal.accentAmber
	case ".py":
		return pal.success
	case ".rs":
		return pal.delBar
	case ".md", ".mdx":
		return pal.accent
	case ".json", ".yaml", ".yml", ".toml":
		return pal.accentAmber
	case ".css", ".scss", ".html":
		return pal.accentBlue
	case ".sh", ".zsh", ".bash":
		return pal.success
	default:
		return pal.inkSubtle
	}
}

// MyGo 的列按字节计，界面列和预览长度按字符计。
func byteAtRune(text string, n int) int {
	for i := range text {
		if n == 0 {
			return i
		}
		n--
	}
	return len(text)
}

// —— 1. Quick Open (⌘P) / Go to Line (⌃G / :N) / Go to Symbol (⌘⇧O / @sym) ——

func (a *app) openQuickOpen(prefix string) {
	if !a.repoReady() {
		return
	}
	a.quickOpen = quickOpenState{
		on:        true,
		query:     prefix,
		lastQuery: prefix,
		sel:       0,
		scrollSel: true,
	}
}

func (a *app) closeQuickOpen() {
	a.quickOpen = quickOpenState{}
}

type quickOpenItem struct {
	title  string
	sub    string
	badge  string
	dotCol ui.Color
	file   *gitrepo.File
	line   int // >0 表示跳转到行/符号
	col    int
	isOpen bool
}

func parseLineColQuery(raw string) (line, col int, ok bool) {
	s := strings.TrimSpace(strings.TrimPrefix(raw, ":"))
	if s == "" {
		return 0, 0, false
	}
	parts := strings.Split(s, ":")
	ln, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil || ln <= 0 {
		return 0, 0, false
	}
	c := 1
	if len(parts) >= 2 && strings.TrimSpace(parts[1]) != "" {
		if cv, err := strconv.Atoi(strings.TrimSpace(parts[1])); err == nil && cv > 0 {
			c = cv
		}
	}
	return ln, c, true
}

func (a *app) quickOpenItems(pal palette) ([]quickOpenItem, string) {
	q := strings.TrimSpace(a.quickOpen.query)

	// 模式 1：`:行号` 或 `:行号:列号` -> 跳转到行
	if strings.HasPrefix(q, ":") {
		cur := a.activeEditorTab()
		if cur == nil || cur.buffer == nil {
			return nil, T("请先打开一个文本文件再跳转行号", "Open a text file first to jump to a line")
		}
		lines := cur.buffer.LineCount()
		ln, col, ok := parseLineColQuery(q)
		if !ok {
			return nil, Tf("输入行号（1–%d），支持 :行:列，例如 :42 或 :42:8",
				"Type a line number (1–%d), e.g. :42 or :42:8", lines)
		}
		ln = min(ln, lines)
		preview := strings.TrimSpace(cur.buffer.Line(ln - 1))
		if cut := byteAtRune(preview, 72); cut < len(preview) {
			preview = preview[:cut] + "…"
		}
		return []quickOpenItem{{
			title:  Tf("跳转到第 %d 行，第 %d 列", "Go to Line %d, Column %d", ln, col),
			sub:    preview,
			badge:  fmt.Sprintf("Ln %d", ln),
			dotCol: pal.accent,
			line:   ln,
			col:    col,
		}}, ""
	}

	// 模式 2：`@符号` -> 当前文件符号快跳
	if strings.HasPrefix(q, "@") {
		cur := a.activeEditorTab()
		if cur == nil || cur.buffer == nil {
			return nil, T("当前没有打开的文本文件", "No active text file")
		}
		symQ := strings.TrimSpace(strings.TrimPrefix(q, "@"))
		syms := cur.symbols()
		var out []quickOpenItem
		for _, sym := range syms {
			if symQ != "" && !filetree.FuzzyMatch(sym.name, symQ) {
				continue
			}
			col := pal.accentBlue
			switch sym.kind {
			case "T", "C":
				col = pal.accentAmber
			case "H":
				col = pal.accentTeal
			}
			out = append(out, quickOpenItem{
				title:  sym.name,
				sub:    filepath.Base(cur.path),
				badge:  fmt.Sprintf("%s · L%d", sym.kind, sym.line),
				dotCol: col,
				line:   sym.line,
				col:    1,
			})
		}
		if len(out) == 0 {
			return nil, T("当前文件中没有匹配的符号", "No matching symbols in current file")
		}
		return out, ""
	}

	// 模式 3：默认模糊打开工作区文件（已打开标签页优先）
	openSet := map[string]bool{}
	for _, t := range a.editorPane.tabs {
		openSet[t.path] = true
	}
	var openItems, otherItems []quickOpenItem
	for i := range a.wsAll {
		f := &a.wsAll[i]
		p := pathOf(*f)
		if q != "" && !filetree.FuzzyMatch(p, q) {
			continue
		}
		dir := filepath.Dir(p)
		if dir == "." {
			dir = ""
		}
		it := quickOpenItem{
			title:  filepath.Base(p),
			sub:    dir,
			dotCol: editorFileColor(p, pal),
			file:   f,
			isOpen: openSet[p],
		}
		if it.isOpen {
			it.badge = T("已打开", "Open")
			openItems = append(openItems, it)
		} else {
			otherItems = append(otherItems, it)
		}
		if len(openItems)+len(otherItems) >= 80 {
			break
		}
	}
	items := append(openItems, otherItems...)
	if len(items) == 0 {
		return nil, T("没有匹配的工作区文件", "No matching workspace files")
	}
	return items, ""
}

func (a *app) runQuickOpenItem(it quickOpenItem) {
	a.closeQuickOpen()
	if it.file != nil {
		a.setSection(sectionEditor)
		a.openEditorTab(*it.file)
		return
	}
	if it.line > 0 {
		if cur := a.activeEditorTab(); cur != nil && cur.code != nil {
			pos := editor.Pos{Line: it.line - 1}
			if it.col > 1 {
				pos.Col = byteAtRune(cur.buffer.Line(pos.Line), it.col-1)
			}
			cur.code.GoTo(pos)
		}
	}
}

func (a *app) quickOpenDialog(c *ui.Context, pal palette) {
	if !a.quickOpen.on {
		return
	}
	items, emptyMsg := a.quickOpenItems(pal)
	if a.quickOpen.query != a.quickOpen.lastQuery {
		a.quickOpen.lastQuery = a.quickOpen.query
		a.quickOpen.sel = 0
		a.quickOpen.scrollSel = true
	}
	a.quickOpen.sel = clampSel(a.quickOpen.sel, len(items))
	_, winH := c.Size()

	open := true
	ui.DialogBase(c, &open, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.22))
		panel.Width(540).Padding(0).Radius(radiusXL).Clip()
		glassModalSurface(panel, pal).Children(func() {
			var in ui.Element
			ui.Column(c).Padding(10, 12, 8, 12).Gap(6).Shrink(0).
				BorderWidth(0, 0, 1, 0).BorderColor(pal.hairline).Children(func() {
				in = ui.TextInput(c, &a.quickOpen.query).
					Placeholder(T("输入文件名快开，或 :行号 跳转，或 @符号 查找…", "Type filename, :line, or @symbol…")).
					Focus()
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, Tf("文件 %s", "Files %s", K("⌘P"))).FontSize(uiFontSize(rowChipText)).TextColor(pal.inkTertiary)
					ui.Text(c, Tf("跳行 :120 (%s)", "Line :120 (%s)", K("⌃G"))).FontSize(uiFontSize(rowChipText)).TextColor(pal.inkTertiary)
					ui.Text(c, Tf("符号 @fn (%s)", "Symbol @fn (%s)", K("⌘⇧O"))).FontSize(uiFontSize(rowChipText)).TextColor(pal.inkTertiary)
				})
			})

			switch {
			case in.Shortcut(0, ui.KeyDown):
				a.quickOpen.sel = min(a.quickOpen.sel+1, max(0, len(items)-1))
				a.quickOpen.scrollSel = true
			case in.Shortcut(0, ui.KeyUp):
				a.quickOpen.sel = max(a.quickOpen.sel-1, 0)
				a.quickOpen.scrollSel = true
			}
			if in.Submitted() && len(items) > 0 && a.quickOpen.sel >= 0 && a.quickOpen.sel < len(items) {
				a.runQuickOpenItem(items[a.quickOpen.sel])
				return
			}

			ui.Scroll(c).Key("quick-open-list").
				Height(paletteListH(len(items), winH)).Shrink(0).Children(func() {
				ui.Column(c).Padding(palettePad).Gap(paletteGap).Children(func() {
					if len(items) == 0 {
						ui.Text(c, emptyMsg).FontSize(uiFontSize(textBodySM)).TextColor(pal.inkSubtle).Padding(8)
						return
					}
					for i, it := range items {
						sel := i == a.quickOpen.sel
						bg, fg := ui.Transparent, pal.inkMuted
						if sel {
							bg, fg = pal.selection, pal.ink
						}
						row := ui.Row(c).Height(paletteRowH).Shrink(0).Padding(0, 10).Radius(radiusSM).Gap(8).
							AlignItems(ui.Center).Background(bg).Cursor(ui.CursorPointer)
						if row.Hovered() && !sel {
							row.Background(pal.rowHover)
						}
						fadeColors(row)
						row.Children(func() {
							ui.Box(c).Size(6, 6).Shrink(0).Radius(radiusPill).Background(it.dotCol)
							titleEl := ui.Text(c, it.title).FontSize(uiFontSize(textButton)).SingleLine().TextColor(fg)
							if sel {
								titleEl.FontWeight(weightMedium)
							}
							if it.sub != "" {
								ui.Text(c, it.sub).Font("monospace").FontSize(uiFontSize(textCaption)).
									SingleLine().Grow(1).MinWidth(0).TextColor(pal.inkTertiary)
							} else {
								ui.Spacer(c)
							}
							if it.badge != "" {
								ui.Text(c, it.badge).Font("monospace").FontSize(uiFontSize(rowChipText)).
									TextColor(pal.inkSubtle).Shrink(0)
							}
						})
						if row.Clicked() {
							a.runQuickOpenItem(it)
							return
						}
						if sel && a.quickOpen.scrollSel {
							row.ScrollIntoView()
						}
					}
				})
			})
			a.quickOpen.scrollSel = false
		})
	})
	if !open {
		a.closeQuickOpen()
	}
}

// —— 2. 文件内查找与替换浮条 (⌘F / ⌘⌥F) ——

func (a *app) openEditorFind(withReplace bool) {
	a.editorFind.on = true
	a.editorFind.replaceOpen = withReplace
	a.editorFind.focusInput = true
	// 若当前有单行选区，自动带入查找框（VS Code / Zed 惯例）
	if cur := a.activeEditorTab(); cur != nil && cur.code != nil && cur.buffer != nil {
		sel := cur.code.Selection()
		st, ed := sel.Start(), sel.End()
		if ed > st && ed-st <= 120 {
			chunk := cur.buffer.Slice(st, ed)
			if !strings.ContainsAny(chunk, "\r\n") {
				a.editorFind.query = chunk
			}
		}
	}
}

func (a *app) closeEditorFind() {
	f := &a.editorFind
	f.on, f.focusInput = false, false
	f.lastBuffer = nil
}

const editorFindLimit = 2000

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || r == '_'
}

// 转小写可能改变 UTF-8 字节长度，按字符数映射回原文，不能直接复用偏移。
func originalMatch(text, lower string, start, end int) editorFindMatch {
	a := byteAtRune(text, utf8.RuneCountInString(lower[:start]))
	b := a + byteAtRune(text[a:], utf8.RuneCountInString(lower[start:end]))
	return editorFindMatch{start: a, end: b}
}

func (f *editorFindState) findMatches(text string) iter.Seq[editorFindMatch] {
	return func(yield func(editorFindMatch) bool) {
		if f.query == "" {
			return
		}
		haystack, needle := text, f.query
		if !f.matchCase {
			haystack, needle = strings.ToLower(text), strings.ToLower(f.query)
		}
		remap := haystack != text
		for off, raw := 0, 0; ; {
			i := strings.Index(haystack[off:], needle)
			if i < 0 {
				return
			}
			m := editorFindMatch{start: off + i, end: off + i + len(needle)}
			if remap {
				part := originalMatch(text[raw:], haystack[off:], i, i+len(needle))
				m.start, m.end = raw+part.start, raw+part.end
			}
			off, raw = off+i+len(needle), m.end
			if f.wholeWord {
				before, _ := utf8.DecodeLastRuneInString(text[:m.start])
				after, _ := utf8.DecodeRuneInString(text[m.end:])
				if isWordRune(before) || isWordRune(after) {
					continue
				}
			}
			if !yield(m) {
				return
			}
		}
	}
}

func (a *app) syncEditorFindMatches(s *editorTabState) {
	f := &a.editorFind
	if s == nil || s.buffer == nil {
		f.matches, f.lastBuffer, f.cur, f.truncated = nil, nil, -1, false
		return
	}
	version := s.buffer.Version()
	if f.lastBuffer != s.buffer || f.lastVersion != version || f.lastQuery != f.query ||
		f.lastCase != f.matchCase || f.lastWord != f.wholeWord {
		f.lastBuffer, f.lastVersion = s.buffer, version
		f.lastQuery, f.lastCase, f.lastWord = f.query, f.matchCase, f.wholeWord
		f.matches, f.truncated = f.matches[:0], false
		if f.query != "" {
			for m := range f.findMatches(s.buffer.String()) {
				if len(f.matches) == editorFindLimit {
					f.truncated = true
					break
				}
				f.matches = append(f.matches, m)
			}
		}
	}
	f.cur = -1
	if len(f.matches) == 0 || s.code == nil {
		return
	}
	sel := s.code.Selection()
	if sel.Start() != sel.End() {
		i := f.matchAtOrAfter(sel.Start())
		if i < len(f.matches) && f.matches[i].start == sel.Start() && f.matches[i].end == sel.End() {
			f.cur = i
		}
	}
}

func (f *editorFindState) matchAtOrAfter(offset int) int {
	return sort.Search(len(f.matches), func(i int) bool { return f.matches[i].start >= offset })
}

func (a *app) jumpEditorFind(s *editorTabState, delta int) {
	a.syncEditorFindMatches(s)
	f := &a.editorFind
	if s == nil || s.code == nil || len(f.matches) == 0 {
		return
	}
	if f.cur < 0 && delta < 0 {
		f.cur = 0
	}
	n := len(f.matches)
	f.cur = (f.cur + delta + n) % n
	m := f.matches[f.cur]
	s.code.Select(m.start, m.end)
}

func (a *app) replaceCurrentFindMatch(s *editorTabState) {
	a.syncEditorFindMatches(s)
	f := &a.editorFind
	if s == nil || s.buffer == nil || s.code == nil || len(f.matches) == 0 {
		return
	}
	m := f.matches[max(f.cur, 0)]
	s.buffer.Edit(editor.Edit{Start: m.start, End: m.end, Text: f.replace})
	a.syncEditorFindMatches(s)
	if len(f.matches) == 0 {
		return
	}
	f.cur = f.matchAtOrAfter(m.start+len(f.replace)) % len(f.matches)
	next := f.matches[f.cur]
	s.code.Select(next.start, next.end)
}

func (a *app) replaceAllFindMatches(s *editorTabState) {
	a.syncEditorFindMatches(s)
	f := &a.editorFind
	if len(f.matches) == 0 {
		return
	}
	count := len(f.matches)
	if !f.truncated {
		edits := make([]editor.Edit, count)
		for i, m := range f.matches {
			edits[i] = editor.Edit{Start: m.start, End: m.end, Text: f.replace}
		}
		s.buffer.Edit(edits...)
	} else {
		// 大量命中时按原文一次构建结果，不为每个匹配保留编辑记录。
		text := s.buffer.String()
		var b strings.Builder
		b.Grow(len(text))
		last := 0
		count = 0
		for m := range f.findMatches(text) {
			b.WriteString(text[last:m.start])
			b.WriteString(f.replace)
			last = m.end
			count++
		}
		b.WriteString(text[last:])
		s.buffer.Set(b.String())
	}
	a.syncEditorFindMatches(s)
	a.opNote = Tf("已替换 %d 处匹配", "Replaced %d matches", count)
}

func (a *app) editorFindBar(c *ui.Context, pal palette, s *editorTabState) {
	if !a.editorFind.on || s == nil || s.buffer == nil {
		return
	}
	f := &a.editorFind

	ui.Column(c).Shrink(0).FillWidth().Padding(6, 12).Gap(6).
		Background(pal.chip).BorderWidth(0, 0, 1, 0).BorderColor(pal.hairline).Children(func() {
		// 查找行
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			toggleIcon := iconChevronRight
			if f.replaceOpen {
				toggleIcon = iconChevronDown
			}
			repToggle := ui.ButtonBase(c).Size(22, 22).Radius(radiusXS).Center().Shrink(0).
				Cursor(ui.CursorPointer).Label(T("展开替换", "Toggle Replace")).
				Tooltip(T("展开或收起替换栏", "Toggle Replace bar"))
			if repToggle.Hovered() {
				repToggle.Background(pal.rowHover)
			}
			fadeColors(repToggle)
			repToggle.Children(func() { drawIcon(c, toggleIcon, 11, pal.inkSubtle) })
			if repToggle.Clicked() {
				f.replaceOpen = !f.replaceOpen
			}

			var in ui.Element
			ui.Row(c).Height(26).Width(240).Shrink(0).AlignItems(ui.Center).
				Gap(6).Padding(0, 8).Radius(radiusSM).Background(pal.chip).
				Border(1, pal.hairlineStrong).Children(func() {
				drawIcon(c, iconSearch, 12, pal.inkSubtle)
				in = ui.TextInputBase(c, &f.query).Grow(1).MinWidth(0).
					Placeholder(T("在当前文件中查找…", "Find in file…")).
					Label(T("查找内容", "Find"))
				if f.focusInput {
					in.Focus().SetTextSelection(0, utf8.RuneCountInString(f.query))
					f.focusInput = false
				}
			})
			if in.Submitted() {
				if c.Modifiers()&ui.Shift != 0 {
					a.jumpEditorFind(s, -1)
				} else {
					a.jumpEditorFind(s, 1)
				}
			}
			if in.Shortcut(0, ui.KeyEscape) {
				a.closeEditorFind()
				return
			}

			// 区分大小写 Aa & 全词匹配 W
			a.findOptionChip(c, pal, "Aa", T("区分大小写", "Match Case"), &f.matchCase)
			a.findOptionChip(c, pal, "W", T("全词匹配", "Match Whole Word"), &f.wholeWord)

			a.syncEditorFindMatches(s)
			countLabel := T("无结果", "No results")
			if f.query == "" {
				countLabel = ""
			} else if len(f.matches) > 0 {
				total := strconv.Itoa(len(f.matches))
				if f.truncated {
					total += "+"
				}
				if f.cur < 0 {
					countLabel = Tf("共 %s 处", "Matches: %s", total)
				} else {
					countLabel = fmt.Sprintf("%d / %s", f.cur+1, total)
				}
			}
			if countLabel != "" {
				col := pal.inkSubtle
				if len(f.matches) == 0 && f.query != "" {
					col = pal.delBar
				}
				ui.Text(c, countLabel).Font("monospace").FontFeatures("tnum").
					FontSize(uiFontSize(textCaption)).TextColor(col).MinWidth(52)
			}

			prevBtn := ui.ButtonBase(c).Size(24, 24).Radius(radiusXS).Center().Shrink(0).
				Cursor(ui.CursorPointer).Disabled(len(f.matches) == 0).
				Label(T("上一处", "Previous Match")).Tooltip(T("跳转到上一处匹配", "Previous Match"))
			if prevBtn.Hovered() {
				prevBtn.Background(pal.rowHover)
			}
			fadeColors(prevBtn)
			prevBtn.Children(func() { drawIcon(c, iconChevronUp, 12, pal.inkMuted) })
			if prevBtn.Clicked() {
				a.jumpEditorFind(s, -1)
			}

			nextBtn := ui.ButtonBase(c).Size(24, 24).Radius(radiusXS).Center().Shrink(0).
				Cursor(ui.CursorPointer).Disabled(len(f.matches) == 0).
				Label(T("下一处", "Next Match")).Tooltip(T("跳转到下一处匹配", "Next Match"))
			if nextBtn.Hovered() {
				nextBtn.Background(pal.rowHover)
			}
			fadeColors(nextBtn)
			nextBtn.Children(func() { drawIcon(c, iconChevronDown, 12, pal.inkMuted) })
			if nextBtn.Clicked() {
				a.jumpEditorFind(s, 1)
			}

			ui.Spacer(c)

			closeBtn := ui.ButtonBase(c).Size(22, 22).Radius(radiusXS).Center().Shrink(0).
				Cursor(ui.CursorPointer).Label(T("关闭查找", "Close Find")).Tooltip(T("关闭查找栏 (Esc)", "Close Find (Esc)"))
			if closeBtn.Hovered() {
				closeBtn.Background(pal.rowHover)
			}
			fadeColors(closeBtn)
			closeBtn.Children(func() { drawIcon(c, iconX, 11, pal.inkSubtle) })
			if closeBtn.Clicked() {
				a.closeEditorFind()
			}
		})

		// 替换行
		if f.replaceOpen {
			ui.Row(c).FillWidth().Gap(6).Padding(0, 0, 0, 28).AlignItems(ui.Center).Children(func() {
				var repIn ui.Element
				ui.Row(c).Height(26).Width(240).Shrink(0).AlignItems(ui.Center).
					Gap(6).Padding(0, 8).Radius(radiusSM).Background(pal.chip).
					Border(1, pal.hairlineStrong).Children(func() {
					repIn = ui.TextInputBase(c, &f.replace).Grow(1).MinWidth(0).
						Placeholder(T("替换为…", "Replace with…")).
						Label(T("替换内容", "Replace"))
				})
				if repIn.Submitted() {
					a.replaceCurrentFindMatch(s)
				}
				if repIn.Shortcut(0, ui.KeyEscape) {
					a.closeEditorFind()
					return
				}

				repOne := ui.ButtonBase(c).Height(24).Radius(radiusSM).Padding(0, 8).Center().Shrink(0).
					Cursor(ui.CursorPointer).Disabled(len(f.matches) == 0).
					Background(pal.chip).Border(1, pal.hairline).
					Label(T("替换", "Replace"))
				if repOne.Hovered() && len(f.matches) > 0 {
					repOne.Background(pal.rowHover)
				}
				fadeColors(repOne)
				repOne.Children(func() {
					ui.Text(c, T("替换", "Replace")).FontSize(uiFontSize(textCaption)).TextColor(pal.ink)
				})
				if repOne.Clicked() {
					a.replaceCurrentFindMatch(s)
				}

				repAll := ui.ButtonBase(c).Height(24).Radius(radiusSM).Padding(0, 8).Center().Shrink(0).
					Cursor(ui.CursorPointer).Disabled(len(f.matches) == 0).
					Background(pal.chip).Border(1, pal.hairline).
					Label(T("全部替换", "Replace All"))
				if repAll.Hovered() && len(f.matches) > 0 {
					repAll.Background(pal.rowHover)
				}
				fadeColors(repAll)
				repAll.Children(func() {
					ui.Text(c, T("全部替换", "Replace All")).FontSize(uiFontSize(textCaption)).TextColor(pal.ink)
				})
				if repAll.Clicked() {
					a.replaceAllFindMatches(s)
				}
			})
		}
	})
}

func (a *app) findOptionChip(c *ui.Context, pal palette, text, tip string, flag *bool) {
	btn := ui.ButtonBase(c).Height(22).MinWidth(24).Padding(0, 5).Radius(radiusXS).Center().Shrink(0).
		Cursor(ui.CursorPointer).Label(tip).Tooltip(tip)
	bg, fg, bd := ui.Transparent, pal.inkSubtle, pal.hairline
	if *flag {
		bg, fg, bd = pal.selection, pal.accent, pal.accent.Alpha(0.5)
	} else if btn.Hovered() {
		bg = pal.rowHover
	}
	btn.Background(bg).Border(1, bd)
	fadeColors(btn)
	btn.Children(func() {
		ui.Text(c, text).Font("monospace").FontSize(uiFontSize(textCaption)).FontWeight(weightSemibold).TextColor(fg)
	})
	if btn.Clicked() {
		*flag = !*flag
	}
}

// —— 3. 工作区文件管理（新建文件 / 新建文件夹 / 重命名 / 删除）——

func (a *app) openWsNewFileDialog(dirPrefix string) {
	if !a.repoReady() {
		return
	}
	initial := ""
	if dirPrefix != "" {
		initial = strings.TrimSuffix(filepath.ToSlash(dirPrefix), "/") + "/"
	}
	a.wsFileDlg = wsFileDialogState{on: true, kind: wsDlgNewFile, input: initial}
}

func (a *app) openWsNewFolderDialog(dirPrefix string) {
	if !a.repoReady() {
		return
	}
	initial := ""
	if dirPrefix != "" {
		initial = strings.TrimSuffix(filepath.ToSlash(dirPrefix), "/") + "/"
	}
	a.wsFileDlg = wsFileDialogState{on: true, kind: wsDlgNewFolder, input: initial}
}

func (a *app) openWsRenameDialog(oldPath string) {
	if !a.repoReady() || oldPath == "" {
		return
	}
	a.wsFileDlg = wsFileDialogState{on: true, kind: wsDlgRename, oldPath: oldPath, input: oldPath}
}

func (a *app) submitWsFileDialog() {
	d := &a.wsFileDlg
	rel := strings.TrimSpace(d.input)
	rel = strings.TrimPrefix(filepath.ToSlash(rel), "/")
	if rel == "" || rel == "." || strings.Contains(rel, "..") {
		d.errMsg = T("请输入合法的仓库相对路径", "Enter a valid relative path inside the repository")
		return
	}
	abs := filepath.Join(a.repoPath, filepath.FromSlash(rel))
	switch d.kind {
	case wsDlgNewFile:
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			d.errMsg = err.Error()
			return
		}
		if _, err := os.Stat(abs); err == nil {
			d.errMsg = T("该文件已存在", "File already exists")
			return
		}
		if err := os.WriteFile(abs, nil, 0o644); err != nil {
			d.errMsg = err.Error()
			return
		}
		a.wsFileDlg = wsFileDialogState{}
		a.opNote = Tf("已创建 %s", "Created %s", rel)
		a.reload()
		a.setSection(sectionEditor)
		var nf gitrepo.File
		nf.NewPath = rel
		a.openEditorTab(nf)

	case wsDlgNewFolder:
		if err := os.MkdirAll(abs, 0o755); err != nil {
			d.errMsg = err.Error()
			return
		}
		a.wsFileDlg = wsFileDialogState{}
		a.opNote = Tf("已创建文件夹 %s", "Created folder %s", rel)
		a.reload()

	case wsDlgRename:
		oldAbs := filepath.Join(a.repoPath, filepath.FromSlash(d.oldPath))
		if rel == d.oldPath {
			a.wsFileDlg = wsFileDialogState{}
			return
		}
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			d.errMsg = err.Error()
			return
		}
		if err := os.Rename(oldAbs, abs); err != nil {
			d.errMsg = err.Error()
			return
		}
		// 同步已打开标签页的路径
		for _, tab := range a.editorPane.tabs {
			if tab.path == d.oldPath {
				tab.path = rel
				if tab.buffer != nil {
					tab.buffer.SetLanguage(editor.LanguageFor(rel))
				}
			}
		}
		a.wsFileDlg = wsFileDialogState{}
		a.opNote = Tf("已重命名为 %s", "Renamed to %s", rel)
		a.reload()
	}
}

func (a *app) confirmDeleteWorkspaceFile(rel string) {
	if !a.repoReady() || rel == "" {
		return
	}
	a.askConfirm(confirmState{
		title: T("删除文件？", "Delete File?"),
		body:  Tf("确定从工作区永久删除 %s？未提交的本地内容无法恢复。", "Permanently delete %s from disk?", rel),
		yes:   T("删除", "Delete"),
		onYes: func() {
			abs := filepath.Join(a.repoPath, filepath.FromSlash(rel))
			if err := os.Remove(abs); err != nil {
				a.opNote = err.Error()
				return
			}
			if idx := a.editorTabIndex(rel); idx >= 0 {
				a.closeEditorTabNow(idx)
			}
			a.opNote = Tf("已删除 %s", "Deleted %s", rel)
			a.reload()
		},
	})
}

func (a *app) wsFileDialog(c *ui.Context, pal palette) {
	if !a.wsFileDlg.on {
		return
	}
	d := &a.wsFileDlg
	title := T("新建文件", "New File")
	placeholder := T("例如 internal/foo/bar.go", "e.g. internal/foo/bar.go")
	actionLabel := T("创建", "Create")
	switch d.kind {
	case wsDlgNewFolder:
		title = T("新建文件夹", "New Folder")
		placeholder = T("例如 internal/utils", "e.g. internal/utils")
	case wsDlgRename:
		title = T("重命名文件", "Rename File")
		placeholder = d.oldPath
		actionLabel = T("重命名", "Rename")
	}

	open := true
	ui.DialogBase(c, &open, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.24))
		panel.Width(440).Padding(18).Gap(12).Radius(radiusXL).Clip()
		glassModalSurface(panel, pal).Children(func() {
			ui.Text(c, title).FontSize(uiFontSize(textHeadline)).FontWeight(weightSemibold).TextColor(pal.ink)
			in := ui.TextInput(c, &d.input).Placeholder(placeholder).Focus()
			if in.Submitted() {
				a.submitWsFileDialog()
			}
			if d.errMsg != "" {
				ui.Text(c, d.errMsg).FontSize(uiFontSize(textCaption)).TextColor(pal.delBar)
			}
			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
				if secondaryAction(c, pal, T("取消", "Cancel"), "", false).Clicked() {
					a.wsFileDlg = wsFileDialogState{}
				}
				if primaryAction(c, pal, actionLabel, "", false).Clicked() {
					a.submitWsFileDialog()
				}
			})
		})
	})
	if !open {
		a.wsFileDlg = wsFileDialogState{}
	}
}

// —— 4. 批量保存、标签页批量关闭、重载/还原与左右分栏编辑 ——

func (a *app) dirtyEditorTabsCount() int {
	n := 0
	for _, t := range a.editorPane.tabs {
		if t.buffer != nil && t.buffer.Modified() {
			n++
		}
	}
	return n
}

func (a *app) saveAllEditorTabs() {
	if !a.repoReady() || a.op != gitrepo.OpNone {
		return
	}
	type item struct {
		path string
		text string
		buf  *editor.Buffer
	}
	var batch []item
	for _, t := range a.editorPane.tabs {
		if t.buffer != nil && t.buffer.Modified() && t.err == "" {
			batch = append(batch, item{path: t.path, text: t.buffer.String(), buf: t.buffer})
		}
	}
	if len(batch) == 0 {
		return
	}
	dir := a.repoPath
	a.startOp(gitrepo.OpWrite, Tf("正在保存 %d 个文件", "Saving %d files", len(batch)),
		func(_ context.Context, repo *gitrepo.Repo) (string, error) {
			for _, it := range batch {
				if err := repo.WriteContents(it.path, []byte(it.text)); err != nil {
					return "", err
				}
			}
			return Tf("已保存全部 %d 个文件", "Saved all %d files", len(batch)), nil
		}, func(ok bool) {
			if ok {
				for _, it := range batch {
					it.buf.MarkSaved()
				}
			}
			if a.repoPath == dir {
				a.reloadAfterOp()
			}
		})
}

func (a *app) reloadEditorTabFromDisk(t *editorTabState) {
	if t == nil {
		return
	}
	var f gitrepo.File
	if existing := wsFileByPath(a.wsAll, t.path); existing != nil {
		f = *existing
	} else {
		f.NewPath = t.path
	}
	a.loadEditorTab(t, f)
}

func (a *app) revertEditorTab(t *editorTabState) {
	if t == nil || t.buffer == nil || !t.buffer.Modified() {
		return
	}
	a.askConfirm(confirmState{
		title: T("还原未保存的改动？", "Revert Unsaved Changes?"),
		body:  Tf("确定丢弃 %s 中未保存的编辑并重新从磁盘读取？", "Discard unsaved edits in %s and reload from disk?", t.path),
		yes:   T("还原", "Revert"),
		onYes: func() {
			a.reloadEditorTabFromDisk(t)
		},
	})
}

func (a *app) closeOtherEditorTabs(keepIdx int) {
	if keepIdx < 0 || keepIdx >= len(a.editorPane.tabs) {
		return
	}
	keep := a.editorPane.tabs[keepIdx]
	for i := len(a.editorPane.tabs) - 1; i >= 0; i-- {
		if a.editorPane.tabs[i] == keep {
			continue
		}
		a.closeEditorTab(i)
	}
}

func (a *app) closeEditorTabsToRight(idx int) {
	for i := len(a.editorPane.tabs) - 1; i > idx; i-- {
		a.closeEditorTab(i)
	}
}

func (a *app) closeAllEditorTabs() {
	for i := len(a.editorPane.tabs) - 1; i >= 0; i-- {
		a.closeEditorTab(i)
	}
}

func (a *app) toggleEditorSplit() {
	if a.editorPane.splitOn {
		a.editorPane.splitOn = false
		return
	}
	if len(a.editorPane.tabs) < 2 {
		a.opNote = T("至少打开 2 个文件标签页才能左右分栏对比编辑", "Open at least 2 file tabs to use split editor")
		return
	}
	a.editorPane.splitOn = true
	if a.editorPane.splitIdx < 0 || a.editorPane.splitIdx >= len(a.editorPane.tabs) || a.editorPane.splitIdx == a.editorPane.active {
		if a.editorPane.active > 0 {
			a.editorPane.splitIdx = a.editorPane.active - 1
		} else {
			a.editorPane.splitIdx = 1
		}
	}
}

func (a *app) openInEditorSplit(idx int) {
	if idx < 0 || idx >= len(a.editorPane.tabs) {
		return
	}
	a.editorPane.splitOn = true
	a.editorPane.splitIdx = idx
}

func (a *app) secondaryEditorTab() *editorTabState {
	s := &a.editorPane
	if !s.splitOn || len(s.tabs) < 2 {
		return nil
	}
	if s.splitIdx < 0 || s.splitIdx >= len(s.tabs) {
		s.splitOn = false
		return nil
	}
	return s.tabs[s.splitIdx]
}

// editorSplitRatio 返回分栏编辑的主栏宽度占比（0.25..0.75，默认 0.50）。
func (a *app) editorSplitRatio() float32 {
	r := a.editorPane.splitRatio
	if r <= 0 {
		return 0.5
	}
	return clamp(r, 0.25, 0.75)
}

// editorSplitDivider 画分栏编辑中间可拖拽分隔条（支持双击复位 50/50）。
func (a *app) editorSplitDivider(c *ui.Context, pal palette) {
	grip := float32(6)
	ui.Box(c).Width(1).Shrink(0).FillHeight().Children(func() {
		handle := ui.Box(c).Absolute().
			Top(0).Bottom(0).Left(-(grip - 1) / 2).Width(grip).
			Cursor(ui.CursorResizeEW).Role(ui.RoleNone)
		if handle.DoubleClicked() {
			a.editorPane.splitRatio = 0.5
		}
		if dx, _, held := handle.Dragged(); held && dx != 0 {
			avail := a.mainAvailW(c)
			if a.editorOutlineOn {
				avail -= 204
			}
			if avail < 320 {
				avail = 800
			}
			a.editorPane.splitRatio = clamp(a.editorSplitRatio()+dx/avail, 0.25, 0.75)
			a.editorPane.splitDragging = true
		} else if a.editorPane.splitDragging && !held {
			a.editorPane.splitDragging = false
		}
		handle.Draw(func(p *ui.Painter, r ui.Rect) {
			col := pal.hairline
			if handle.Hovered() || handle.Pressed() || a.editorPane.splitDragging {
				col = pal.accent.Alpha(0.75)
			}
			p.Fill(ui.Rect{X: r.X + (grip-1)/2, Y: r.Y, W: 1, H: r.H}, col, 0)
		})
	})
}

// editorSplitSecondaryView 画分栏模式下右侧副编辑窗格。
func (a *app) editorSplitSecondaryView(c *ui.Context, pal palette, th *editor.Theme, font ui.Font, grow float32) {
	sec := a.secondaryEditorTab()
	if sec == nil {
		return
	}
	ui.Column(c).Grow(grow).MinWidth(0).FillHeight().Children(func() {
		// 26px 副窗格标题头：文件色标 + 路径 + 关闭分栏
		ui.Row(c).Height(26).Shrink(0).FillWidth().Padding(0, 10).Gap(6).AlignItems(ui.Center).
			Background(pal.chip).BorderWidth(0, 0, 1, 0).BorderColor(pal.hairline).Children(func() {
			ui.Box(c).Size(6, 6).Shrink(0).Radius(radiusPill).Background(editorFileColor(sec.path, pal))
			ui.Text(c, sec.path).Font("monospace").FontSize(uiFontSize(textCaption)).
				SingleLine().Grow(1).MinWidth(0).TextColor(pal.inkMuted)
			if sec.buffer != nil && sec.buffer.Modified() {
				ui.Box(c).Size(6, 6).Shrink(0).Radius(radiusPill).Background(pal.accentAmber)
			}
			closeSplit := ui.ButtonBase(c).Size(18, 18).Shrink(0).Radius(radiusXS).Center().
				Cursor(ui.CursorPointer).Label(T("关闭分栏", "Close Split")).Tooltip(T("关闭右侧分栏", "Close split pane"))
			if closeSplit.Hovered() {
				closeSplit.Background(pal.rowHover)
			}
			fadeColors(closeSplit)
			closeSplit.Children(func() { drawIcon(c, iconX, 10, pal.inkSubtle) })
			if closeSplit.Clicked() {
				a.editorPane.splitOn = false
			}
		})

		if sec.code != nil {
			sec.code.Theme = th
			sec.code.Font = font
			sec.code.SoftWrap = a.wrapCode
			ui.Box(c).Grow(1).MinWidth(0).FillHeight().Children(func() {
				editor.View(c, sec.code).Fill()
			})
		} else if sec.img != nil {
			imagePanel(c, pal, "", imageSide{bitmap: sec.img, meta: sec.imgMeta})
		} else {
			ui.Column(c).Grow(1).Center().Children(func() {
				ui.Text(c, T("正在读取文件…", "Loading…")).FontSize(uiFontSize(textCaption)).TextColor(pal.inkSubtle)
			})
		}
	})
}

// —— 5. 保存时自动格式化（Format on Save）——

// formatCodeForPath 按文件扩展名调用本机轻量格式化器整理代码；工具缺失或出错时静默跳过。
func formatCodeForPath(path, text string) (string, bool) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".json":
		var out bytes.Buffer
		if err := json.Indent(&out, []byte(text), "", "  "); err == nil {
			res := out.String()
			if !strings.HasSuffix(res, "\n") {
				res += "\n"
			}
			return res, res != text
		}
		return text, false
	case ".go":
		return runStdinFormatter("gofmt", nil, text)
	case ".rs":
		return runStdinFormatter("rustfmt", []string{"--edition", "2021"}, text)
	case ".py":
		return runStdinFormatter("ruff", []string{"format", "--stdin-filename", path, "-"}, text)
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".css", ".scss", ".html", ".md", ".yaml", ".yml":
		return runStdinFormatter("prettier", []string{"--stdin-filepath", path}, text)
	}
	return text, false
}

func runStdinFormatter(bin string, args []string, text string) (string, bool) {
	exe, err := exec.LookPath(bin)
	if err != nil {
		return text, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Stdin = strings.NewReader(text)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return text, false
	}
	res := stdout.String()
	if res == "" || res == text {
		return text, false
	}
	return res, true
}

// —— 6. 编辑器标签页持久化与外部磁盘改动静默同步 ——

// persistEditorTabs 把当前仓库在编辑器中打开的文件路径记入 store，重启后自动恢复。
func (a *app) persistEditorTabs() {
	if a.repoPath == "" || a.store == nil {
		return
	}
	paths := make([]string, 0, len(a.editorPane.tabs))
	for _, t := range a.editorPane.tabs {
		if t.path != "" {
			paths = append(paths, t.path)
		}
	}
	a.store.SetEditorTabs(a.repoPath, paths)
	a.persist()
}

// restoreEditorTabsIfNeeded 尝试从上次会话恢复当前仓库打开的编辑器标签页。
func (a *app) restoreEditorTabsIfNeeded() bool {
	if a.repoPath == "" || a.store == nil || len(a.editorPane.tabs) > 0 {
		return false
	}
	saved := a.store.State().EditorTabs[a.repoPath]
	if len(saved) == 0 {
		return false
	}
	restored := false
	for _, rel := range saved {
		if rel == "" {
			continue
		}
		abs := filepath.Join(a.repoPath, filepath.FromSlash(rel))
		info, err := os.Stat(abs)
		if err != nil || info.IsDir() {
			continue
		}
		var f gitrepo.File
		if existing := wsFileByPath(a.wsAll, rel); existing != nil {
			f = *existing
		} else {
			f.NewPath = rel
		}
		t := &editorTabState{path: rel, section: f.Section, loading: true}
		a.editorPane.tabs = append(a.editorPane.tabs, t)
		a.loadEditorTab(t, f)
		restored = true
	}
	if restored {
		a.activateEditorTab(0)
	}
	return restored
}

// syncCleanEditorTabsFromDisk 在仓库自动刷新时，检查所有「未修改」的已打开编辑器标签页，
// 若磁盘内容被外部终端或 AI CLI 改写，则静默重载，绝不覆盖用户未保存的编辑。
func (a *app) syncCleanEditorTabsFromDisk() {
	if a.repoPath == "" || len(a.editorPane.tabs) == 0 {
		return
	}
	root := a.repoPath
	for _, tab := range a.editorPane.tabs {
		if tab == nil || tab.loading || tab.dead || tab.buffer == nil || tab.buffer.Modified() {
			continue
		}
		t := tab
		curText := t.buffer.String()
		path := t.path
		a.run(func() {
			abs := filepath.Join(root, filepath.FromSlash(path))
			data, err := os.ReadFile(abs)
			if err != nil || looksBinary(data) {
				return
			}
			diskText := string(data)
			if diskText == curText {
				return
			}
			a.dispatch(func() {
				if t.dead || t.buffer == nil || t.buffer.Modified() {
					return
				}
				t.buffer.Set(diskText)
				t.buffer.MarkSaved()
			})
		})
	}
}
