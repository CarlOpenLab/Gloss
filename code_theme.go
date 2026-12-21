package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// —— 代码编辑器配色方案 ——
//
// 编辑器的整套配色（底色、行号、选区、活动行和语法高亮）出厂就是 Vitesse：
// 深浅外观各带一份色表，按窗口当前外观自动取用 —— 和 VS Code 装主题一个
// 道理，切外观的那一拍就换过去。以后想加别的方案（比如 Vitesse Black），
// 往 codeThemePresets 里添一份、把 defaultCodeTheme 指过去就行。
//
// Vitesse 这份色值逐条照官方主题（antfu/vscode-theme-vitesse，MIT）抄的，
// TextMate scope 到 mygo TokenKind 的映射写在每行注释里。

// defaultCodeTheme 是出厂方案的名字。
const defaultCodeTheme = "vitesse"

// codeThemeVariant 是一套外观下的完整配色。颜色为零表示「这一项不动，用
// 默认主题的」，所以方案只列和默认不一样的项。
type codeThemeVariant struct {
	bg, text         ui.Color
	lineNumber       ui.Color
	activeLineNumber ui.Color
	activeLine       ui.Color
	selection        ui.Color // 选区和未聚焦选区同一档色，跳转高亮不随焦点变
	cursor           ui.Color
	indentGuide      ui.Color
	tokens           []ui.Color // 按 editor.TokenKind 下标；零色不覆盖
}

// codeThemePreset 是一套方案：id 存配置，深浅两份色表按外观取。
type codeThemePreset struct {
	id    string
	label string
	dark  codeThemeVariant
	light codeThemeVariant
}

// codeThemePresets 是全部内置方案，Vitesse 是出厂默认的那份。
var codeThemePresets = []codeThemePreset{
	vitessePreset(),
	githubPreset(),
	tokyoNightPreset(),
	catppuccinPreset(),
}

// codeThemePresetByID 按 id 找方案；找不到返回 nil（调用方落回默认方案）。
func codeThemePresetByID(id string) *codeThemePreset {
	for i := range codeThemePresets {
		if codeThemePresets[i].id == id {
			return &codeThemePresets[i]
		}
	}
	return nil
}

// codeThemeLabel 返回主题展示名称；未知 id 回退到默认主题名。
func codeThemeLabel(id string) string {
	if p := codeThemePresetByID(id); p != nil && p.label != "" {
		return p.label
	}
	if p := codeThemePresetByID(defaultCodeTheme); p != nil && p.label != "" {
		return p.label
	}
	return "Vitesse"
}

// nextCodeThemeID 循环切换到下一个内置代码配色方案。
func nextCodeThemeID(cur string) string {
	if len(codeThemePresets) == 0 {
		return defaultCodeTheme
	}
	for i := range codeThemePresets {
		if codeThemePresets[i].id == cur {
			return codeThemePresets[(i+1)%len(codeThemePresets)].id
		}
	}
	if len(codeThemePresets) > 1 {
		return codeThemePresets[1].id
	}
	return codeThemePresets[0].id
}

// apply 把方案套到默认主题上：面板色逐项换，语法色按 kind 覆盖非零的。
func (p *codeThemePreset) apply(th *editor.Theme, dark bool) {
	v := &p.light
	if dark {
		v = &p.dark
	}
	th.Background = v.bg
	th.Text = v.text
	th.LineNumber = v.lineNumber
	th.ActiveLineNumber = v.activeLineNumber
	th.ActiveLine = v.activeLine
	th.Selection = v.selection
	th.InactiveSelection = v.selection
	th.Cursor = v.cursor
	th.IndentGuide = v.indentGuide
	for k, col := range v.tokens {
		if k < len(th.Tokens) && col.A != 0 {
			th.Tokens[k].Color = col
		}
	}
}

// codeThemeTokens 把「TokenKind → 色号」的表摊成按下标取的切片，超界的
// kind 丢掉 —— mygo 哪天增删 token 种类时这里不会越界。
func codeThemeTokens(m map[editor.TokenKind]string) []ui.Color {
	out := make([]ui.Color, int(editor.TokenInvalid)+1)
	for k, s := range m {
		if int(k) < len(out) {
			out[k] = ui.Hex(s)
		}
	}
	return out
}

// vitessePreset 是 Vitesse 深浅两份。选区一栏没有照抄原主题 —— VS Code 的
// 选区底（白/黑各半成的一成透明度）在本编辑器里几乎看不见，而搜索结果跳转
// 的落点就是选区；这里取主题自带的绿调出一档明确的底色，其余都是原值。
func vitessePreset() codeThemePreset {
	return codeThemePreset{
		id:    "vitesse",
		label: "Vitesse",
		dark:  vitesseVariant(true),
		light: vitesseVariant(false),
	}
}

func vitesseVariant(dark bool) codeThemeVariant {
	if dark {
		return codeThemeVariant{
			bg:               ui.Hex("#121212"),
			text:             ui.Hex("#dbd7caee"), // 默认文字带一成透明度，Vitesse 的「One」
			lineNumber:       ui.Hex("#dedcd550"),
			activeLineNumber: ui.Hex("#bfbaaa"),
			activeLine:       ui.Hex("#181818"), // editor.lineHighlightBackground
			selection:        ui.Hex("#4d9375").Alpha(0.32),
			cursor:           ui.Hex("#4d9375"),
			indentGuide:      ui.Hex("#ffffff").Alpha(0.08), // #ffffff15
			tokens: codeThemeTokens(map[editor.TokenKind]string{
				editor.TokenText:        "#dbd7caee",
				editor.TokenKeyword:     "#4d9375", // keyword, tag, markup.heading, constant.language
				editor.TokenType:        "#5DA994", // support.type.primitive, entity.name.type
				editor.TokenFunction:    "#80a665", // entity.name.function, entity
				editor.TokenVariable:    "#bd976a", // variable identifier, entity.other.attribute-name
				editor.TokenProperty:    "#b8a965", // property, support
				editor.TokenConstant:    "#c99076", // constant, variable.language, support.constant
				editor.TokenNumber:      "#4C9A91", // constant.numeric, number
				editor.TokenString:      "#c98a7d", // string, attribute.value
				editor.TokenEscape:      "#e6cc77", // constant.character.escape
				editor.TokenRegexp:      "#c4704f", // source.regexp
				editor.TokenComment:     "#758575dd",
				editor.TokenOperator:    "#cb7676", // keyword.operator, storage
				editor.TokenPunctuation: "#666666", // delimiter.bracket, delimiter
				editor.TokenTag:         "#4d9375", // entity.name.tag
				editor.TokenAttribute:   "#bd976a", // entity.other.attribute-name
				editor.TokenMeta:        "#bd976a", // 装饰器/注解按标识符着色
				editor.TokenHeading:     "#4d9375", // markup.heading
				editor.TokenEmphasis:    "#dbd7caee",
				editor.TokenStrong:      "#dbd7caee",
				editor.TokenLink:        "#dedcd590", // markup.underline.link
				editor.TokenCode:        "#4d9375",   // markup.raw
				editor.TokenInserted:    "#85e89d",   // markup.inserted
				editor.TokenDeleted:     "#fdaeb7",   // markup.deleted, invalid
				editor.TokenInvalid:     "#fdaeb7",
			}),
		}
	}
	return codeThemeVariant{
		bg:               ui.Hex("#ffffff"),
		text:             ui.Hex("#393a34"),
		lineNumber:       ui.Hex("#393a3450"),
		activeLineNumber: ui.Hex("#4e4f47"),
		activeLine:       ui.Hex("#f7f7f7"),
		selection:        ui.Hex("#1e754f").Alpha(0.20),
		cursor:           ui.Hex("#1e754f"),
		indentGuide:      ui.Hex("#000000").Alpha(0.08), // #00000015
		tokens: codeThemeTokens(map[editor.TokenKind]string{
			editor.TokenText:        "#393a34",
			editor.TokenKeyword:     "#1e754f", // keyword, tag, markup.heading, constant.language
			editor.TokenType:        "#2e8f82", // support.type.primitive, entity.name.type
			editor.TokenFunction:    "#59873a", // entity.name.function, entity
			editor.TokenVariable:    "#b07d48", // variable identifier, entity.other.attribute-name
			editor.TokenProperty:    "#998418", // property, support
			editor.TokenConstant:    "#a65e2b", // constant, variable.language, support.constant
			editor.TokenNumber:      "#2f798a", // constant.numeric, number
			editor.TokenString:      "#b56959", // string, attribute.value
			editor.TokenEscape:      "#bda437", // constant.character.escape
			editor.TokenRegexp:      "#ab5e3f", // source.regexp
			editor.TokenComment:     "#a0ada0",
			editor.TokenOperator:    "#ab5959", // keyword.operator, storage
			editor.TokenPunctuation: "#999999", // delimiter.bracket, delimiter
			editor.TokenTag:         "#1e754f", // entity.name.tag
			editor.TokenAttribute:   "#b07d48", // entity.other.attribute-name
			editor.TokenMeta:        "#b07d48", // 装饰器/注解按标识符着色
			editor.TokenHeading:     "#1c6b48", // markup.heading
			editor.TokenEmphasis:    "#393a34",
			editor.TokenStrong:      "#393a34",
			editor.TokenLink:        "#393a3490", // markup.underline.link
			editor.TokenCode:        "#1c6b48",   // markup.raw
			editor.TokenInserted:    "#22863a",   // markup.inserted
			editor.TokenDeleted:     "#b31d28",   // markup.deleted, invalid
			editor.TokenInvalid:     "#b31d28",
		}),
	}
}

// githubPreset 是 GitHub Dark Default / Light Default 配色方案。
func githubPreset() codeThemePreset {
	return codeThemePreset{
		id:    "github",
		label: "GitHub",
		dark:  githubVariant(true),
		light: githubVariant(false),
	}
}

func githubVariant(dark bool) codeThemeVariant {
	if dark {
		return codeThemeVariant{
			bg:               ui.Hex("#0d1117"),
			text:             ui.Hex("#e6edf3"),
			lineNumber:       ui.Hex("#6e7681"),
			activeLineNumber: ui.Hex("#e6edf3"),
			activeLine:       ui.Hex("#161b22"),
			selection:        ui.Hex("#388bfd").Alpha(0.32),
			cursor:           ui.Hex("#58a6ff"),
			indentGuide:      ui.Hex("#ffffff").Alpha(0.08),
			tokens: codeThemeTokens(map[editor.TokenKind]string{
				editor.TokenText:        "#e6edf3",
				editor.TokenKeyword:     "#ff7b72",
				editor.TokenType:        "#ffa657",
				editor.TokenFunction:    "#d2a8ff",
				editor.TokenVariable:    "#ffa657",
				editor.TokenProperty:    "#79c0ff",
				editor.TokenConstant:    "#79c0ff",
				editor.TokenNumber:      "#79c0ff",
				editor.TokenString:      "#a5d6ff",
				editor.TokenEscape:      "#79c0ff",
				editor.TokenRegexp:      "#7ee787",
				editor.TokenComment:     "#8b949e",
				editor.TokenOperator:    "#ff7b72",
				editor.TokenPunctuation: "#8b949e",
				editor.TokenTag:         "#7ee787",
				editor.TokenAttribute:   "#79c0ff",
				editor.TokenMeta:        "#d2a8ff",
				editor.TokenHeading:     "#79c0ff",
				editor.TokenEmphasis:    "#e6edf3",
				editor.TokenStrong:      "#e6edf3",
				editor.TokenLink:        "#a5d6ff",
				editor.TokenCode:        "#79c0ff",
				editor.TokenInserted:    "#aff5b4",
				editor.TokenDeleted:     "#ffdcd7",
				editor.TokenInvalid:     "#f85149",
			}),
		}
	}
	return codeThemeVariant{
		bg:               ui.Hex("#ffffff"),
		text:             ui.Hex("#1f2328"),
		lineNumber:       ui.Hex("#8c959f"),
		activeLineNumber: ui.Hex("#1f2328"),
		activeLine:       ui.Hex("#f6f8fa"),
		selection:        ui.Hex("#0969da").Alpha(0.20),
		cursor:           ui.Hex("#0969da"),
		indentGuide:      ui.Hex("#000000").Alpha(0.08),
		tokens: codeThemeTokens(map[editor.TokenKind]string{
			editor.TokenText:        "#1f2328",
			editor.TokenKeyword:     "#cf222e",
			editor.TokenType:        "#953800",
			editor.TokenFunction:    "#8250df",
			editor.TokenVariable:    "#953800",
			editor.TokenProperty:    "#0550ae",
			editor.TokenConstant:    "#0550ae",
			editor.TokenNumber:      "#0550ae",
			editor.TokenString:      "#0a3069",
			editor.TokenEscape:      "#0550ae",
			editor.TokenRegexp:      "#116329",
			editor.TokenComment:     "#6e7781",
			editor.TokenOperator:    "#cf222e",
			editor.TokenPunctuation: "#57606a",
			editor.TokenTag:         "#116329",
			editor.TokenAttribute:   "#0550ae",
			editor.TokenMeta:        "#8250df",
			editor.TokenHeading:     "#0550ae",
			editor.TokenEmphasis:    "#1f2328",
			editor.TokenStrong:      "#1f2328",
			editor.TokenLink:        "#0969da",
			editor.TokenCode:        "#0550ae",
			editor.TokenInserted:    "#116329",
			editor.TokenDeleted:     "#82071e",
			editor.TokenInvalid:     "#cf222e",
		}),
	}
}

// tokyoNightPreset 是 Tokyo Night / Tokyo Night Day 配色方案。
func tokyoNightPreset() codeThemePreset {
	return codeThemePreset{
		id:    "tokyonight",
		label: "Tokyo Night",
		dark:  tokyoNightVariant(true),
		light: tokyoNightVariant(false),
	}
}

func tokyoNightVariant(dark bool) codeThemeVariant {
	if dark {
		return codeThemeVariant{
			bg:               ui.Hex("#1a1b26"),
			text:             ui.Hex("#c0caf5"),
			lineNumber:       ui.Hex("#565f89"),
			activeLineNumber: ui.Hex("#a9b1d6"),
			activeLine:       ui.Hex("#24283b"),
			selection:        ui.Hex("#7aa2f7").Alpha(0.28),
			cursor:           ui.Hex("#7aa2f7"),
			indentGuide:      ui.Hex("#ffffff").Alpha(0.07),
			tokens: codeThemeTokens(map[editor.TokenKind]string{
				editor.TokenText:        "#c0caf5",
				editor.TokenKeyword:     "#bb9af7",
				editor.TokenType:        "#2ac3de",
				editor.TokenFunction:    "#7aa2f7",
				editor.TokenVariable:    "#c0caf5",
				editor.TokenProperty:    "#73daca",
				editor.TokenConstant:    "#ff9e64",
				editor.TokenNumber:      "#ff9e64",
				editor.TokenString:      "#9ece6a",
				editor.TokenEscape:      "#89ddff",
				editor.TokenRegexp:      "#b4f9f8",
				editor.TokenComment:     "#565f89",
				editor.TokenOperator:    "#89ddff",
				editor.TokenPunctuation: "#89ddff",
				editor.TokenTag:         "#f7768e",
				editor.TokenAttribute:   "#bb9af7",
				editor.TokenMeta:        "#7dcfff",
				editor.TokenHeading:     "#7aa2f7",
				editor.TokenEmphasis:    "#c0caf5",
				editor.TokenStrong:      "#c0caf5",
				editor.TokenLink:        "#73daca",
				editor.TokenCode:        "#9ece6a",
				editor.TokenInserted:    "#9ece6a",
				editor.TokenDeleted:     "#f7768e",
				editor.TokenInvalid:     "#db4b4b",
			}),
		}
	}
	return codeThemeVariant{
		bg:               ui.Hex("#e1e2e7"),
		text:             ui.Hex("#3760bf"),
		lineNumber:       ui.Hex("#8990b3"),
		activeLineNumber: ui.Hex("#3760bf"),
		activeLine:       ui.Hex("#d5d6db"),
		selection:        ui.Hex("#2e7de9").Alpha(0.22),
		cursor:           ui.Hex("#2e7de9"),
		indentGuide:      ui.Hex("#000000").Alpha(0.08),
		tokens: codeThemeTokens(map[editor.TokenKind]string{
			editor.TokenText:        "#3760bf",
			editor.TokenKeyword:     "#9854f1",
			editor.TokenType:        "#007197",
			editor.TokenFunction:    "#2e7de9",
			editor.TokenVariable:    "#3760bf",
			editor.TokenProperty:    "#118c74",
			editor.TokenConstant:    "#b15c00",
			editor.TokenNumber:      "#b15c00",
			editor.TokenString:      "#587539",
			editor.TokenEscape:      "#006a83",
			editor.TokenRegexp:      "#118c74",
			editor.TokenComment:     "#848cb5",
			editor.TokenOperator:    "#006a83",
			editor.TokenPunctuation: "#6172b0",
			editor.TokenTag:         "#f52a65",
			editor.TokenAttribute:   "#9854f1",
			editor.TokenMeta:        "#007197",
			editor.TokenHeading:     "#2e7de9",
			editor.TokenEmphasis:    "#3760bf",
			editor.TokenStrong:      "#3760bf",
			editor.TokenLink:        "#118c74",
			editor.TokenCode:        "#587539",
			editor.TokenInserted:    "#587539",
			editor.TokenDeleted:     "#f52a65",
			editor.TokenInvalid:     "#c64343",
		}),
	}
}

// catppuccinPreset 是 Catppuccin Mocha / Latte 配色方案。
func catppuccinPreset() codeThemePreset {
	return codeThemePreset{
		id:    "catppuccin",
		label: "Catppuccin",
		dark:  catppuccinVariant(true),
		light: catppuccinVariant(false),
	}
}

func catppuccinVariant(dark bool) codeThemeVariant {
	if dark {
		return codeThemeVariant{
			bg:               ui.Hex("#1e1e2e"),
			text:             ui.Hex("#cdd6f4"),
			lineNumber:       ui.Hex("#6c7086"),
			activeLineNumber: ui.Hex("#b4befe"),
			activeLine:       ui.Hex("#2a2b3d"),
			selection:        ui.Hex("#cba6f7").Alpha(0.26),
			cursor:           ui.Hex("#f5e0dc"),
			indentGuide:      ui.Hex("#ffffff").Alpha(0.07),
			tokens: codeThemeTokens(map[editor.TokenKind]string{
				editor.TokenText:        "#cdd6f4",
				editor.TokenKeyword:     "#cba6f7",
				editor.TokenType:        "#f9e2af",
				editor.TokenFunction:    "#89b4fa",
				editor.TokenVariable:    "#cdd6f4",
				editor.TokenProperty:    "#89dceb",
				editor.TokenConstant:    "#fab387",
				editor.TokenNumber:      "#fab387",
				editor.TokenString:      "#a6e3a1",
				editor.TokenEscape:      "#f5c2e7",
				editor.TokenRegexp:      "#f5c2e7",
				editor.TokenComment:     "#6c7086",
				editor.TokenOperator:    "#89dceb",
				editor.TokenPunctuation: "#9399b2",
				editor.TokenTag:         "#89b4fa",
				editor.TokenAttribute:   "#f9e2af",
				editor.TokenMeta:        "#f5c2e7",
				editor.TokenHeading:     "#89b4fa",
				editor.TokenEmphasis:    "#cdd6f4",
				editor.TokenStrong:      "#cdd6f4",
				editor.TokenLink:        "#89dceb",
				editor.TokenCode:        "#a6e3a1",
				editor.TokenInserted:    "#a6e3a1",
				editor.TokenDeleted:     "#f38ba8",
				editor.TokenInvalid:     "#f38ba8",
			}),
		}
	}
	return codeThemeVariant{
		bg:               ui.Hex("#eff1f5"),
		text:             ui.Hex("#4c4f69"),
		lineNumber:       ui.Hex("#8c8fa1"),
		activeLineNumber: ui.Hex("#7287fd"),
		activeLine:       ui.Hex("#e6e9ef"),
		selection:        ui.Hex("#8839ef").Alpha(0.18),
		cursor:           ui.Hex("#dc8a78"),
		indentGuide:      ui.Hex("#000000").Alpha(0.08),
		tokens: codeThemeTokens(map[editor.TokenKind]string{
			editor.TokenText:        "#4c4f69",
			editor.TokenKeyword:     "#8839ef",
			editor.TokenType:        "#df8e1d",
			editor.TokenFunction:    "#1e66f5",
			editor.TokenVariable:    "#4c4f69",
			editor.TokenProperty:    "#04a5e5",
			editor.TokenConstant:    "#fe640b",
			editor.TokenNumber:      "#fe640b",
			editor.TokenString:      "#40a02b",
			editor.TokenEscape:      "#ea76cb",
			editor.TokenRegexp:      "#ea76cb",
			editor.TokenComment:     "#8c8fa1",
			editor.TokenOperator:    "#04a5e5",
			editor.TokenPunctuation: "#7c7f93",
			editor.TokenTag:         "#1e66f5",
			editor.TokenAttribute:   "#df8e1d",
			editor.TokenMeta:        "#ea76cb",
			editor.TokenHeading:     "#1e66f5",
			editor.TokenEmphasis:    "#4c4f69",
			editor.TokenStrong:      "#4c4f69",
			editor.TokenLink:        "#04a5e5",
			editor.TokenCode:        "#40a02b",
			editor.TokenInserted:    "#40a02b",
			editor.TokenDeleted:     "#d20f39",
			editor.TokenInvalid:     "#d20f39",
		}),
	}
}
