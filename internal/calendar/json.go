package calendar

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Error is an error of a definitions file (section 12). A syntax error has its row and column.
// Each other error has the row 1 and the column 1, and its message starts with the JSON path.
type Error struct {
	Line, Col int
	Msg       string
}

func (e Error) Error() string { return fmt.Sprintf("%d:%d: %s", e.Line, e.Col, e.Msg) }

// decode reads the JSON text data (section 4.1): UTF-8 without a BOM, one value.
// A number stays a json.Number.
func decode(data []byte) (any, *Error) {
	if bytes.HasPrefix(data, []byte("\xef\xbb\xbf")) {
		return nil, &Error{1, 1, "the file starts with a BOM"}
	}
	if !utf8.Valid(data) {
		i := 0
		for i < len(data) {
			r, n := utf8.DecodeRune(data[i:])
			if r == utf8.RuneError && n <= 1 {
				break
			}
			i += n
		}
		line, col := position(data, i)
		return nil, &Error{line, col, "invalid UTF-8"}
	}
	var raw json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		var se *json.SyntaxError
		if !errors.As(err, &se) {
			return nil, &Error{1, 1, err.Error()}
		}
		at := int(se.Offset)
		if at == len(data) && strings.Contains(se.Error(), "end of JSON input") {
			// The error is after the last byte.
		} else if at > 0 {
			at-- // Offset counts the byte with the error
		}
		line, col := position(data, at)
		return nil, &Error{line, col, se.Error()}
	}
	if p, err := duplicateKey(json.NewDecoder(bytes.NewReader(raw)), ""); err != nil {
		return nil, &Error{1, 1, err.Error()}
	} else if p != "" {
		return nil, &Error{1, 1, p + ": duplicate key"}
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, &Error{1, 1, err.Error()}
	}
	return v, nil
}

// duplicateKey reads the next JSON value of dec at the JSON path path (section 4.3).
// It gives the path of the first key that repeats a key of its object, else "".
func duplicateKey(dec *json.Decoder, path string) (string, error) {
	t, err := dec.Token()
	if err != nil {
		return "", err
	}
	switch t {
	case json.Delim('{'):
		seen := map[string]bool{}
		for dec.More() {
			t, err := dec.Token()
			if err != nil {
				return "", err
			}
			k, _ := t.(string)
			p := join(path, k)
			if seen[k] {
				return p, nil
			}
			seen[k] = true
			if d, err := duplicateKey(dec, p); d != "" || err != nil {
				return d, err
			}
		}
	case json.Delim('['):
		for i := 0; dec.More(); i++ {
			if d, err := duplicateKey(dec, elem(path, i)); d != "" || err != nil {
				return d, err
			}
		}
	default:
		return "", nil
	}
	_, err = dec.Token() // the end of the object or the array
	return "", err
}

// position gives the 1-based row and column of the byte at in data. The column counts code points.
func position(data []byte, at int) (line, col int) {
	at = min(at, len(data))
	start := bytes.LastIndexByte(data[:at], '\n') + 1
	return bytes.Count(data[:at], []byte("\n")) + 1, utf8.RuneCount(data[start:at]) + 1
}

// checker collects the errors of the checks of a definitions file. Each error starts with its JSON path.
type checker struct {
	errs []Error
}

// errorf reports an error at the JSON path path. A missing object of several paths gives one error.
func (c *checker) errorf(path, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if path != "" {
		msg = path + ": " + msg
	}
	e := Error{1, 1, msg}
	if !slices.Contains(c.errs, e) {
		c.errs = append(c.errs, e)
	}
}

// join gives the JSON path of the key key in the object at path.
func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

// elem gives the JSON path of the element i of the array at path.
func elem(path string, i int) string { return path + "[" + strconv.Itoa(i) + "]" }

// node is a JSON value at its path. A nil node is a missing value. A node with bad has a type error.
// The checks of a nil node and of a bad node give no more errors.
type node struct {
	v    any
	path string
	bad  bool
}

// key gives the value of the key key of the object n. A missing key is an error.
func (c *checker) key(n *node, key string) *node {
	m := c.object(n)
	if m == nil {
		return nil
	}
	path := join(n.path, key)
	v, ok := m[key]
	if !ok {
		c.errorf(path, "missing")
		return nil
	}
	return &node{v: v, path: path}
}

// object gives the object n, else nil. A value of another type is an error.
func (c *checker) object(n *node) map[string]any {
	if n == nil || n.bad {
		return nil
	}
	m, ok := n.v.(map[string]any)
	if !ok {
		c.errorf(n.path, "must be an object")
		n.bad = true
		return nil
	}
	return m
}

// array gives the elements of the array n, else nil.
func (c *checker) array(n *node) []*node {
	if n == nil || n.bad {
		return nil
	}
	a, ok := n.v.([]any)
	if !ok {
		c.errorf(n.path, "must be an array")
		n.bad = true
		return nil
	}
	ns := make([]*node, len(a))
	for i, v := range a {
		ns[i] = &node{v: v, path: elem(n.path, i)}
	}
	return ns
}

// keys gives the keys of the object n, sorted.
func (c *checker) keys(n *node) []string {
	m := c.object(n)
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	slices.Sort(ks)
	return ks
}

// exactKeys checks that the object n has exactly the keys want and gives their values by key.
func (c *checker) exactKeys(n *node, want ...string) map[string]*node {
	m := c.object(n)
	if m == nil {
		return nil
	}
	for _, k := range c.keys(n) {
		if !slices.Contains(want, k) {
			c.errorf(join(n.path, k), "unknown key")
		}
	}
	vs := map[string]*node{}
	for _, k := range want {
		vs[k] = c.key(n, k)
	}
	return vs
}

// text gives the text n: a non-empty string (section 4.3). ok is false after an error.
func (c *checker) text(n *node) (string, bool) {
	if n == nil || n.bad {
		return "", false
	}
	s, ok := n.v.(string)
	switch {
	case !ok:
		c.errorf(n.path, "must be a string")
		return "", false
	case s == "":
		c.errorf(n.path, "must be a non-empty string")
		return "", false
	}
	return s, true
}

// keyText gives the text of the key key of the object n.
func (c *checker) keyText(n *node, key string) string {
	s, _ := c.text(c.key(n, key))
	return s
}

// integer gives the integer n.
func (c *checker) integer(n *node) (int, bool) {
	if n == nil || n.bad {
		return 0, false
	}
	num, ok := n.v.(json.Number)
	if ok {
		if i, err := strconv.Atoi(string(num)); err == nil {
			return i, true
		}
	}
	c.errorf(n.path, "must be an integer")
	return 0, false
}

// number gives the number n.
func (c *checker) number(n *node) (float64, bool) {
	if n == nil || n.bad {
		return 0, false
	}
	num, ok := n.v.(json.Number)
	if ok {
		if f, err := num.Float64(); err == nil {
			return f, true
		}
	}
	c.errorf(n.path, "must be a number")
	return 0, false
}

// value checks that n has the value of the JSON text want (section 4.2).
func (c *checker) value(n *node, want string) {
	if n == nil || n.bad {
		return
	}
	dec := json.NewDecoder(strings.NewReader(want))
	dec.UseNumber()
	var w any
	if err := dec.Decode(&w); err != nil {
		panic("calendar: reference value " + want + ": " + err.Error())
	}
	if !equal(n.v, w) {
		c.errorf(n.path, "%s is not %s", compact(n.v), want)
	}
}

// equal reports whether the JSON values a and b are equal. Two numbers are equal
// when they give the same IEEE 754 double (section 4.2).
func equal(a, b any) bool {
	switch b := b.(type) {
	case json.Number:
		a, ok := a.(json.Number)
		if !ok {
			return false
		}
		fa, errA := a.Float64()
		fb, errB := b.Float64()
		return errA == nil && errB == nil && fa == fb && !math.IsNaN(fa)
	case []any:
		a, ok := a.([]any)
		return ok && slices.EqualFunc(a, b, equal)
	case map[string]any:
		return false // the reference values have no objects
	}
	return a == b
}

// compact gives the JSON text of v.
func compact(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return fmt.Sprint(v)
	}
	return strings.TrimSuffix(b.String(), "\n")
}
