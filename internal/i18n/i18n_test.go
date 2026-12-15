package i18n

import "testing"

func TestTableIsWellFormed(t *testing.T) {
	// The Go map literal itself rejects duplicate keys, so this checks the
	// values: every key is a non-empty English string and every Chinese
	// value is non-empty and actually differs from its key.
	for k, v := range zh {
		if k == "" {
			t.Error("empty key")
		}
		if v == "" {
			t.Errorf("%q has an empty translation", k)
		}
		if v == k {
			t.Errorf("%q translates to itself", k)
		}
	}
}

func TestT(t *testing.T) {
	old := Lang
	defer func() { Lang = old }()

	Lang = "zh"
	if got := T("New Notebook"); got != "新建笔记本" {
		t.Errorf("T(New Notebook) = %q", got)
	}
	if got := T("no such key"); got != "no such key" {
		t.Errorf("unknown key: %q", got)
	}
	if got := Tf("Get xynote %s…", "0.7.0"); got != "获取 xynote 0.7.0…" {
		t.Errorf("Tf = %q", got)
	}

	Lang = "en"
	if got := T("New Notebook"); got != "New Notebook" {
		t.Errorf("English: %q", got)
	}
	if Has("New Notebook") {
		t.Error("Has in English")
	}
	Lang = "zh"
	if !Has("New Notebook") || Has("no such key") {
		t.Error("Has")
	}
}
