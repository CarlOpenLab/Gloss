package main

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
)

// sfStrokeWidth 是 16×16 光学网格（SF Symbols / Linear 风格）的标准笔画宽。
//
// 相比把 24×24 的 Lucide 硬缩到 12~14px（笔画掉到 0.9px 发虚），16×16 光学网格
// 在 12px / 14px / 16px 下分别对应 1.05px / 1.225px / 1.40px 物理笔宽，
// 配合更圆润的几何倒角与精简路径，在 Retina 与普通屏上都锐利饱满。
const (
	sfStrokeWidth       = "1.45"
	sfStrokeWidthActive = "1.75"
	sfStrokeWidthMicro  = "1.6"
)

// sf 把 16×16 光学网格路径包装成矢量 SVG。
func sf(shapes string) *ui.SVG {
	return sfStroke(shapes, sfStrokeWidth)
}

// sfActive 用于激活态或小尺寸几何符号（稍粗一档，贴近 macOS SF Symbols Medium/Semibold）。
func sfActive(shapes string) *ui.SVG {
	return sfStroke(shapes, sfStrokeWidthActive)
}

// sfMicro 用于 10~12px 微型符号（箭头、加减、关闭、勾选）。
func sfMicro(shapes string) *ui.SVG {
	return sfStroke(shapes, sfStrokeWidthMicro)
}

func sfStroke(shapes, strokeWidth string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="` + strokeWidth + `" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

// sparkleStroke 是 iconSparkle 自己的笔画宽（保持 24×24 与 icon_legibility_test.go 对齐）。
const sparkleStroke = "2.9"

func lucideStroke(shapes, strokeWidth string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="` + strokeWidth + `" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

var (
	// —— 核心工具栏与窗口控制（16×16 macOS 光学网格）——

	// 侧栏开关（macOS sidebar.left）
	iconSidebar = sf(`<rect x="1.75" y="2.5" width="12.5" height="11" rx="2.5"/><path d="M5.75 2.5v11"/><path d="M3.5 5.5h.75"/><path d="M3.5 8h.75"/>`)

	// 刷新（arrow.clockwise）
	iconRefresh = sf(`<path d="M13.25 8a5.25 5.25 0 1 1-1.38-3.55L13.5 6"/><path d="M13.5 2.75V6h-3.25"/>`)

	// 远程同步三件套（抓取 / 拉取 / 推送）
	iconFetch = sf(`<path d="M8 2.5v7"/><path d="M5.25 7 8 9.75 10.75 7"/><path d="M2.75 10.75v1.25a1.5 1.5 0 0 0 1.5 1.5h7.5a1.5 1.5 0 0 0 1.5-1.5v-1.25"/>`)
	iconPull  = sf(`<path d="M8 2.75v10.5"/><path d="M4.25 9.5 8 13.25 11.75 9.5"/>`)
	iconPush  = sf(`<path d="M8 13.25V2.75"/><path d="M4.25 6.5 8 2.75 11.75 6.5"/>`)

	// 搜索 / 筛选（magnifyingglass）
	iconSearch = sf(`<circle cx="7.1" cy="7.1" r="4.6"/><path d="M10.5 10.5 13.75 13.75"/>`)

	// 查找与替换（专属图标，替代原来借用的 #）
	iconFindReplace = sf(`<circle cx="6.25" cy="6.25" r="3.5"/><path d="M8.85 8.85 11 11"/><path d="M11 4.25h2.75"/><path d="M12.5 2.75 14 4.25 12.5 5.75"/><path d="M5 13.25h7.75"/><path d="M6.5 11.75 5 13.25 6.5 14.75"/>`)

	// 设置（精简 6 齿 macOS 齿轮，14px 下依然通透不糊）
	iconSettings = sf(`<circle cx="8" cy="8" r="2.25"/><path d="M8 2v1.35M8 12.65V14M2.8 5l1.17.68M12.03 10.32l1.17.68M2.8 11l1.17-.68M12.03 5.68l1.17-.68"/><circle cx="8" cy="8" r="4.65"/>`)

	// 偏好滑块（slider.horizontal.3）
	iconSliders = sf(`<path d="M2.25 4.25h11.5"/><circle cx="5.5" cy="4.25" r="1.4" fill="currentColor"/><path d="M2.25 8h11.5"/><circle cx="10.5" cy="8" r="1.4" fill="currentColor"/><path d="M2.25 11.75h11.5"/><circle cx="6.5" cy="11.75" r="1.4" fill="currentColor"/>`)

	// 调色板 / 外观
	iconPalette = sf(`<path d="M8 2a6 6 0 1 0 0 12 1.5 1.5 0 0 0 1.4-2.05.95.95 0 0 1 .9-1.28h1.2A2.5 2.5 0 0 0 14 8.17 6.17 6.17 0 0 0 8 2Z"/><circle cx="5.25" cy="7.5" r=".7" fill="currentColor"/><circle cx="7.25" cy="5.1" r=".7" fill="currentColor"/><circle cx="10.25" cy="5.6" r=".7" fill="currentColor"/>`)

	// 视图分栏与编辑器工具
	iconSplit           = sf(`<rect x="1.75" y="2.5" width="12.5" height="11" rx="2.5"/><path d="M8 2.5v11"/>`)
	iconSplitHorizontal = sf(`<rect x="1.75" y="2.5" width="12.5" height="11" rx="2.5"/><path d="M1.75 8h12.5"/>`)
	iconUnified         = sf(`<rect x="1.75" y="2.5" width="12.5" height="11" rx="2.5"/><path d="M4.75 6h6.5"/><path d="M4.75 8.5h6.5"/><path d="M4.75 11h4.25"/>`)
	iconEqualize        = sf(`<rect x="2" y="2" width="5" height="5" rx="1.4"/><rect x="9" y="2" width="5" height="5" rx="1.4"/><rect x="9" y="9" width="5" height="5" rx="1.4"/><rect x="2" y="9" width="5" height="5" rx="1.4"/>`)
	iconSave            = sf(`<path d="M3.25 2.25h7.2l2.3 2.3v9.2a1.25 1.25 0 0 1-1.25 1.25h-8.25a1.25 1.25 0 0 1-1.25-1.25v-10.25a1.25 1.25 0 0 1 1.25-1.25Z"/><path d="M5.25 2.25v3.25h5V2.25"/><path d="M5 10.75h6"/>`)
	iconOutline         = sf(`<path d="M2.5 4h11"/><path d="M5.5 8h8"/><path d="M5.5 12h6"/><circle cx="3" cy="8" r=".75" fill="currentColor"/><circle cx="3" cy="12" r=".75" fill="currentColor"/>`)
	iconList            = sf(`<path d="M5.5 4.25h8"/><path d="M5.5 8h8"/><path d="M5.5 11.75h8"/><circle cx="2.75" cy="4.25" r=".75" fill="currentColor"/><circle cx="2.75" cy="8" r=".75" fill="currentColor"/><circle cx="2.75" cy="11.75" r=".75" fill="currentColor"/>`)
	iconWrap            = sf(`<path d="M2.25 4h11.5"/><path d="M2.25 8h8.75a2.1 2.1 0 0 1 0 4.2H8.25"/><path d="M10 10.5 8 12.2 10 13.9"/><path d="M2.25 12.2h3"/>`)

	// —— 侧栏 4 大主导航模块（常规描边 + 激活加重态）——

	iconFileDiff       = sf(`<path d="M4 2h5.5L13 5.5V13a1.25 1.25 0 0 1-1.25 1.25H4A1.25 1.25 0 0 1 2.75 13V3.25A1.25 1.25 0 0 1 4 2Z"/><path d="M6.25 7.5h3.5"/><path d="M8 5.75v3.5"/><path d="M6.25 11.25h3.5"/>`)
	iconFileDiffActive = sfActive(`<path d="M4 2h5.5L13 5.5V13a1.25 1.25 0 0 1-1.25 1.25H4A1.25 1.25 0 0 1 2.75 13V3.25A1.25 1.25 0 0 1 4 2Z"/><path d="M6.25 7.5h3.5"/><path d="M8 5.75v3.5"/><path d="M6.25 11.25h3.5"/>`)

	iconHistory       = sf(`<path d="M2.75 8a5.25 5.25 0 1 0 1.4-3.58L2.5 6"/><path d="M2.5 2.75V6h3.25"/><path d="M8 5.25V8l2.25 1.35"/>`)
	iconHistoryActive = sfActive(`<path d="M2.75 8a5.25 5.25 0 1 0 1.4-3.58L2.5 6"/><path d="M2.5 2.75V6h3.25"/><path d="M8 5.25V8l2.25 1.35"/>`)

	iconTerminal       = sf(`<rect x="1.75" y="2.75" width="12.5" height="10.5" rx="2.5"/><path d="M4.75 6.25 7 8.25l-2.25 2"/><path d="M8.5 10.25h2.75"/>`)
	iconTerminalActive = sfActive(`<rect x="1.75" y="2.75" width="12.5" height="10.5" rx="2.5"/><path d="M4.75 6.25 7 8.25l-2.25 2"/><path d="M8.5 10.25h2.75"/>`)

	iconCode       = sf(`<path d="M5.5 4.75 2.25 8l3.25 3.25"/><path d="M10.5 4.75 13.75 8l-3.25 3.25"/><path d="M9.1 3.25 6.9 12.75"/>`)
	iconCodeActive = sfActive(`<path d="M5.5 4.75 2.25 8l3.25 3.25"/><path d="M10.5 4.75 13.75 8l-3.25 3.25"/><path d="M9.1 3.25 6.9 12.75"/>`)

	// —— Git 专用图标（16×16 光学平衡）——

	iconGitBranch      = sf(`<circle cx="4.5" cy="3.75" r="1.75"/><circle cx="11.5" cy="5.25" r="1.75"/><circle cx="4.5" cy="12.25" r="1.75"/><path d="M4.5 5.5v5"/><path d="M11.5 7c0 2.75-2.5 3.5-7 3.5"/>`)
	iconGitBranchPlus  = sf(`<circle cx="4.25" cy="3.75" r="1.65"/><circle cx="11.25" cy="4.75" r="1.65"/><circle cx="4.25" cy="12.25" r="1.65"/><path d="M4.25 5.4v5.2"/><path d="M11.25 6.4c0 2.3-2.2 3.1-7 3.1"/><path d="M11.75 10v4"/><path d="M9.75 12h4"/>`)
	iconGitCompare     = sf(`<circle cx="4.25" cy="4.25" r="1.75"/><circle cx="11.75" cy="11.75" r="1.75"/><path d="M8.5 4.25h1.75a1.5 1.5 0 0 1 1.5 1.5V10"/><path d="M7.5 11.75H5.75a1.5 1.5 0 0 1-1.5-1.5V6"/>`)
	iconGitPullRequest = sf(`<circle cx="4.25" cy="4.25" r="1.75"/><circle cx="11.75" cy="11.75" r="1.75"/><path d="M4.25 6v7.5"/><path d="M8.5 4.25h1.75a1.5 1.5 0 0 1 1.5 1.5V10"/>`)
	iconGitCommit      = sf(`<path d="M8 2v4"/><circle cx="8" cy="8" r="2.1"/><path d="M8 10v4"/>`)
	iconSwap           = sf(`<path d="M5.25 2.75 2.75 5.25l2.5 2.5"/><path d="M2.75 5.25h10.5"/><path d="M10.75 8.25l2.5 2.5-2.5 2.5"/><path d="M13.25 10.75H2.75"/>`)

	// —— 文件夹与工作区语义文件图标 ——

	iconFolder     = sf(`<path d="M2 4.25A1.5 1.5 0 0 1 3.5 2.75h2.9a1.25 1.25 0 0 1 .95.44l.85 1.06h4.3A1.5 1.5 0 0 1 14 5.75v6A1.5 1.5 0 0 1 12.5 13.25h-9A1.5 1.5 0 0 1 2 11.75Z"/>`)
	iconFolderOpen = sf(`<path d="M2 4.25A1.5 1.5 0 0 1 3.5 2.75h2.9a1.25 1.25 0 0 1 .95.44l.85 1.06h4.05A1.5 1.5 0 0 1 13.75 5.75v1H3.4a1.25 1.25 0 0 0-1.22.98L1.75 11.75V4.25Z"/><path d="M2.2 12.25a1 1 0 0 0 .97 1h9.4a1.25 1.25 0 0 0 1.22-.97l.86-3.78a1 1 0 0 0-.97-1.22H3.6a1.1 1.1 0 0 0-1.07.86Z"/>`)
	iconFolderPlus = sf(`<path d="M2 4.25A1.5 1.5 0 0 1 3.5 2.75h2.9a1.25 1.25 0 0 1 .95.44l.85 1.06h4.3A1.5 1.5 0 0 1 14 5.75v6A1.5 1.5 0 0 1 12.5 13.25h-9A1.5 1.5 0 0 1 2 11.75Z"/><path d="M8 7v3.5"/><path d="M6.25 8.75h3.5"/>`)
	iconFilePlus   = sf(`<path d="M4 2h5.25L13 5.75V13a1.25 1.25 0 0 1-1.25 1.25H4A1.25 1.25 0 0 1 2.75 13V3.25A1.25 1.25 0 0 1 4 2Z"/><path d="M9 2v3.75h4"/><path d="M8 7.75v3.5"/><path d="M6.25 9.5h3.5"/>`)

	// 工作区文件树语义图标（通用文档 / 代码 / 文本 / 配置 / 图片）
	iconFileGeneric = sf(`<path d="M4 2h5.25L13 5.75V13a1.25 1.25 0 0 1-1.25 1.25H4A1.25 1.25 0 0 1 2.75 13V3.25A1.25 1.25 0 0 1 4 2Z"/><path d="M9 2v3.75h4"/>`)
	iconFileCode    = sf(`<path d="M4 2h5.25L13 5.75V13a1.25 1.25 0 0 1-1.25 1.25H4A1.25 1.25 0 0 1 2.75 13V3.25A1.25 1.25 0 0 1 4 2Z"/><path d="M6.5 8 5 9.5 6.5 11"/><path d="M9.5 8 11 9.5 9.5 11"/>`)
	iconFileText    = sf(`<path d="M4 2h5.25L13 5.75V13a1.25 1.25 0 0 1-1.25 1.25H4A1.25 1.25 0 0 1 2.75 13V3.25A1.25 1.25 0 0 1 4 2Z"/><path d="M5.5 7.75h5"/><path d="M5.5 10.5h3.5"/>`)
	iconFileConfig  = sf(`<path d="M4 2h5.25L13 5.75V13a1.25 1.25 0 0 1-1.25 1.25H4A1.25 1.25 0 0 1 2.75 13V3.25A1.25 1.25 0 0 1 4 2Z"/><circle cx="8" cy="9.5" r="1.6"/>`)
	iconFileImage   = sf(`<rect x="2.25" y="2.75" width="11.5" height="10.5" rx="2"/><circle cx="5.75" cy="6.25" r="1"/><path d="M13.5 10.75 10.5 7.75 5.25 13"/>`)

	// —— 几何微型符号（16×16，加粗一档，10~12px 下锐利清晰）——

	iconCheck        = sfMicro(`<path d="M3.25 8.25 6.5 11.5 12.75 4.75"/>`)
	iconMinus        = sfMicro(`<path d="M3.5 8h9"/>`)
	iconPlus         = sfMicro(`<path d="M8 3.25v9.5"/><path d="M3.25 8h9.5"/>`)
	iconX            = sfMicro(`<path d="M4 4l8 8"/><path d="M12 4l-8 8"/>`)
	iconChevronRight = sfMicro(`<path d="M6 3.75 10.25 8 6 12.25"/>`)
	iconChevronDown  = sfMicro(`<path d="M3.75 6 8 10.25 12.25 6"/>`)
	iconChevronUp    = sfMicro(`<path d="M3.75 10 8 5.75 12.25 10"/>`)

	// 窗口按钮（Windows / Linux）：对角箭头让最大化和还原在 14px 下也能一眼分清，与 x-chat 一致。
	iconMinimize = sfMicro(`<path d="M3.5 8h9"/>`)
	iconMaximize = sf(`<path d="M9.75 2.5h3.75v3.75"/><path d="M13.5 2.5 9 7"/><path d="M2.5 13.5 7 9"/><path d="M6.25 13.5H2.5V9.75"/>`)
	iconRestore  = sf(`<path d="M9.25 6.75 13.5 2.5"/><path d="M13 6.75H9.25V3"/><path d="M2.5 13.5 6.75 9.25"/><path d="M3 9.25h3.75V13"/>`)

	// —— AI、安全预检与状态提示 ——

	// 单颗火花（保持 24×24 与 icon_legibility_test.go 的 11px/16px 实心像素门槛完全一致）
	iconSparkle = lucideStroke(`<path d="M11.017 2.814a1 1 0 0 1 1.966 0l1.051 5.558a2 2 0 0 0 1.594 1.594l5.558 1.051a1 1 0 0 1 0 1.966l-5.558 1.051a2 2 0 0 0-1.594 1.594l-1.051 5.558a1 1 0 0 1-1.966 0l-1.051-5.558a2 2 0 0 0-1.594-1.594l-5.558-1.051a1 1 0 0 1 0-1.966l5.558-1.051a2 2 0 0 0 1.594-1.594z"/>`, sparkleStroke)

	iconSparkles = sf(`<path d="M7.5 2.25 8.7 6l3.8 1.2L8.7 8.4 7.5 12.2 6.3 8.4 2.5 7.2 6.3 6Z"/><path d="M12.5 1.75v2.5"/><path d="M11.25 3h2.5"/><circle cx="3.25" cy="12.75" r="1"/>`)

	iconShield      = sf(`<path d="M8 1.75 13.25 3.9v3.85c0 3.35-2.25 5.45-5.25 6.5-3-1.05-5.25-3.15-5.25-6.5V3.9Z"/>`)
	iconShieldCheck = sf(`<path d="M8 1.75 13.25 3.9v3.85c0 3.35-2.25 5.45-5.25 6.5-3-1.05-5.25-3.15-5.25-6.5V3.9Z"/><path d="M5.75 8 7.3 9.55 10.5 6.25"/>`)
	iconShieldAlert = sf(`<path d="M8 1.75 13.25 3.9v3.85c0 3.35-2.25 5.45-5.25 6.5-3-1.05-5.25-3.15-5.25-6.5V3.9Z"/><path d="M8 5.5v3"/><circle cx="8" cy="10.85" r=".6" fill="currentColor"/>`)

	iconCircleAlert   = sf(`<circle cx="8" cy="8" r="6"/><path d="M8 5v3.25"/><circle cx="8" cy="10.85" r=".6" fill="currentColor"/>`)
	iconTriangleAlert = sf(`<path d="M6.9 2.65a1.25 1.25 0 0 1 2.2 0l5 8.85a1.25 1.25 0 0 1-1.1 1.85H3a1.25 1.25 0 0 1-1.1-1.85Z"/><path d="M8 6.25v2.75"/><circle cx="8" cy="11.2" r=".55" fill="currentColor"/>`)
	iconCircleCheck   = sf(`<circle cx="8" cy="8" r="6"/><path d="M5.5 8.15 7.2 9.85 10.75 6.25"/>`)
	iconInfo          = sf(`<circle cx="8" cy="8" r="6"/><path d="M8 7.5v3.25"/><circle cx="8" cy="5.15" r=".6" fill="currentColor"/>`)

	// —— 常用辅助图标 ——

	iconClock             = sf(`<circle cx="8" cy="8" r="6"/><path d="M8 4.75V8l2.25 1.35"/>`)
	iconTrash             = sf(`<path d="M2.5 4.25h11"/><path d="M6 4.25V3a1 1 0 0 1 1-1h2a1 1 0 0 1 1 1v1.25"/><path d="M12 4.25v8.25a1.5 1.5 0 0 1-1.5 1.5h-5A1.5 1.5 0 0 1 4 12.5V4.25"/><path d="M6.5 7v4"/><path d="M9.5 7v4"/>`)
	iconEye               = sf(`<path d="M1.75 8s2.4-4 6.25-4 6.25 4 6.25 4-2.4 4-6.25 4S1.75 8 1.75 8Z"/><circle cx="8" cy="8" r="1.85"/>`)
	iconEyeOff            = sf(`<path d="M2.25 2.25 13.75 13.75"/><path d="M6.6 4.15A6.4 6.4 0 0 1 8 4c3.85 0 6.25 4 6.25 4a10.6 10.6 0 0 1-2.1 2.45"/><path d="M4.3 5.65A10.7 10.7 0 0 0 1.75 8s2.4 4 6.25 4c.85 0 1.6-.18 2.28-.48"/>`)
	iconZap               = sf(`<path d="M9.25 1.75 3.5 8.75h4.25L6.75 14.25 12.5 7.25H8.25Z"/>`)
	iconSun               = sf(`<circle cx="8" cy="8" r="2.75"/><path d="M8 1.75v1.35M8 12.9v1.35M1.75 8h1.35M12.9 8h1.35M3.58 3.58l.95.95M11.47 11.47l.95.95M12.42 3.58l-.95.95M4.53 11.47l-.95.95"/>`)
	iconMoon              = sf(`<path d="M13.3 9.4A5.5 5.5 0 1 1 6.6 2.7a4.35 4.35 0 0 0 6.7 6.7Z"/>`)
	iconMonitor           = sf(`<rect x="1.75" y="2.5" width="12.5" height="8.75" rx="2"/><path d="M5.5 13.75h5"/><path d="M8 11.25v2.5"/>`)
	iconGrip              = sf(`<circle cx="6" cy="4" r=".9" fill="currentColor"/><circle cx="10" cy="4" r=".9" fill="currentColor"/><circle cx="6" cy="8" r=".9" fill="currentColor"/><circle cx="10" cy="8" r=".9" fill="currentColor"/><circle cx="6" cy="12" r=".9" fill="currentColor"/><circle cx="10" cy="12" r=".9" fill="currentColor"/>`)
	iconGlobe             = sf(`<circle cx="8" cy="8" r="6"/><path d="M2 8h12"/><path d="M8 2a8.5 8.5 0 0 1 0 12 8.5 8.5 0 0 1 0-12Z"/>`)
	iconAppWindow         = sf(`<rect x="1.75" y="2.5" width="12.5" height="11" rx="2.5"/><path d="M1.75 5.75h12.5"/><circle cx="4" cy="4.15" r=".55" fill="currentColor"/><circle cx="6" cy="4.15" r=".55" fill="currentColor"/>`)
	iconUser              = sf(`<circle cx="8" cy="5.25" r="2.5"/><path d="M3 13.5a5 5 0 0 1 10 0"/>`)
	iconMail              = sf(`<rect x="1.75" y="3" width="12.5" height="10" rx="2"/><path d="M2.5 4.25 8 8.25l5.5-4"/>`)
	iconLink              = sf(`<path d="M6.75 9.25a3 3 0 0 0 4.25 0l2-2a3 3 0 0 0-4.25-4.25l-1 1"/><path d="M9.25 6.75a3 3 0 0 0-4.25 0l-2 2a3 3 0 0 0 4.25 4.25l1-1"/>`)
	iconExternalLink      = sf(`<path d="M9.5 2.5h4v4"/><path d="M7.25 8.75 13.5 2.5"/><path d="M12.25 8.75v3.5a1.5 1.5 0 0 1-1.5 1.5h-7a1.5 1.5 0 0 1-1.5-1.5v-7a1.5 1.5 0 0 1 1.5-1.5h3.5"/>`)
	iconHash              = sf(`<path d="M2.75 6h10.5"/><path d="M2.75 10h10.5"/><path d="M6.5 2.5 5.25 13.5"/><path d="M10.75 2.5 9.5 13.5"/>`)
	iconMessageSquareText = sf(`<path d="M13.5 10.5a1.75 1.75 0 0 1-1.75 1.75H5.25L2.5 14.25V4.25A1.75 1.75 0 0 1 4.25 2.5h7.5a1.75 1.75 0 0 1 1.75 1.75Z"/><path d="M5.25 6h5.5"/><path d="M5.25 8.75h3.5"/>`)
	iconCircleArrowUp     = sf(`<circle cx="8" cy="8" r="6"/><path d="M5.5 7.75 8 5.25l2.5 2.5"/><path d="M8 10.75v-5.5"/>`)
)

// fileIconFor 根据文件名后缀返回工作区文件树的语义图标与克制配色。
func fileIconFor(name string, pal palette) (*ui.SVG, ui.Color) {
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".go":
		return iconFileCode, pal.accentTeal
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs":
		return iconFileCode, pal.accentAmber
	case ".py", ".rs", ".c", ".h", ".cpp", ".cc", ".swift", ".java", ".kt", ".rb", ".php", ".sh", ".zsh", ".bash", ".sql", ".vue", ".svelte":
		return iconFileCode, pal.accentBlue
	case ".html", ".htm", ".css", ".scss", ".less":
		return iconFileCode, pal.accentBlue
	case ".json", ".yaml", ".yml", ".toml", ".ini", ".env", ".lock", ".mod", ".sum", ".xml":
		return iconFileConfig, pal.inkSubtle
	case ".md", ".mdx", ".txt", ".rst", ".csv":
		return iconFileText, pal.inkSubtle
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".ico", ".icns", ".bmp":
		return iconFileImage, pal.accentTeal
	default:
		return iconFileGeneric, pal.inkSubtle
	}
}

// drawIcon 是绘制指定尺寸与颜色的矢量图标的通用控件。
func drawIcon(c *ui.Context, svg *ui.SVG, size float32, color ui.Color) ui.Element {
	return ui.Box(c).Size(size, size).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Icon(svg, r, color)
	})
}
