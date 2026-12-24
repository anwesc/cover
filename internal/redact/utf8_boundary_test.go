package redact

import (
	"testing"
	"unicode/utf8"
)

// 每一个可能的保留长度都要同时保护字符边界和跨片段占位符。
// 中文、组合标记、四字节字符和真实形状的占位符均以合法 UTF-8 喂入。
func TestLocalUTF8Cut(t *testing.T) {
	for _, alias := range []string{"alpha_123", "⟦RG:12345678⟧"} {
		snap := restorationSnapshot{matcher: newLiteralMatcher([]string{alias}, func(int) bool { return false }), maxFakeLen: len(alias)}
		for _, text := range []string{"中文", "A𠀀", "é", "输入值：" + alias + "校验", "e\u0301测试", "🙂"} {
			// ASCII 后缀使初始切点遍历字符串中的每一个字节。
			for k := 0; k <= len(text); k++ {
				full := []byte(text + "01234567890123456789")
				if k+len(alias) > len(full) || !utf8.Valid(full[:k+len(alias)]) {
					continue
				}
				input := full[:k+len(alias)]
				cut := snap.safeCut(input)
				if cut < 0 || cut > k || !utf8.Valid(input[:cut]) || !utf8.Valid(input[cut:]) {
					t.Fatalf("input=%q initial=%d cut=%d", input, k, cut)
				}
				if text == "输入值："+alias+"校验" && cut > len("输入值：") && cut < len("输入值：")+len(alias) {
					t.Fatal("cut split an alias")
				}
			}
		}
	}
}
