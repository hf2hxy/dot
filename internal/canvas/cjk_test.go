package canvas

import "testing"

// Chinese text shapes with the embedded Chinese face: directly, and as a
// fallback for the built-in fonts (so 中文 interface text isn't tofu boxes).
func TestCJKShapesWithFallback(t *testing.T) {
	direct, _ := measureText("霞鹜文楷", 20, "新建笔记本")
	if direct < 40 {
		t.Fatalf("Chinese family width %v — likely tofu boxes", direct)
	}
	fallback, _ := measureText("Sans", 20, "新建笔记本")
	if fallback < 40 {
		t.Fatalf("fallback width %v — likely tofu boxes", fallback)
	}
	if fallback != direct {
		t.Logf("fallback width %v vs direct %v", fallback, direct)
	}
}
