package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 属性：scanWsFiles 的三道上限必须真的封顶，并且 truncated 如实反映「没扫完」。
// b0cc475 修的就是这道属性 —— 上限原来数的是「扫出内容的文件」，二进制仓库
// 会把每个文件不漏地读一遍再跳过，5000 的上限形同虚设。
func TestScanWsFilesRespectsWalkLimit(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	// 多造一些文件，确保能越过 wsSearchMaxScan。
	paths := make([]string, 0, wsSearchMaxScan+64)
	for i := 0; i < wsSearchMaxScan+64; i++ {
		name := fmt.Sprintf("f%05d.txt", i) // 字母序，和扫描顺序一致
		var data []byte
		if i%3 == 0 {
			// 二进制：含 NUL，looksBinary 跳过，但「走过」仍要计数。
			data = []byte("needle\x00binary")
		} else if i%7 == 0 {
			data = []byte("needle in a haystack\n")
		} else {
			data = []byte("nothing here\n")
		}
		if err := os.WriteFile(filepath.Join(root, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, name)
	}

	hits, fileCount, truncated := scanWsFiles(t.Context(), root, paths, "Needle", nil, nil)
	if !truncated {
		t.Fatal("文件数超过 wsSearchMaxScan，truncated 必须为 true")
	}
	if len(hits) > wsSearchMaxHits {
		t.Fatalf("命中条数 %d 超过上限 %d", len(hits), wsSearchMaxHits)
	}
	if fileCount > wsSearchMaxFiles {
		t.Fatalf("命中文件数 %d 超过上限 %d", fileCount, wsSearchMaxFiles)
	}
	// 每条命中都必须真的含查询串（不分大小写），且行号从 1 起。
	for _, h := range hits {
		if !strings.Contains(strings.ToLower(h.Text), "needle") {
			t.Fatalf("命中 %q 不含查询串", h.Text)
		}
		if h.Line < 1 {
			t.Fatalf("行号 %d 不是从 1 起算", h.Line)
		}
	}
	// 反属性：文件数在上限内、命中也没顶到上限时，必须如实报没截断。
	small := paths[:5]
	hits, _, truncated = scanWsFiles(t.Context(), root, small, "Needle", nil, nil)
	if truncated {
		t.Fatal("少量文件不该报 truncated")
	}
	for _, h := range hits {
		if !strings.Contains(strings.ToLower(h.Text), "needle") {
			t.Fatalf("命中 %q 不含查询串", h.Text)
		}
	}
	// 空查询：不扫、不报截断。
	if _, _, truncated := scanWsFiles(t.Context(), root, paths, "", nil, nil); truncated {
		t.Fatal("空查询不该报 truncated")
	}
}
