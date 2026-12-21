// 「AI 生成」右边那颗 ⌘I 快捷键提示看不清（用户原话：变更预检右侧的快捷键
// 还是看不清）。
//
// 它是全界面最小的一段文字：11px，坐在一颗 4px 圆角的洗色小片子上。DESIGN.md
// §2.3 把最暗的那一档墨（inkTertiary）派给了「快捷键提示文本」，而那一档是
// 给禁用态和占位符留的 —— 它落在 kbd 洗色上只有 2.72:1（深）/ 2.40:1（浅），
// 低于 11px 正文需要的 4.5:1。换成 inkMuted 后是 6.73 / 4.83。
//
// 量法：WCAG 对比度定义在两种实色之间，所以字的颜色取 token、芯片底色取
// 渲染出来的像素（洗色混合后的真实颜色），像素再兼做「这段字确实画出来了」
// 的守卫。不要从 11px 小字的渲染像素里反推字色：亚像素抗锯齿会把中性墨色
// 劈成彩色边缘，取到的众数只是某一条边，和真实字色无关。

package main

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

// rgbpx 是一个 8bit 的 RGB 像素。测试里量的是渲染出来的东西，给它一个名字，
// 免得每个函数签名都拖一长串匿名结构体。
type rgbpx struct{ r, g, b uint32 }

const (
	// inkGate 是「这个像素算不算墨」的门槛：和底子差过这么多个色阶才算字。
	// 24 是抗锯齿和这一档洗色够不到、笔画核心一定过得了的一档 —— 按钮底和
	// 芯片底之间只差 4% 的一层洗色，不设这么高就会把「哪一片是芯片」也读成字。
	inkGate = 24
)

// kbdChipContrast 把「AI 生成」那颗按钮真的画出来，量 ⌘I 那段字的笔画核心
// 对它自己底子的 WCAG 对比度，以及够得上核心的像素数。
//
// 为什么从右往左找最后一段墨：那颗芯片是按钮里最靠右的东西（工具栏排布是
// 变更预检 → AI 生成 → 提交，芯片在 AI 生成内部的最右端）。不按坐标写死
// 位置 —— 字号、文案、语言一改它就漂了，按「最右一段够宽的墨」找则换语言
// 也成立。
func kbdChipContrast(t *testing.T, dark bool) (ratio float64, corePx int) {
	t.Helper()
	th := themeFor(dark, ui.Preferences{})
	pal := paletteFor(th, laneSet{})

	a := richApp(t)
	// 不暂存的话按钮是禁用态，芯片那一块根本不画。
	a.stageAll()
	settle(t, a)

	const w, h = 400, 26
	view := func(c *ui.Context) {
		ui.Box(c).Size(w, h).Shrink(0).Children(func() {
			a.aiCommitButton(c, th, pal)
		})
	}
	tt := ui.NewTester(view, w, h)
	tt.SetDark(dark)
	still(tt)
	tt.Frame()
	img := tt.Image()
	at := func(x, y int) rgbpx {
		r, g, b, _ := img.At(x, y).RGBA()
		return rgbpx{r >> 8, g >> 8, b >> 8}
	}

	// 按钮自己那道 1px 发丝边也是「墨」—— 不剃掉的话会把边框当成要找的字。
	// 内缩 3px：1px 边 + 2px 抗锯齿，够走到填充里去。
	const inset = 3
	ground := modalColorIn(inset, w-inset, inset, h-inset, at)
	ink := func(x, y int) bool { return delta(at(x, y), ground) > inkGate }

	col := make([]int, w)
	for x := inset; x < w-inset; x++ {
		for y := inset; y < h-inset; y++ {
			if ink(x, y) {
				col[x]++
			}
		}
	}
	// 一列有墨就连成段，中间空窗 <=3 列算同一段（字的笔画之间本来就有缝）。
	type span struct{ x0, x1 int }
	var spans []span
	for x := inset; x < w-inset; {
		if col[x] == 0 {
			x++
			continue
		}
		s := span{x, x}
		for x < w-inset {
			if col[x] > 0 {
				s.x1 = x
				x++
				continue
			}
			gap := 0
			for x+gap < w-inset && col[x+gap] == 0 {
				gap++
			}
			if gap <= 3 && x+gap < w-inset {
				x += gap
				continue
			}
			break
		}
		spans = append(spans, s)
	}
	// 最右一段、宽度够一个字号的 —— 就是 ⌘I。
	var chip span
	for _, s := range spans {
		if s.x1-s.x0+1 >= 4 {
			chip = s
		}
	}
	if chip.x1 <= chip.x0 {
		t.Fatalf("dark=%v: 按钮里找不到快捷键那段字 —— 按钮被禁用还是排版变了？", dark)
	}

	y0, y1 := h, 0
	for x := chip.x0; x <= chip.x1; x++ {
		for y := inset; y < h-inset; y++ {
			if ink(x, y) {
				y0 = min(y0, y)
				y1 = max(y1, y)
			}
		}
	}
	// 那段字自己的底子：这一小片里的模态色。
	chipBg := modalColorIn(chip.x0, chip.x1+1, y0, y1+1, at)
	if chipBg == ground {
		t.Logf("dark=%v: 芯片底和按钮底同色（%v）—— 洗色没生效，量到的还是按钮底", dark, chipBg)
	}

	// 11px 的小字在亚像素抗锯齿下落不到实心像素：中性墨色会被劈成琥珀/蓝
	// 的彩色边缘，从渲染像素里取「笔画核心」的众数只会量到某一条边。用纯红
	// 做仪器校验时量到的是 {204,30,38} / {255,0,58} 而不是 {255,0,0}，
	// 证明那条路走不通。WCAG 对比度本来定义在两种**实色**之间，所以字的
	// 颜色直接取 token，底子取渲染出来的芯片底色；像素只用来定位芯片、
	// 并确认那段字真的画出来了（corePx==0 说明按钮被禁用或排版变了）。
	inkColor := rgbpx{uint32(pal.inkMuted.R), uint32(pal.inkMuted.G), uint32(pal.inkMuted.B)}
	corePx = 0
	for x := chip.x0; x <= chip.x1; x++ {
		for y := y0; y <= y1; y++ {
			if delta(at(x, y), chipBg) >= inkGate {
				corePx++
			}
		}
	}
	return contrastRGB(inkColor, chipBg), corePx
}

// modalColorIn 取这一片里出现次数最多的颜色 —— 那就是底子。
func modalColorIn(x0, x1, y0, y1 int, at func(x, y int) rgbpx) rgbpx {
	counts := map[rgbpx]int{}
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			counts[at(x, y)]++
		}
	}
	var best rgbpx
	n := 0
	for c, k := range counts {
		if k > n {
			best, n = c, k
		}
	}
	return best
}

// delta 是两个像素在最大色道上的差。两个颜色都偏灰（这套灰阶就是灰的），
// 所以单看一个道就够了；取最大是为了不让某一道上的噪声把「是不是墨」判错。
func delta(a, b rgbpx) int {
	d := func(x, y uint32) int {
		if x > y {
			return int(x - y)
		}
		return int(y - x)
	}
	return max(d(a.r, b.r), max(d(a.g, b.g), d(a.b, b.b)))
}

// contrastRGB 是 WCAG 的对比度（1~21）。和 theme_test.go 的 contrastRatio 同一
// 套公式，只是入口是渲染出来的像素而不是 ui.Color。
func contrastRGB(a, b rgbpx) float64 {
	lum := func(p rgbpx) float64 {
		ch := func(v uint32) float64 {
			s := float64(v) / 255
			if s <= 0.03928 {
				return s / 12.92
			}
			return math.Pow((s+0.055)/1.055, 2.4)
		}
		return 0.2126*ch(p.r) + 0.7152*ch(p.g) + 0.0722*ch(p.b)
	}
	la, lb := lum(a), lum(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// TestKbdHintIsLegible 断言快捷键提示够得着 WCAG 给正文定的 4.5:1。
//
// 阈值不挑 3:1：3:1 是给「大字号文字」和「UI 组件的边界」定的，而这是 11px
// 的正文级小字，4.5:1 才是它的档。界面上其余正文都在 4.5:1 以上
// （theme_test.go 的 TestShellGroundKeepsDarkThemeDark 就按这条盯次要文字），
// 没道理唯独「告诉用户快捷键是什么」的那一小段是例外 —— 它恰恰是给「还不
// 知道这个快捷键的人」看的。同一角色的另一半在终端空态页上（tabs.go 的
// 「快捷键 ⌘⇧T」）走 t.TextMuted 直接画在卡片上，那一屏是够 4.5:1 的。
func TestKbdHintIsLegible(t *testing.T) {
	t.Parallel()
	for _, dark := range []bool{true, false} {
		ratio, core := kbdChipContrast(t, dark)
		if core == 0 {
			t.Errorf("dark=%v: 快捷键那段字一个实心像素都没有 —— 整段全是抗锯齿摊出来的灰。"+
				" 11px 的字落到这个地步，笔画从来没落成过一个像素。", dark)
			continue
		}
		if ratio < 4.5 {
			t.Errorf("dark=%v: 快捷键提示的对比度 %.2f:1，低于 4.5:1 —— 字糊在自己的底子上。"+
				" 这是全界面最小的一段字（11px），它最需要够得着。", dark, ratio)
		}
	}
}
