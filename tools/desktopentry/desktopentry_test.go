package desktopentry

import (
	"strings"
	"testing"
)

func TestEscape(t *testing.T) {
	for _, test := range []struct{ in, want string }{
		{"plain", "plain"},
		{`a\b`, `a\\b`},
		{"two\nlines", `two\nlines`},
		{"tab\tcr\r", `tab\tcr\r`},
		{" lead", `\slead`},
		{"in side", "in side"},
		{"a;b", "a;b"},
	} {
		if got := Escape(test.in); got != test.want {
			t.Errorf("Escape(%q) = %q, want %q", test.in, got, test.want)
		}
	}
}

func TestEscapeList(t *testing.T) {
	for _, test := range []struct {
		in   []string
		want string
	}{
		{nil, ""},
		{[]string{"Utility"}, "Utility;"},
		{[]string{"a", "b"}, "a;b;"},
		{[]string{"semi;colon", `back\slash`}, `semi\;colon;back\\slash;`},
	} {
		if got := EscapeList(test.in); got != test.want {
			t.Errorf("EscapeList(%q) = %q, want %q", test.in, got, test.want)
		}
	}
}

func TestQuoteExec(t *testing.T) {
	for _, test := range []struct{ in, want string }{
		{"/usr/bin/app", "/usr/bin/app"},
		{"app", "app"},
		{"/home/a b/bin/app", `"/home/a b/bin/app"`},
		{`/x/$y`, `"/x/\$y"`},
		{`/x/"y`, `"/x/\"y"`},
	} {
		if got := QuoteExec(test.in); got != test.want {
			t.Errorf("QuoteExec(%q) = %q, want %q", test.in, got, test.want)
		}
	}
	// Through the file the backslash is doubled again, as the spec says.
	data, err := Entry{Name: "N", Exec: QuoteExec(`/x/$y z`)}.Bytes()
	if err != nil || !strings.Contains(string(data), `Exec="/x/\\$y z"`+"\n") {
		t.Errorf("%v\n%s", err, data)
	}
}

func TestEntryBytes(t *testing.T) {
	data, err := Entry{
		Name: "Fixture Notes", Comment: "Takes notes;\nsecond line", Exec: "fixture-notes", Icon: "fixture-notes",
		Categories: []string{"Utility"}, Keywords: []string{"notes", "a;b"}, StartupWMClass: "fixture-notes",
	}.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	want := "[Desktop Entry]\nType=Application\nVersion=1.0\nName=Fixture Notes\nComment=Takes notes;\\nsecond line\n" +
		"Exec=fixture-notes\nIcon=fixture-notes\nTerminal=false\nCategories=Utility;\nKeywords=notes;a\\;b;\nStartupWMClass=fixture-notes\n"
	if string(data) != want {
		t.Errorf("got\n%s\nwant\n%s", data, want)
	}

	minimal, err := Entry{Name: "N", Exec: "n"}.Bytes()
	if err != nil || string(minimal) != "[Desktop Entry]\nType=Application\nVersion=1.0\nName=N\nExec=n\nTerminal=false\n" {
		t.Errorf("minimal entry: %v\n%s", err, minimal)
	}
}

func TestEntryRejects(t *testing.T) {
	for _, entry := range []Entry{{Exec: "x"}, {Name: "x"}, {Name: "a\x01b", Exec: "x"}, {Name: "x", Exec: "x", Keywords: []string{"\x1b"}}} {
		if _, err := entry.Bytes(); err == nil {
			t.Errorf("%+v was accepted", entry)
		}
	}
}

func TestLocalizedDesktopEntry(t *testing.T) {
	entry := Entry{
		Name: "Notes", Comment: "Take notes", Keywords: []string{"text"}, Exec: "notes",
		Locales: Locales{
			"de_DE.UTF-8": {Name: "Notizen"},
			"zh_CN":       {Name: "笔记", Comment: "写笔记", Keywords: []string{"文字", "a;b"}},
			"fr":          {Comment: "Écrire\nune note"},
			"sr@Latn":     {Name: `A\B`},
		},
	}
	data, err := entry.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	want := `Name[de_DE.UTF-8]=Notizen
Comment[fr]=Écrire\nune note
Name[sr@Latn]=A\\B
Name[zh_CN]=笔记
Comment[zh_CN]=写笔记
Keywords[zh_CN]=文字;a\;b;
`
	if !strings.Contains(string(data), want) {
		t.Errorf("localized keys in locale order:\n%s\nwant\n%s", data, want)
	}
}

func TestLocalizedKeysRequireValidLocalesAndDefaults(t *testing.T) {
	for _, locale := range []string{"", "zh-CN", "de]", "en]\nExec=other\nName[fr", "us@", "fra_FR."} {
		entry := Entry{Name: "Notes", Exec: "notes", Locales: Locales{locale: {Name: "N"}}}
		if _, err := entry.Bytes(); err == nil {
			t.Errorf("accepted locale %q", locale)
		}
	}
	for _, text := range []Localization{{Comment: "Bonjour"}, {Keywords: []string{"texte"}}, {Name: "bad\x01"}} {
		entry := Entry{Name: "Notes", Exec: "notes", Locales: Locales{"fr": text}}
		if _, err := entry.Bytes(); err == nil {
			t.Errorf("accepted %+v", text)
		}
	}
}

func TestURLSchemesAddTheLinkFieldAndMimeTypes(t *testing.T) {
	data, err := Entry{Name: "N", Exec: "n", URLSchemes: []string{"ssh", "telnet"}}.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	want := "[Desktop Entry]\nType=Application\nVersion=1.0\nName=N\nExec=n %u\nTerminal=false\nMimeType=x-scheme-handler/ssh;x-scheme-handler/telnet;\n"
	if string(data) != want {
		t.Errorf("got\n%s\nwant\n%s", data, want)
	}
}
