package main

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/CarlOpenLab/Gloss/internal/gitrepo"
)

// graphSeg 是拓扑图里的一段线：画在第几条泳道、用哪个色号。
//
// 色号不能由泳道号现算。一条线是会换泳道的：父提交那条已经有别的线在等
// 的时候，它会挪过去接着走（waitingLane）。按泳道号定色，主线走到那儿就
// 忽然换个颜色，往下看像另一条分支 —— 色号得跟着线走，所以存在这里。
type graphSeg struct {
	Lane  int
	Color int
}

// graphRow 是一行提交的泳道布局。
//
// 每行自己算好自己那段，渲染时不看邻居 —— ui.List 是虚拟化的，滚到哪行才建
// 哪行，任何「记住上一行画到哪」的做法一滚动就错位。
type graphRow struct {
	Lane    int        // 节点在第几条泳道
	Color   int        // 节点这条线的色号
	In      []graphSeg // 从上面连进节点的线；第一个是节点自己那条，其余是汇进来的分支
	Out     []graphSeg // 从节点连到下面的线；第一个对应第一个父提交
	Through []graphSeg // 贯穿本行的线：和节点无关，但要从上画到下
}

// buildGraph 把拓扑序的提交列表算成逐行的泳道布局，顺便给出这套图一共占几条
// 泳道 —— 图形栏按它定宽，滚动时文字才不会左右跳。
//
// 一次自上而下遍历（子在前、父在后，--topo-order 保证）。泳道里记的是「这条
// 线在等哪个提交」，于是「一个提交的哈希出现在几条泳道里」就等于「有几条线在
// 这里汇合」—— 合并提交不用单独判断，它是这个规则的副产品。
//
// 未筛选的分页日志中，父提交不在当前已加载页内只是因为还没翻到那一页（不是根提交），
// 保留它的泳道让分支线自然延续到底部（与 Git Graph / Fork 一致），避免刚从较早主干
// 切出的分支变成没有下连线的「虚空悬空点」。
func buildGraph(commits []gitrepo.Commit) (rows []graphRow, maxLanes int) {
	return buildGraphOpts(commits, false)
}

// buildGraphFiltered 用于筛选态的提交列表：筛选会藏掉大量中间提交，此时丢弃不可见
// 的父提交泳道，避免每条命中记录都额外拉出一条贯穿到底的悬空线。
func buildGraphFiltered(commits []gitrepo.Commit) (rows []graphRow, maxLanes int) {
	return buildGraphOpts(commits, true)
}

func buildGraphOpts(commits []gitrepo.Commit, dropUnseen bool) (rows []graphRow, maxLanes int) {
	if len(commits) == 0 {
		return nil, 0
	}

	var visible map[string]bool
	if dropUnseen {
		visible = make(map[string]bool, len(commits))
		for _, c := range commits {
			visible[c.Hash] = true
		}
	}

	var lanes []string // 泳道 → 正在等它的提交哈希，"" 表示空着
	var colors []int   // 泳道 → 那条线的色号，空泳道是 -1
	rows = make([]graphRow, 0, len(commits))

	for _, cm := range commits {
		// 有几条泳道在等这个提交？多于一条就是汇合点。
		var at []int
		for i, h := range lanes {
			if h == cm.Hash {
				at = append(at, i)
			}
		}

		lane := 0
		if len(at) > 0 {
			lane = at[0]
		} else {
			// 没有线在等它：分支尖端，占一条空泳道，另挑一个色号
			lane = freeLane(&lanes, &colors)
			colors[lane] = pickColor(colors)
		}
		nodeColor := colors[lane]

		// 本行开始时的样子。下面要先把这些泳道腾空，但贯穿线正是靠
		// 「腾空前占着、腾空后还占着」认出来的，得先留个底。
		before := append([]string(nil), lanes...)
		beforeColors := append([]int(nil), colors...)

		// 汇进来的分支并到节点上，它们到此为止
		in := make([]graphSeg, 0, len(at))
		for _, i := range at {
			in = append(in, graphSeg{Lane: i, Color: colors[i]})
			lanes[i] = ""
			colors[i] = -1
		}

		var out []graphSeg
		for k, p := range cm.Parents {
			if dropUnseen && !visible[p] {
				continue
			}
			// 已经有泳道在等这个父提交就直接连过去。这一步对第一个父
			// 也要做：无脑占下节点自己那条，会和旁边那条等同一个提交的
			// 泳道并排走下去，变成两条平行的线连到同一个点。
			j := waitingLane(lanes, p)
			if j < 0 {
				if k == 0 {
					j = lane // 第一个父接着走节点这条线，直线下去
				} else {
					j = freeLane(&lanes, &colors)
				}
			}
			switch {
			case k == 0:
				// 第一个父是这条线的延续，色号跟着它走 —— 即使它挪到了
				// 别的泳道，那个位置在等的正是同一个提交。
				colors[j] = nodeColor
			case colors[j] < 0:
				// 新分出去的支线，另挑一个色号；并到已经有主的线上则
				// 什么都不做，用那条线的颜色。
				colors[j] = pickColor(colors)
			}
			lanes[j] = p
			out = append(out, graphSeg{Lane: j, Color: colors[j]})
		}

		// 前后都占着、又不是节点自己那条、也不是汇进来的 —— 那是条和本行
		// 无关、但要贯穿过去的线。
		//
		// Out 里的泳道不能排除：父提交可能本来就在别的泳道上等着，那条线
		// 正从上往下穿，节点连过去刚好在行底接上，两条线只在端点相交，不是
		// 重复。In 里的则必须排除 —— 它们在这一行并进了节点，画满整行会多
		// 出一截。
		//
		// 色号取进场时那份（beforeColors）：贯穿线说的是「本行开始前就在
		// 这儿的那条线」，用换手之后的颜色会把它画成新来的那条。
		var through []graphSeg
		for i := 0; i < len(before) && i < len(lanes); i++ {
			if before[i] == "" || lanes[i] == "" || i == lane || slices.Contains(at, i) {
				continue
			}
			through = append(through, graphSeg{Lane: i, Color: beforeColors[i]})
		}

		rows = append(rows, graphRow{
			Lane: lane, Color: nodeColor,
			In: in, Out: out, Through: through,
		})
		if len(lanes) > maxLanes {
			maxLanes = len(lanes)
		}
	}
	return rows, maxLanes
}

// freeLane 找一条空泳道，全占着就往后新开一条。新开的那条色号留空（-1），
// 由调用者按「是延续还是新支线」定。
func freeLane(lanes *[]string, colors *[]int) int {
	for i, h := range *lanes {
		if h == "" {
			return i
		}
	}
	*lanes = append(*lanes, "")
	*colors = append(*colors, -1)
	return len(*lanes) - 1
}

// pickColor 给新开出的一条线挑色号：优先用当前没被占用的最小号。
//
// 不能按「第几次开线」一路数上去 —— 长历史里色号会转回来撞上还活着的线，
// 屏幕上同时出现两条同色的线，正是这个色号机制要消灭的东西。
func pickColor(colors []int) int {
	var used [laneCount]bool
	for _, c := range colors {
		if c >= 0 && c < laneCount {
			used[c] = true
		}
	}
	for i, u := range used {
		if !u {
			return i
		}
	}
	return 0 // 八条线同时在跑，色号不够分了，撞就撞吧
}

// waitingLane 找正在等 h 的泳道，没有就返回 -1。
func waitingLane(lanes []string, h string) int {
	for i, v := range lanes {
		if v == h {
			return i
		}
	}
	return -1
}

// 提交图的尺寸。行高是定死的 commitH = 30，泳道宽 20 和它相配：节点是半径
// 3.5 的实心小圆点，外面再留 2 像素空白，连线的端点落在留白外沿。
//
// 这组数是跟着行高一起定的：行压低到 30 之后，泳道如果还照旧的 14，图在
// 全宽的列表里就细得像根头发。横向铺开 20 一格，一条泳道横移 20 像素只有
// 15 像素的纵向空间（见 drawVein）—— 陡是陡了点，但换来的是几十行看下来
// 一眼能分清哪条线是哪条。
const (
	graphLaneW   = 20
	graphPad     = 10  // 图形栏左边的留白
	graphNodeR   = 3.5 // 节点圆点的半径：一屏几十行，点是标点，不是色块
	graphNodeGap = 2   // 圆点外那圈留白的宽度：线在这圈外沿停住
	graphLineW   = 2
	graphMaxCol  = 6 // 最多铺几条泳道，再多就都挤在最右边那条上
)

// graphNodeEdge 是「圆点 + 外圈留白」的外沿到圆心的距离 —— 连上节点的线
// 在这里停住。
//
// 留白是**让出来**的，不是**盖出来**的。以前节点最后画、先铺一圈行底色把
// 线头盖掉；可行底早就不是一支实色了 —— 列表直接坐在亚克力工作卡上，悬停
// 是洗色、选中是半透明底带 —— 拿任何一支「底色」去盖，都会在磨砂上留下
// 一圈实心环（浅色下就是一圈白斑）。所以线自己在外沿停住：描边是圆头的，
// 端点再往回收半个线宽（graphCapEdge），圆头的弧顶正好落在外沿上。
func graphNodeEdge() float32 { return graphNodeR + graphNodeGap }

// graphCapEdge 是连线端点到圆心的距离：外沿再让出半个线宽，给圆头留位置。
func graphCapEdge() float32 { return graphNodeEdge() + graphLineW/2 }

// graphWidth 是图形栏的宽度。
//
// 按整张图的最大泳道数定宽，不按当前行 —— 后者会让每一行的文字带着图一起
// 左右横跳。空列表也留一条泳道的宽度，免得列表在加载和就绪之间闪一下。
func graphWidth(maxLanes int) float32 {
	n := min(max(maxLanes, 1), graphMaxCol)
	return graphPad + float32(n)*graphLaneW
}

// laneX 是第 i 条泳道中心线的 x（相对图形栏左边缘）。
//
// 超过 graphMaxCol 的泳道都并到最右边那条上：线会重叠，但总比把提交信息
// 挤没了强。并上去的线在同一个 x 上，画出来是重叠的竖线，看着像一条 ——
// 这种仓库（一个提交十来个父）本来也是拿来看个大概。
func laneX(i, maxLanes int) float32 {
	i = min(max(i, 0), min(maxLanes, graphMaxCol)-1)
	return graphPad + float32(i)*graphLaneW + graphLaneW/2
}

// drawGraphRow 画一行提交的图形：贯穿本行的线、连到节点的线、节点。
//
// r 是图形栏本行的矩形（窗口坐标，DIP）。整张图不读行底色：节点四周的
// 留白靠线自己停住（见 graphNodeEdge），行底是什么 —— 半透明的卡片、悬停
// 洗色、选中底带 —— 图都画得一样。
// 只看自己这一行的数据，不参考上下邻居 —— ui.List 是虚拟化的，滚到哪行
// 才建哪行，任何「上一行画到哪」的状态都会在滚动时错位。
func drawGraphRow(p *ui.Painter, r ui.Rect, pal palette, row graphRow, maxLanes int) {
	// laneX 算的是「相对图形栏左边缘」的 x，画到窗口坐标上还得加上 r.X。
	// 漏掉这一下不会报错 —— 线会画到图形栏左边去（侧栏底下），而且被列表的
	// 裁剪区裁掉，屏幕上什么都看不见。
	at := func(l int) float32 { return r.X + laneX(l, maxLanes) }
	mid := r.Y + r.H/2
	nodeX := at(row.Lane)
	// 线在圆点外圈留白的外沿停住：端点取 graphCapEdge，圆头的弧顶正好
	// 落在外沿（见 graphNodeEdge）。
	edge := graphCapEdge()
	top, bot := mid-edge, mid+edge

	// 贯穿本行的线，上下各多画一像素盖住行与行之间的接缝：描边是圆头的，
	// 正好停在行边界上会留下一道发丝粗的缝。
	//
	// 多画这一像素不影响性能 —— 引擎按「路径相对自身包围盒的形状」缓存
	// 蒙版，行高和 x 都是整数，每一行的这条线形状完全一样，栅格化只做一次。
	for _, s := range row.Through {
		x := at(s.Lane)
		if x == nodeX {
			// 泳道多过 graphMaxCol 时，挤到最右边那一列的线会和节点同一个 x
			// （见 laneX）。它照样在留白外沿断开，绕过圆点，不从中间穿过去。
			drawSeg(p, x, r.Y-1, top, pal.laneColor(s.Color))
			drawSeg(p, x, bot, r.Y+r.H+1, pal.laneColor(s.Color))
			continue
		}
		drawSeg(p, x, r.Y-1, r.Y+r.H+1, pal.laneColor(s.Color))
	}

	// 上半行：从上面连进节点
	for _, s := range row.In {
		if s.Lane == row.Lane {
			drawSeg(p, at(s.Lane), r.Y-1, top, pal.laneColor(s.Color))
		} else {
			// 斜线走 S 形，末端是竖直朝节点来的（见 drawVein），所以把终点
			// 往里收一截就正好落在留白外沿。
			drawVein(p, at(s.Lane), r.Y, nodeX, top, pal.laneColor(s.Color))
		}
	}

	// 下半行：从节点连到下面
	for _, s := range row.Out {
		if s.Lane == row.Lane {
			drawSeg(p, at(s.Lane), bot, r.Y+r.H+1, pal.laneColor(s.Color))
		} else {
			drawVein(p, nodeX, bot, at(s.Lane), r.Y+r.H, pal.laneColor(s.Color))
		}
	}

	// 节点是一个实心小圆点：一屏几十个点看过去只是标点。四周那圈留白是
	// 上面每条线自己让出来的，这里不再铺一圈「行底色」去盖线头（§2.6）。
	var dot ui.Path
	dot.Circle(nodeX, mid, graphNodeR)
	p.FillPath(&dot, pal.laneColor(row.Color))
}

// drawSeg 是竖直的直线段。
func drawSeg(p *ui.Painter, x, y0, y1 float32, c ui.Color) {
	var path ui.Path
	path.MoveTo(x, y0).LineTo(x, y1)
	p.StrokePath(&path, graphLineW, c)
}

// drawVein 是斜着连到节点的线。走 S 形：两个控制点都落在首尾之间的中间
// 高度上，线从水平方向离开、也从水平方向到达 —— 直接拉一根直线的话，它和
// 竖直的泳道接起来是个折角，看着像断了。
func drawVein(p *ui.Painter, x0, y0, x1, y1 float32, c ui.Color) {
	var path ui.Path
	my := (y0 + y1) / 2
	path.MoveTo(x0, y0).CubeTo(x0, my, x1, my, x1, y1)
	p.StrokePath(&path, graphLineW, c)
}
