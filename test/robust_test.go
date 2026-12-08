package treeblood_test

import (
	"encoding/xml"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/wyatt915/treeblood"
)

// wellFormed reports whether s is XML a strict parser accepts, with the
// named references of HTML (which the converter writes, e.g. &nbsp;).
func wellFormed(s string) error {
	d := xml.NewDecoder(strings.NewReader(s))
	d.Entity = xml.HTMLEntity
	for {
		if _, err := d.Token(); err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
	}
}

// within runs f and fails the test if it does not return in time.
func within(t *testing.T, d time.Duration, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); f() }()
	select {
	case <-done:
	case <-time.After(d):
		t.Fatalf("no result after %v", d)
	}
}

func TestOutputIsWellFormed(t *testing.T) {
	for _, tex := range []string{
		`\begin{matrix}a&b\\c&d\end{matrix}`,
		`\text{x & y}`, `\text{<b>}`, `a\&b`, `a<b>c`,
		`\color{red"}x`, `\textcolor{a"b}{x}`, "a\x00b", "a\xffb",
		`\begin{cases}1&x\\0&y\end{cases}`,
	} {
		out, err := treeblood.InlineStyle(tex, nil)
		if err != nil {
			t.Errorf("%q: %v", tex, err)
			continue
		}
		if err := wellFormed(out); err != nil {
			t.Errorf("%q: not well-formed: %v\n%s", tex, err, out)
		}
	}
}

func TestEscapingKeepsTheSource(t *testing.T) {
	out, err := treeblood.InlineStyle(`a<b & c`, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `a&lt;b &amp; c</annotation>`) {
		t.Errorf("annotation does not hold the escaped source:\n%s", out)
	}
}

// A token buffer that was not moved past the end of its input made the
// parser loop for ever.
func TestUnclosedGroupInEnvironmentDoesNotHang(t *testing.T) {
	within(t, 5*time.Second, func() {
		treeblood.InlineStyle(`\begin{pmatrix}\color\k{\end{pmatrix}}`, nil)
	})
}

func TestDeepNestingIsCutOff(t *testing.T) {
	for _, open := range []string{`\frac{1}{`, `x^{`, `{`, `\left(`} {
		closer := "}"
		if open == `\left(` {
			closer = `\right)`
		}
		tex := strings.Repeat(open, 20000) + "x" + strings.Repeat(closer, 20000)
		within(t, 5*time.Second, func() {
			out, _ := treeblood.InlineStyle(tex, nil)
			if len(out) > 20<<20 {
				t.Errorf("%q: %d bytes of output", open, len(out))
			}
		})
	}
}

func TestMacroBombIsRefused(t *testing.T) {
	macros := map[string]string{"z": "x"}
	prev := "z"
	for _, n := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l", "m", "n", "o", "p", "q", "r", "s", "t"} {
		macros[n] = `\` + prev + `\` + prev
		prev = n
	}
	within(t, 10*time.Second, func() {
		_, err := treeblood.InlineStyle(`\t`, macros)
		if err == nil {
			t.Error("a macro that expands to a million tokens was accepted")
		}
	})
}

func TestBadMacroArgumentDoesNotPrint(t *testing.T) {
	out, err := treeblood.InlineStyle(`\a{x}`, map[string]string{"a": `#9`})
	if err == nil || !strings.Contains(out, "merror") {
		t.Errorf("got %v, %q", err, out)
	}
}
