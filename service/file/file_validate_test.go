package file

import (
	"strings"
	"testing"
)

func TestValidateFileName(t *testing.T) {
	valid := []string{"a.txt", "中文 文件名.pdf", ".hidden", "a..b", strings.Repeat("a", 255)}
	for _, name := range valid {
		if err := ValidateFileName(name); err != nil {
			t.Errorf("expected %q valid, got %v", name, err)
		}
	}
	invalid := []string{"", ".", "..", "a/b", `a\b`, "a\x00b", "a\nb", "a\rb", "a\x7fb", strings.Repeat("a", 256), string([]byte{0xff, 0xfe})}
	for _, name := range invalid {
		if err := ValidateFileName(name); err == nil {
			t.Errorf("expected %q invalid", name)
		}
	}
}
