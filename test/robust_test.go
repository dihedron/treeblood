package treeblood_test

import (
	"encoding/xml"
	"io"
	"regexp"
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

// TestSingleTokenArguments: TeX takes one token as an argument, so \frac12
// is \frac{1}{2}, and a number that ends an argument list is not cut.
func TestSingleTokenArguments(t *testing.T) {
	p := treeblood.NewDocument(nil, false)
	same := func(a, b string) {
		t.Helper()
		x, err1 := p.TextStyle(a)
		y, err2 := p.TextStyle(b)
		cut := regexp.MustCompile(`(?s)<annotation.*?</annotation>`) // the source differs
		x, y = cut.ReplaceAllString(x, ""), cut.ReplaceAllString(y, "")
		if err1 != nil || err2 != nil || compareXML(x, y) != nil || strings.Contains(x, "merror") {
			t.Errorf("%s and %s differ:\n%s\n%s", a, b, x, y)
		}
	}
	same(`\frac12`, `\frac{1}{2}`)
	same(`\frac 12`, `\frac{1}{2}`)
	same(`\frac1{2}`, `\frac{1}{2}`)
	same(`\sqrt23`, `\sqrt{2}3`)
	same(`\frac{12}{3}`, `\frac{12}{3}`)
}

func TestBoxedIsAnEnclosure(t *testing.T) {
	out, err := treeblood.NewDocument(nil, false).TextStyle(`\boxed{E=mc^2}`)
	if err != nil || !strings.Contains(out, `<menclose notation="box">`) || strings.Contains(out, "merror") {
		t.Errorf("%v\n%s", err, out)
	}
}
