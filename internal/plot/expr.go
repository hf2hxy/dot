// Package plot draws graphs of formulas onto a page: "y = sin(x)" in,
// ink out (axes, grid, numbers and curves), with no network and no AI,
// just a small formula reader and arithmetic.
package plot

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// Func is a formula of x.
type Func func(x float64) float64

// Vars are the values a formula is worked out at.
type Vars struct{ X, Y, T float64 }

// fn is a formula of the variables, as the parser builds it.
type fn func(v *Vars) float64

// Fn is a formula of x, y and t (whichever it uses).
type Fn func(v Vars) float64

// Parse reads a formula of x the way people write it on paper:
//
//	y = sin(x)    x^2 - 3    2x + 1    3sin(2x)    (x+1)(x-1)    |x|
//	sqrt(x)   √x   x²   π   e^x   ln(x)   log(x)   1/x   2^-x
//
// "y =" or "f(x) =" in front is fine. Multiplying can be left out, as in
// 2x or 3sin(x). Angles are in radians.
func Parse(src string) (Func, error) {
	f, err := ParseIn(RHS(src), "x")
	if err != nil {
		return nil, err
	}
	return func(x float64) float64 { return f(Vars{X: x}) }, nil
}

// ParseIn reads one expression that may use the variables in vars ("x",
// "xy", "t", or "" for a plain number). Unlike Parse it takes no "y =".
func ParseIn(src, vars string) (Fn, error) {
	toks, err := lex(src)
	if err != nil {
		return nil, err
	}
	if len(toks) == 0 {
		return nil, fmt.Errorf("type a formula, like sin(x)")
	}
	p := &parser{toks: toks, vars: vars}
	f, err := p.expr()
	if err != nil {
		return nil, err
	}
	if !p.done() {
		return nil, fmt.Errorf("didn't expect %q there", p.peek().text)
	}
	return func(v Vars) float64 { return f(&v) }, nil
}

// LHS and RHS are the two sides of "y = …" (LHS is "" without an =).
func LHS(src string) string {
	if i := strings.LastIndexByte(src, '='); i >= 0 {
		return strings.TrimSpace(src[:i])
	}
	return ""
}

func RHS(src string) string {
	if i := strings.LastIndexByte(src, '='); i >= 0 {
		return src[i+1:]
	}
	return src
}

// Tuple splits "(a, b, c)" into its parts; ok is false when src isn't
// one bracket around parts split by commas.
func Tuple(src string) (parts []string, ok bool) {
	s := strings.TrimSpace(src)
	if !strings.HasPrefix(s, "(") || !strings.HasSuffix(s, ")") {
		return nil, false
	}
	depth, start := 0, 1
	for i, c := range s {
		switch c {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 && i != len(s)-1 {
				return nil, false // (x+1)(x-1): two brackets, not one
			}
		case ',':
			if depth == 1 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	if len(parts) == 0 {
		return nil, false
	}
	return append(parts, s[start:len(s)-1]), true
}

// ---- reading the text ----

type kind int

const (
	tNum kind = iota
	tName
	tOp // + - * / ^ ( ) | √ ,
)

type token struct {
	kind kind
	text string
	num  float64
}

var functions = map[string]func(float64) float64{
	"sin": math.Sin, "cos": math.Cos, "tan": math.Tan,
	"sec":  func(x float64) float64 { return 1 / math.Cos(x) },
	"csc":  func(x float64) float64 { return 1 / math.Sin(x) },
	"cot":  func(x float64) float64 { return 1 / math.Tan(x) },
	"asin": math.Asin, "acos": math.Acos, "atan": math.Atan,
	"arcsin": math.Asin, "arccos": math.Acos, "arctan": math.Atan,
	"sinh": math.Sinh, "cosh": math.Cosh, "tanh": math.Tanh,
	"sqrt": math.Sqrt, "cbrt": math.Cbrt, "abs": math.Abs,
	"ln": math.Log, "log": math.Log10, "lg": math.Log10, "log2": math.Log2, "exp": math.Exp,
	"floor": math.Floor, "ceil": math.Ceil, "round": math.Round,
	"sign": func(x float64) float64 {
		switch {
		case x > 0:
			return 1
		case x < 0:
			return -1
		}
		return 0
	},
}

var constants = map[string]float64{"pi": math.Pi, "e": math.E, "tau": 2 * math.Pi}

// names are every word the reader knows, so "2pix" or "xsin(x)" can be
// split into the words they're made of.
var names = func() []string {
	out := []string{"x", "y", "t"}
	for n := range functions {
		out = append(out, n)
	}
	for n := range constants {
		out = append(out, n)
	}
	return out
}()

// what people type on keyboards and phones, read as the usual signs.
var lookalike = strings.NewReplacer("×", "*", "·", "*", "÷", "/", "−", "-", "–", "-", "π", " pi ",
	"²", "^2", "³", "^3", "**", "^", "√", " √ ")

func lex(s string) ([]token, error) {
	s = lookalike.Replace(strings.ToLower(s))
	var out []token
	r := []rune(s)
	for i := 0; i < len(r); {
		c := r[i]
		switch {
		case unicode.IsSpace(c):
			i++
		case unicode.IsDigit(c) || c == '.':
			j := i
			for j < len(r) && (unicode.IsDigit(r[j]) || r[j] == '.') {
				j++
			}
			v, err := strconv.ParseFloat(string(r[i:j]), 64)
			if err != nil {
				return nil, fmt.Errorf("%q isn't a number", string(r[i:j]))
			}
			out = append(out, token{kind: tNum, text: string(r[i:j]), num: v})
			i = j
		case unicode.IsLetter(c):
			j := i
			for j < len(r) && (unicode.IsLetter(r[j]) || unicode.IsDigit(r[j]) && string(r[i:j]) == "log") {
				j++
			}
			words, err := split(string(r[i:j]))
			if err != nil {
				return nil, err
			}
			for _, w := range words {
				out = append(out, token{kind: tName, text: w})
			}
			i = j
		case strings.ContainsRune("+-*/^()|√,", c):
			out = append(out, token{kind: tOp, text: string(c)})
			i++
		default:
			return nil, fmt.Errorf("didn't expect %q", string(c))
		}
	}
	return out, nil
}

// split breaks a run of letters into known words, longest first.
func split(w string) ([]string, error) {
	var out []string
	for w != "" {
		best := ""
		for _, n := range names {
			if strings.HasPrefix(w, n) && len(n) > len(best) {
				best = n
			}
		}
		if best == "" {
			return nil, fmt.Errorf("don't know %q: use x, numbers, π and functions like sin, sqrt, ln", w)
		}
		out = append(out, best)
		w = w[len(best):]
	}
	return out, nil
}

// ---- understanding it ----

type parser struct {
	toks []token
	pos  int
	abs  int    // how many |…| are open
	vars string // the variables it may use: "x", "xy" or "t"
}

// notHere says which variables go in this kind of formula.
func (p *parser) notHere(name string) string {
	switch p.vars {
	case "x":
		return fmt.Sprintf("a 2D graph uses x, not %s (for a curve in t, write (x(t), y(t)))", name)
	case "xy":
		return fmt.Sprintf("a surface uses x and y, not %s (for a curve in t, write (x(t), y(t), z(t)))", name)
	case "t":
		return fmt.Sprintf("a curve uses t, not %s", name)
	}
	return fmt.Sprintf("a bound is a number, not %s", name)
}

func (p *parser) done() bool { return p.pos >= len(p.toks) }

func (p *parser) peek() token {
	if p.done() {
		return token{kind: tOp, text: ""}
	}
	return p.toks[p.pos]
}

func (p *parser) isOp(s string) bool { t := p.peek(); return t.kind == tOp && t.text == s }

func (p *parser) expr() (fn, error) {
	f, err := p.term()
	if err != nil {
		return nil, err
	}
	for p.isOp("+") || p.isOp("-") {
		op := p.peek().text
		p.pos++
		g, err := p.term()
		if err != nil {
			return nil, err
		}
		a, b := f, g
		if op == "+" {
			f = func(v *Vars) float64 { return a(v) + b(v) }
		} else {
			f = func(v *Vars) float64 { return a(v) - b(v) }
		}
	}
	return f, nil
}

// startsFactor reports whether the next token begins something to
// multiply by, written without a sign (2x, 3sin(x), (x+1)(x-1)).
func (p *parser) startsFactor() bool {
	t := p.peek()
	switch {
	case p.done():
		return false
	case t.kind == tNum || t.kind == tName:
		return true
	case t.kind == tOp && (t.text == "(" || t.text == "√"):
		return true
	case t.kind == tOp && t.text == "|":
		return p.abs == 0 // inside |…| a bar closes it
	}
	return false
}

func (p *parser) term() (fn, error) {
	f, err := p.unary()
	if err != nil {
		return nil, err
	}
	for {
		var op string
		switch {
		case p.isOp("*") || p.isOp("/"):
			op = p.peek().text
			p.pos++
		case p.startsFactor():
			op = "*"
		default:
			return f, nil
		}
		g, err := p.unary()
		if err != nil {
			return nil, err
		}
		a, b := f, g
		if op == "*" {
			f = func(v *Vars) float64 { return a(v) * b(v) }
		} else {
			f = func(v *Vars) float64 { return a(v) / b(v) }
		}
	}
}

func (p *parser) unary() (fn, error) {
	switch {
	case p.isOp("-"):
		p.pos++
		g, err := p.unary()
		if err != nil {
			return nil, err
		}
		return func(v *Vars) float64 { return -g(v) }, nil
	case p.isOp("+"):
		p.pos++
		return p.unary()
	}
	return p.power()
}

// power is a ^ b, read right to left (2^3^2 is 2^9), and binding tighter
// than a minus in front (-x^2 is -(x^2)).
func (p *parser) power() (fn, error) {
	f, err := p.primary()
	if err != nil {
		return nil, err
	}
	if !p.isOp("^") {
		return f, nil
	}
	p.pos++
	g, err := p.unary()
	if err != nil {
		return nil, err
	}
	return func(v *Vars) float64 { return pow(f(v), g(v)) }, nil
}

// pow is math.Pow, but an odd root of a negative number is real:
// x^(1/3) at x = -8 is -2, as on paper.
func pow(a, b float64) float64 {
	if a < 0 && b != math.Trunc(b) {
		if inv := 1 / b; math.Abs(inv-math.Round(inv)) < 1e-9 && int(math.Round(inv))%2 != 0 {
			return -math.Pow(-a, b)
		}
	}
	return math.Pow(a, b)
}

func (p *parser) primary() (fn, error) {
	t := p.peek()
	switch {
	case p.done():
		return nil, fmt.Errorf("the formula stops too soon")
	case t.kind == tNum:
		p.pos++
		c := t.num
		return func(*Vars) float64 { return c }, nil
	case t.kind == tName && strings.Contains("xyt", t.text):
		if !strings.Contains(p.vars, t.text) {
			return nil, fmt.Errorf("%s", p.notHere(t.text))
		}
		p.pos++
		switch t.text {
		case "x":
			return func(v *Vars) float64 { return v.X }, nil
		case "y":
			return func(v *Vars) float64 { return v.Y }, nil
		}
		return func(v *Vars) float64 { return v.T }, nil
	case t.kind == tName:
		if c, ok := constants[t.text]; ok {
			p.pos++
			return func(*Vars) float64 { return c }, nil
		}
		fun := functions[t.text]
		p.pos++
		var arg fn
		var err error
		if p.isOp("(") {
			arg, err = p.group("(", ")")
		} else { // sin x, sin 2x: what follows, up to a sign or the next function
			arg, err = p.bareArg()
		}
		if err != nil {
			return nil, err
		}
		return func(v *Vars) float64 { return fun(arg(v)) }, nil
	case t.kind == tOp && t.text == "(":
		return p.group("(", ")")
	case t.kind == tOp && t.text == "|":
		p.abs++
		g, err := p.group("|", "|")
		p.abs--
		if err != nil {
			return nil, err
		}
		return func(v *Vars) float64 { return math.Abs(g(v)) }, nil
	case t.kind == tOp && t.text == "√":
		p.pos++
		g, err := p.power()
		if err != nil {
			return nil, err
		}
		return func(v *Vars) float64 { return math.Sqrt(g(v)) }, nil
	}
	return nil, fmt.Errorf("didn't expect %q there", t.text)
}

// bareArg is a function's argument written without brackets, as in
// sin 2x (sin(2x)) or sin x cos x (sin(x)·cos(x)): factors multiplied
// together, stopping at a sign or at the next function.
func (p *parser) bareArg() (fn, error) {
	f, err := p.power()
	if err != nil {
		return nil, err
	}
	for p.startsFactor() {
		if t := p.peek(); t.kind == tName && functions[t.text] != nil {
			break
		}
		g, err := p.power()
		if err != nil {
			return nil, err
		}
		a, b := f, g
		f = func(v *Vars) float64 { return a(v) * b(v) }
	}
	return f, nil
}

// group reads open expr close.
func (p *parser) group(open, close string) (fn, error) {
	p.pos++ // open
	saved := p.abs
	if open == "(" {
		p.abs = 0 // a bar inside brackets starts its own |…|
	}
	f, err := p.expr()
	p.abs = saved
	if err != nil {
		return nil, err
	}
	if !p.isOp(close) {
		return nil, fmt.Errorf("a %s is missing", close)
	}
	p.pos++
	return f, nil
}
