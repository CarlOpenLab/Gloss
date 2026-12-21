package store

import (
	"testing"

	"github.com/CarlOpenLab/Gloss/internal/llm"
)

// TestConfigReturnsIndependentSlice 是 25848f9 那条数据竞争的属性版本：
// Config() 给出的 Providers 必须是独立的一份。设置对话框逐键编辑这个副本，
// 改它不能穿透到 store 里的活配置 —— 否则「取消」拦不住，还会和后台
// json.Marshal 构成数据竞争。举一个例子不够：切片长度 0/1/n 都得成立。
func TestConfigReturnsIndependentSlice(t *testing.T) {
	t.Parallel()
	for _, n := range []int{0, 1, 2, 8} {
		providers := make([]llm.Provider, n)
		for i := range providers {
			providers[i] = llm.Provider{
				Name: "p" + string(rune('a'+i)), Type: "anthropic",
				BaseURL: "https://example.com/" + string(rune('a'+i)),
				APIKey:  "sk-" + string(rune('a'+i)), Model: "m" + string(rune('a'+i)),
			}
		}
		s := Open(t.TempDir())
		s.SetConfig(Config{Providers: providers, Active: 0, CodeSize: 13})

		got := s.Config()
		// 空切片经 append([]T(nil), empty...) 会变成 nil —— 比较长度和元素，
		// 不比较 nil 与非 nil 空切片的同一性。
		if len(got.Providers) != len(providers) {
			t.Fatalf("n=%d: Config() 没拿到原值", n)
		}
		for i := range providers {
			if got.Providers[i] != providers[i] {
				t.Fatalf("n=%d: Config() 第 %d 项没拿到原值", n, i)
			}
		}
		// 改副本的每一个元素、追加、删头 —— 都不能动到 store。
		for i := range got.Providers {
			got.Providers[i].Name = "MUTATED"
			got.Providers[i].APIKey = "MUTATED"
		}
		got.Providers = append(got.Providers, llm.Provider{Name: "extra"})
		if n > 0 {
			got.Providers = got.Providers[1:]
		}
		got.Active = 99
		got.CodeSize = 999

		want := s.Config()
		leaked := len(want.Providers) != len(providers)
		for i := 0; !leaked && i < len(providers); i++ {
			leaked = want.Providers[i] != providers[i]
		}
		if leaked || want.Active != 0 || want.CodeSize != 13 {
			t.Fatalf("n=%d: 改 Config() 的返回值穿透到了 store: %+v", n, want)
		}
	}
}
