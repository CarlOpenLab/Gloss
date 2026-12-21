package gitrepo

import (
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// 属性测试盯的是「所有输入都成立」的不变量，不是又举一个例子。
// 下面几个属性对应历史上真实修过的 bug：路径逃逸（9bb8fee）、
// 写文件抹掉权限位（79734ff）、worktree 路径形态（本轮修的 worktrees.go）。

// TestWorktreePathNeverEscapes 穷举一批对抗性路径：只要 worktreePath 接受了，
// 结果就必须落在仓库里。空串、绝对路径、盘符、前导分隔符、`..`、反斜杠
// 全都混进去 —— 9bb8fee 漏的正是 Windows 上 "/etc/hosts" 这种没有盘符的
// 绝对路径：IsAbs 不认，字面拼进仓库就成了 Root\etc\hosts。
func TestWorktreePathNeverEscapes(t *testing.T) {
	t.Parallel()
	r := &Repo{Root: t.TempDir()}
	prefixes := []string{
		"", ".", "./", "..", "../", "../../", "a", "a/b", "a\\b",
		"/", "\\", "/etc", "\\etc", "//server",
		"C:", "C:/", "C:\\", "C:/windows",
		"a/../", "a/../../", "a\\..\\", "a/./b",
	}
	suffixes := []string{
		"", "x", "x/y", "x\\y", "..", "../x", "/x", "\\x",
		"x/../../y", "x\\..\\..\\y", ".hidden", "x y",
	}
	rng := rand.New(rand.NewSource(0x5EED))
	for i := 0; i < 4000; i++ {
		p := prefixes[rng.Intn(len(prefixes))] + suffixes[rng.Intn(len(suffixes))]
		full, err := r.worktreePath(p)
		if err != nil {
			continue // 拒绝是合法结果
		}
		if !filepath.IsAbs(full) {
			t.Fatalf("接受 %q 但结果 %q 不是绝对路径", p, full)
		}
		rel, err := filepath.Rel(r.Root, full)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			t.Fatalf("接受 %q 但结果 %q 跑出仓库（rel=%q, err=%v）", p, full, rel, err)
		}
		// 反属性：以上任何一种「从仓库外开始」的形态都必须被拒绝。
		if strings.HasPrefix(p, "/") || strings.HasPrefix(p, "\\") || filepath.IsAbs(p) {
			t.Fatalf("绝对/前导分隔符路径 %q 本该被拒绝", p)
		}
	}
}

// TestWriteContentsPreservesModeForEveryPerm 把 8 种权限位全走一遍。
// 现有 TestWriteContentsKeepsExistingMode 只量了 0755 一种；属性要求的是
// 任意已有权限都原样保留（那才是「不擅自改动」的完整含义）。
func TestWriteContentsPreservesModeForEveryPerm(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("Windows 没有 Unix 权限位，Stat 永远报 666")
	}
	r := &Repo{Root: t.TempDir()}
	for _, mode := range []os.FileMode{
		0o000, 0o400, 0o600, 0o644, 0o666, 0o700, 0o755, 0o777,
	} {
		name := "m" + strconv.FormatUint(uint64(mode), 8)
		full := filepath.Join(r.Root, name)
		if err := os.WriteFile(full, []byte("old"), mode); err != nil {
			t.Fatal(err)
		}
		// 000 模式下写不进去，先开回来再断言 —— 我们测的是 WriteContents
		// 保不保留权限，不是测它能不能突破只读限制。
		if mode&0o200 == 0 {
			if err := os.Chmod(full, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte("old"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(full, mode); err != nil {
				t.Fatal(err)
			}
		}
		if err := r.WriteContents(name, []byte("new")); err != nil {
			t.Fatalf("mode %o: WriteContents: %v", mode, err)
		}
		info, err := os.Stat(full)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != mode {
			t.Errorf("mode %o: 写后权限 = %o，want %o", mode, got, mode)
		}
		data, err := os.ReadFile(full)
		if err != nil || string(data) != "new" {
			t.Errorf("mode %o: 内容 = %q, err=%v", mode, data, err)
		}
	}
}

// FuzzParseWorktrees 把 git worktree 的原始输出当任意字节串喂进去。
// 不变量：永不 panic；Path 非空才有记录；只有第一条是 Main；每条记录的
// 路径是本机的形态（Windows 上不残留正斜杠）。
func FuzzParseWorktrees(f *testing.F) {
	f.Add("worktree /repo\nHEAD abc\nbranch refs/heads/main\n\n")
	f.Add("worktree C:/Users/me/proj\x00HEAD abc\x00branch refs/heads/main\x00\x00")
	f.Add("worktree /a\x00\x00worktree /b\x00bare\x00\x00")
	f.Add("")
	f.Add("\x00\x00\x00")
	f.Fuzz(func(t *testing.T, out string) {
		entries := parseWorktrees(out)
		mains := 0
		for i, e := range entries {
			if e.Path == "" {
				t.Fatalf("第 %d 条记录 Path 为空", i)
			}
			if e.Main {
				mains++
				if i != 0 {
					t.Fatalf("第 %d 条记录被标 Main，但 Main 只能是第一条", i)
				}
			}
			if strings.Contains(e.Path, "/") && filepath.Separator == '\\' {
				t.Fatalf("路径 %q 残留正斜杠（本机分隔符是 %q）", e.Path, filepath.Separator)
			}
		}
		if mains > 1 {
			t.Fatalf("有 %d 条记录标了 Main", mains)
		}
		if len(entries) > 0 && !entries[0].Main {
			t.Fatal("第一条记录必须是 Main")
		}
	})
}
