package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const vetPage = `package main

import "github.com/vivaui/viva/ui"

type item struct {
	ID   int
	Name string
	Done bool
}

type model struct {
	items []item
	open  bool
}

func (m *model) page() {
	for _, it := range m.items {
		ui.Checkbox(&it.Done, it.Name) // a copy: works, not reported
		ui.Button("Delete")            // the same label in every row, no Key
	}
	for i := range m.items {
		it := &m.items[i]
		ui.KeyInt(it.ID)
		ui.Row().Children(func() {
			ui.Button("Delete") // keyed
		})
	}
	for _, label := range []string{"A", "B"} {
		ui.Button(label) // the labels differ
	}
	for range 2 {
		// viva:ignore unkeyed-button
		ui.Button("Same")
	}
	ui.Modal(&m.open, "Title", ui.ModalSpec{}, nil, nil)
	ui.Part("note")
	ui.Text("Note") // a Text takes no name
	ui.Part("aside")
	ui.Row().Children(func() {
		ui.Text("Aside") // the Row is named
	})
}

func main() { _ = (&model{}).page }
`

func TestVetFindsPageMistakes(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a module")
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	sum, err := os.ReadFile(filepath.Join(root, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	write("go.mod", "module page\n\ngo 1.26\n\nrequire github.com/vivaui/viva v0.0.0\n\nreplace github.com/vivaui/viva => "+root+"\n")
	write("go.sum", string(sum))
	write("main.go", vetPage)
	t.Setenv("GOFLAGS", "-mod=mod")
	t.Setenv("GOWORK", "off")

	findings, err := vetPackages(directory, []string{"./..."})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, finding := range findings {
		got = append(got, finding.check+"@"+strconv.Itoa(finding.pos.Line))
	}
	want := []string{"unkeyed-button@19", "named-leaf@37"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("findings = %v, want %v", got, want)
	}
}

const vetMemoPage = `package main

import "github.com/vivaui/viva/ui"

type item struct {
	ID   int
	Name string
	Done bool
}

type model struct {
	items *item
	open  bool
}

func (m *model) page() {
	ui.MemoOn(m.open, func() { // want memo-value: m.items.Name
		ui.Text(m.items.Name)
	})
	ui.MemoOn(m.items, func() {
		ui.Text(m.items.Name) // the whole row
	})
	ui.MemoOn(*m.items, func() {
		ui.Text(m.items.Name) // the row itself
	})
	ui.MemoOn(m.items.Name, func() {
		ui.Text(m.items.Name) // the exact field
	})
	ui.MemoOn(m.items.Name, func() { // want memo-value: m.items.Done
		ui.Textf("%v", m.items.Done)
	})
	ui.MemoOn(m.items.Name, func() { // want memo-value: m.open
		ui.Textf("%v", m.open)
	})
	// viva:ignore memo-value
	ui.MemoOn(m.open, func() {
		ui.Text(m.items.Name) // ignored
	})
}

func main() { _ = (&model{}).page }
`

func TestVetFindsMemoValueMistakes(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a module")
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	sum, err := os.ReadFile(filepath.Join(root, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	write("go.mod", "module page\n\ngo 1.26\n\nrequire github.com/vivaui/viva v0.0.0\n\nreplace github.com/vivaui/viva => "+root+"\n")
	write("go.sum", string(sum))
	write("main.go", vetMemoPage)
	t.Setenv("GOFLAGS", "-mod=mod")
	t.Setenv("GOWORK", "off")

	findings, err := vetPackages(directory, []string{"./..."})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, finding := range findings {
		got = append(got, finding.check+"@"+strconv.Itoa(finding.pos.Line))
	}
	var want []string
	for i, line := range strings.Split(vetMemoPage, "\n") {
		if strings.Contains(line, "// want memo-value") {
			want = append(want, "memo-value@"+strconv.Itoa(i+1))
		}
	}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("findings = %v, want %v", got, want)
	}
}

const vetLifetimePage = `package main

import "github.com/vivaui/viva/ui"

type holder struct {
	box   ui.Box   // want kept-context
	boxes []ui.Box // want kept-context
}

var global ui.Box // want kept-context

func (h *holder) page() {
	box := h.box
	go func() { _ = box }() // want kept-context
	go use(box)             // want kept-context
}

func use(ui.Box) {}
`

func TestVetFindsKeptPaintValues(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a module")
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	sum, err := os.ReadFile(filepath.Join(root, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	write("go.mod", "module page\n\ngo 1.26\n\nrequire github.com/vivaui/viva v0.0.0\n\nreplace github.com/vivaui/viva => "+root+"\n")
	write("go.sum", string(sum))
	write("main.go", vetLifetimePage)
	t.Setenv("GOFLAGS", "-mod=mod")
	t.Setenv("GOWORK", "off")

	findings, err := vetPackages(directory, []string{"./..."})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, finding := range findings {
		got = append(got, finding.check+"@"+strconv.Itoa(finding.pos.Line))
	}
	var want []string
	for i, line := range strings.Split(vetLifetimePage, "\n") {
		if strings.Contains(line, "// want kept-context") {
			want = append(want, "kept-context@"+strconv.Itoa(i+1))
		}
	}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("findings = %v, want %v", got, want)
	}
}

const vetDeliveryPage = `package main

import (
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

func page() { ui.Text("x") }

func main() {
	var delivery app.Delivery
	delivery.Post(func() {}) // want post-result
	go delivery.Post(func() {}) // want post-result
	if !delivery.Post(func() {}) {
		return
	}
	_ = delivery.Post(func() {})
	defer delivery.Post(func() {}) // want post-result
	var application app.Application
	application.Delivery().Post(func() {}) // want post-result
	_ = page
}
`

func TestVetFindsUncheckedPostResults(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a module")
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	sum, err := os.ReadFile(filepath.Join(root, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	write("go.mod", "module page\n\ngo 1.26\n\nrequire github.com/vivaui/viva v0.0.0\n\nreplace github.com/vivaui/viva => "+root+"\n")
	write("go.sum", string(sum))
	write("main.go", vetDeliveryPage)
	t.Setenv("GOFLAGS", "-mod=mod")
	t.Setenv("GOWORK", "off")

	findings, err := vetPackages(directory, []string{"./..."})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, finding := range findings {
		got = append(got, finding.check+"@"+strconv.Itoa(finding.pos.Line))
	}
	want := []string{"post-result@12", "post-result@13", "post-result@18", "post-result@20"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("findings = %v, want %v", got, want)
	}
}
