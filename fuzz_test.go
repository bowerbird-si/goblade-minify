package minify

import "testing"

func checkFuzzBudget(t *testing.T, input, output string) {
	t.Helper()
	if len(input) > defaultLimit && input != output {
		t.Fatal("input over the budget changed")
	}
	if len(output) > len(input)*outputFactor {
		t.Fatal("output exceeded the budget")
	}
}

func FuzzMinifyHTML(f *testing.F) {
	f.Add(`<div title="a > b"><!-- x --!> <pre> a </pre></div>`, true)
	f.Add(`<<!-- c -->a> &#0<!-- x -->9; <script><!--<script> x </script> --></script>`, false)
	f.Fuzz(func(t *testing.T, s string, php bool) {
		o := DefaultHTMLOptions()
		if php {
			o.Policy = PHPPolicy
		}
		checkFuzzBudget(t, s, MinifyHTML(s, o))
	})
}

func FuzzMinifyCSS(f *testing.F) {
	f.Add(`a[href="x"] { content: "0px"; --origin: 0 0; background: url("x(y).png") }`, false)
	f.Add("a { color: red; /* note */\n margin: 0\n}", true)
	f.Fuzz(func(t *testing.T, s string, semicolon bool) {
		checkFuzzBudget(t, s, MinifyCSS(s, semicolon))
	})
}

func FuzzMinifyJS(f *testing.F) {
	f.Add("const a = `x ${ `y ${z}` } w`\nx +/* x */+b", false)
	f.Add("const a = /[/]/\nconst b = 'a//b';", true)
	f.Fuzz(func(t *testing.T, s string, semicolon bool) {
		checkFuzzBudget(t, s, MinifyJS(s, semicolon))
	})
}

func FuzzMinifyDocument(f *testing.F) {
	f.Add(`<div title="x  y">a <!-- c --> <span>b</span></div>`, true)
	f.Add(`<script type="application/json">{"name":"a  b"}</script><style>body { color: red }</style>`, false)
	f.Fuzz(func(t *testing.T, s string, directives bool) {
		s = "<html><head></head><body>" + s + "</body></html>"
		o := DefaultOptions()
		o.Directives.Enabled = directives
		output, err := MinifyDocument(s, o)
		if err != nil {
			t.Fatal(err)
		}
		checkFuzzBudget(t, s, output)
	})
}
