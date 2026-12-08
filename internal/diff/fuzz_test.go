package diff

import (
	"strings"
	"testing"
)

// FuzzParse 把整段 git diff 输出当任意字节串喂给 Parse。不变量：
// 永不 panic；每个 FileDiff 至少有一个路径；每个 hunk 的增删行数非负、
// 起行号非负；重复解析同一段输入给出相同结果（纯函数）。
func FuzzParse(f *testing.F) {
	f.Add("")
	f.Add("diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -1,2 +1,2 @@\n-a\n+b\n c\n")
	f.Add("@@ -0,0 +1 @@\n+hello\n")
	f.Add("diff --git a/a b/a\nnew file mode 100644\nBinary files differ\n")
	f.Add("@@ -999999999999999999999,0 +1 @@\n+x\n")
	f.Add(strings.Repeat("diff --git a/x b/x\n@@ -1,1 +1,1 @@\n-a\n+b\n", 20))
	f.Fuzz(func(t *testing.T, raw string) {
		got := Parse(raw)
		for i, fd := range got {
			if fd.OldPath == "" && fd.NewPath == "" {
				t.Fatalf("第 %d 个文件没有路径", i)
			}
			if fd.AddCount < 0 || fd.DelCount < 0 {
				t.Fatalf("第 %d 个文件计数为负：+%d -%d", i, fd.AddCount, fd.DelCount)
			}
			for j, h := range fd.Hunks {
				if h.OldStart < 0 || h.NewStart < 0 || h.OldLines < 0 || h.NewLines < 0 {
					t.Fatalf("第 %d 个文件第 %d 个 hunk 行号为负: %+v", i, j, h)
				}
			}
		}
		// 纯函数：同输入同输出。
		again := Parse(raw)
		if len(got) != len(again) {
			t.Fatalf("两次解析长度不同：%d vs %d", len(got), len(again))
		}
		for i := range got {
			if got[i].OldPath != again[i].OldPath || got[i].NewPath != again[i].NewPath ||
				got[i].AddCount != again[i].AddCount || got[i].DelCount != again[i].DelCount ||
				len(got[i].Hunks) != len(again[i].Hunks) {
				t.Fatalf("第 %d 个文件两次解析结果不同", i)
			}
		}
	})
}
