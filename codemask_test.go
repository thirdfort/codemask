package codemask

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// addedFile builds a diff that adds path with content, so the whole file is
// lexed from its first line.
func addedFile(path, content string) []byte {
	lines := strings.Split(strings.TrimSuffix(content, "\n"), "\n")
	var b strings.Builder
	fmt.Fprintf(&b, "--- /dev/null\n+++ b/%s\n@@ -0,0 +1,%d @@\n", path, len(lines))
	for _, l := range lines {
		b.WriteString("+" + l + "\n")
	}
	return []byte(b.String())
}

func maskOne(t *testing.T, diff []byte) File {
	t.Helper()
	res, err := Mask(diff, Options{Context: -1, MaxLines: -1})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 1 {
		t.Fatalf("got %d files, want 1", len(res.Files))
	}
	return res.Files[0]
}

func maskedText(f *File) string {
	var out []string
	for _, h := range f.Hunks {
		for _, l := range h.Lines {
			out = append(out, l[1:])
		}
	}
	return strings.Join(out, "\n")
}

func TestMaskLanguages(t *testing.T) {
	tests := []struct {
		name, path, in, want string
	}{
		{
			name: "template literal with nested strings and templates",
			path: "a.ts",
			in:   "const s = `hi ${user.name + \"x\"} and ${`inner ${a}`}`;\nconst t = 1;",
			want: "const s = `<str>`;\nconst t = 1;",
		},
		{
			name: "regex containing quotes",
			path: "a.js",
			in:   "const re = /\"[a-z]+'/g;\nconst x = \"jane\";",
			want: "const re = /<re>/g;\nconst x = \"<str>\";",
		},
		{
			name: "division is not a regex",
			path: "a.js",
			in:   "const r = a / b / c;",
			want: "const r = a / b / c;",
		},
		{
			name: "type arguments in .ts are not JSX",
			path: "a.ts",
			in:   "const m = new Map<string, number>();\nconst ok = a < b && c > d;",
			want: "const m = new Map<string, number>();\nconst ok = a < b && c > d;",
		},
		{
			name: "TSX generic arrow functions are not elements",
			path: "a.tsx",
			in: `const id = <T,>(v: T) => v;
const f = <K extends string>(k: K) => "x";
const g = <T = unknown,>(t: T) => t;
const el = <div>Hi</div>;`,
			want: `const id = <T,>(v: T) => v;
const f = <K extends string>(k: K) => "<str>";
const g = <T = unknown,>(t: T) => t;
const el = <div><text></div>;`,
		},
		{
			name: "comments and type arguments inside a JSX tag",
			path: "a.tsx",
			in: `const el = (
  <Table<Row>
    rows={rows}
    // the prop isn't optional in Table's type
    label=""
    /* Jane's */ title="Jane"
    icon={<b>Jane</b>}
  >
    Hello
  </Table>
);`,
			want: `const el = (
  <Table<Row>
    rows={rows}
    // <comment>
    label=""
    /*<comment>*/ title="<str>"
    icon={<b><text></b>}
  >
    <text>
  </Table>
);`,
		},
		{
			name: "JSX text, nesting, fragments and expressions",
			path: "a.tsx",
			in: `const el = (
  <div className="card">
    Hello {user.name}, welcome
    <b>Jane</b>
    <>Okafor</>
    {items.map((i) => <li key={i.id}>{i.label} item</li>)}
  </div>
);
const n = a < b;`,
			want: `const el = (
  <div className="<str>">
    <text> {user.name}<text>
    <b><text></b>
    <><text></>
    {items.map((i) => <li key={i.id}>{i.label} <text></li>)}
  </div>
);
const n = a < b;`,
		},
		{
			name: "python f-strings, comments and triple quotes",
			path: "a.py",
			in:   "x = f\"hi {name}\"  # Jane\ny = '''\nJane\n'''",
			want: "x = f\"<str>\"  # <comment>\ny = '''\n<str>\n'''",
		},
		{
			name: "SQL doubled quotes and dollar quotes",
			path: "q.sql",
			in:   "SELECT 'it''s Jane', $$ body 'x' $$, $fn$ y $fn$, $1 FROM t; -- Jane",
			want: "SELECT '<str>', $$<str>$$, $fn$<str>$fn$, $1 FROM t; -- <comment>",
		},
		{
			name: "HCL heredoc",
			path: "main.tf",
			in:   "locals {\n  policy = <<EOF\n{\"owner\": \"jane\"}\nEOF\n}",
			want: "locals {\n  policy = <<EOF\n<str>\nEOF\n}",
		},
		{
			name: "HCL labels only on block lines, and only identifier-shaped",
			path: "main.tf",
			in:   "module \"jane okafor\" {\n  name = \"subjects\"\n}",
			want: "module \"<str>\" {\n  name = \"<str>\"\n}",
		},
		{
			name: "long numbers are masked, short ones kept",
			path: "a.go",
			in:   "port := 8080; acct := 12345678; ver := 1.2; hex := 0xFFFFFF",
			want: "port := 8080; acct := <num>; ver := 1.2; hex := <num>",
		},
		{
			name: "comment markers inside strings",
			path: "a.go",
			in:   "s := \"http://example.com/jane\" /* note: Jane\nOkafor */ + t",
			want: "s := \"<str>\" /*<comment>\n<comment>*/ + t",
		},
		{
			name: "shell keeps commands and flags, masks arguments",
			path: "x.sh",
			in:   "FOO=bar baz --flag=x -v \"q\" 'r' $HOME ${X:-def} | grep -i jane > out.txt",
			want: "FOO=<arg> baz --flag=<arg> -v \"<str>\" '<str>' $HOME ${<expr>} | grep -i <arg> > <arg>",
		},
		{
			name: "shell control flow",
			path: "x.sh",
			in:   "for f in a b; do\n  if test -f \"$f\"; then rm -- \"$f\"; fi\ndone",
			want: "for f in <arg> <arg>; do\n  if test -f \"<str>\"; then rm -- \"<str>\"; fi\ndone",
		},
		{
			name: "shell expansions holding quotes and braces",
			path: "x.sh",
			in:   "gcloud run ${flags[@]+\"${flags[@]}\"} \\\n  ${next:+--data \"next=${next}\"} --quiet",
			want: "gcloud <arg> ${<expr>} \\\n  ${<expr>} --quiet",
		},
		{
			name: "dockerfile",
			path: "Dockerfile",
			in:   "FROM golang:1.22\nRUN apt-get install -y curl\nENV OWNER=jane",
			want: "FROM <arg>\nRUN apt-get <arg> -y <arg>\nENV <arg>",
		},
		{
			name: "yaml keys with spaces, flow values, multi-line quotes",
			path: "c.yaml",
			in:   "Jane Okafor: approved\nmeta: {owner: jane}\nnote: \"first line\n  second line\"\nok: true",
			want: "<key>: <val>\nmeta: <val>\nnote: \"<str>\n<str>\"\nok: true",
		},
		{
			name: "yaml sequences and block scalars",
			path: "c.yml",
			in:   "steps:\n  - run: |\n      echo jane\n      echo done\n  - name: build\nafter: 1",
			want: "steps:\n  - run: |\n      <str>\n      <str>\n  - name: <val>\nafter: 1",
		},
		{
			name: "swift interpolation ends at its paren, holding closures and strings",
			path: "A.swift",
			in:   "let s = \"Hi \\(user.name.map { \"\\($0)\" }) and \\(f(a, \"jane\"))\"\nlet n = (1 + 2)",
			want: "let s = \"<str>\"\nlet n = (1 + 2)",
		},
		{
			name: "swift escaped quote and backslash",
			path: "A.swift",
			in:   "let s = \"say \\\"jane\\\" \\\\\"\nlet t = 1",
			want: "let s = \"<str>\"\nlet t = 1",
		},
		{
			name: "swift raw strings",
			path: "A.swift",
			in:   "let a = #\"C:\\jane \"quoted\" \\#(x)\"#\nlet b = ##\"has \"# inside\"##\nlet c = 1",
			want: "let a = #\"<str>\"#\nlet b = ##\"<str>\"##\nlet c = 1",
		},
		{
			name: "swift raw string with a hash-escaped quote",
			path: "A.swift",
			in:   "let s = #\"hello \\#\"#Jane Doe\\#\"# end\"#\nlet t = 1",
			want: "let s = #\"<str>\"#\nlet t = 1",
		},
		{
			name: "swift raw string with three hashes",
			path: "A.swift",
			in:   "let s = ###\"hello \"##Jane Doe##\" end\"###\nlet r = ###\"\"\"\n\"\"\"## Jane\n\"\"\"###\nlet t = 1",
			want: "let s = ###\"<str>\"###\nlet r = ###\"\"\"\n<str>\n\"\"\"###\nlet t = 1",
		},
		{
			name: "c line comment spliced onto the next line",
			path: "A.m",
			in:   "int x = 1; // note \\\nJane Doe \\\njane@example.com\nint y = 2;",
			want: "int x = 1; // <comment>\n<comment>\n<comment>\nint y = 2;",
		},
		{
			name: "java unicode escape of a letter is fine",
			path: "A.java",
			in:   "String s = \"caf\\u00e9 Jane\";",
			want: "String s = \"<str>\";",
		},
		{
			name: "swift multi-line string",
			path: "A.swift",
			in:   "let s = \"\"\"\n  Dear \\(name),\n  jane@example.com \"x\"\n  \"\"\"\nlet t = 1",
			want: "let s = \"\"\"\n<str>\n<str>\n<str>\"\"\"\nlet t = 1",
		},
		{
			name: "swift nested block comment",
			path: "A.swift",
			in:   "/* outer /* inner jane */ still \"comment\" */\nlet x = 1",
			want: "/*<comment>*/\nlet x = 1",
		},
		{
			name: "swift regex literals and division",
			path: "A.swift",
			in:   "let r = /jane\\d+/\nlet e = #/a\"b/#\nlet d = a / b / c",
			want: "let r = /<re>/\nlet e = #/<str>/#\nlet d = a / b / c",
		},
		{
			name: "swift backtick identifier",
			path: "A.swift",
			in:   "let `default` = 1",
			want: "let `<str>` = 1",
		},
		{
			name: "kotlin templates, raw strings and chars",
			path: "A.kt",
			in:   "val s = \"Hi ${user.name + \"x\"} \\${not}\"\nval r = \"\"\"\n  C:\\jane ${f(\"y\")}\n\"\"\"\nval c = 'j'\nval n = 1_000_000L",
			want: "val s = \"<str>\"\nval r = \"\"\"\n<str>\n\"\"\"\nval c = '<str>'\nval n = <num>",
		},
		{
			name: "kotlin backtick test name and nested comment",
			path: "AT.kt",
			in:   "/** a /* b */ c */\nfun `returns jane when email is valid`() {}",
			want: "/*<comment>*/\nfun `<str>`() {}",
		},
		{
			name: "gradle kotlin script",
			path: "build.gradle.kts",
			in:   "implementation(\"com.example:lib:1.2.3\")",
			want: "implementation(\"<str>\")",
		},
		{
			name: "java text block, strings and chars",
			path: "A.java",
			in:   "String s = \"\"\"\n    Dear \"jane\"\n    \"\"\";\nchar c = '\\'';\nString t = \"a\\\"b\"; // jane",
			want: "String s = \"\"\"\n<str>\n<str>\"\"\";\nchar c = '<str>';\nString t = \"<str>\"; // <comment>",
		},
		{
			name: "objective-c strings, imports and comments",
			path: "A.m",
			in:   "#import \"AppDelegate.h\"\nNSString *s = @\"jane\"; /* x */\nchar c = 'j';",
			want: "#import \"<str>\"\nNSString *s = @\"<str>\"; /*<comment>*/\nchar c = '<str>';",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := maskOne(t, addedFile(tt.path, tt.in))
			if f.Mode != ModeMasked {
				t.Fatalf("mode %s (%s), want masked", f.Mode, f.Reason)
			}
			if got := maskedText(&f); got != tt.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

func TestCountsOnly(t *testing.T) {
	tests := []struct {
		name, path, in, reason string
	}{
		{"unterminated string", "a.go", "x := \"abc\ny := 1", ReasonLexer},
		{"string still open at the end", "a.go", "x := `abc", ReasonLexer},
		{"JSX left open", "a.tsx", "const x = <div>", ReasonLexer},
		{"PII-shaped code survives masking", "a.go", "x := jane@example.com", ReasonPII},
		{"unsupported language", "a.rb", "puts 'hi'", ReasonUnsupported},
		{"swift interpolation left open", "A.swift", "let s = \"\\(f(\"jane\")\"", ReasonLexer},
		{"kotlin nested comment left open", "A.kt", "/* a /* b */\nval x = 1", ReasonLexer},
		{"swift raw string left open", "A.swift", "let s = #\"jane\"", ReasonLexer},
		{"java unicode-escaped quote", "A.java", "class A { String s = \\u0022Jane Doe\\u0022; }", ReasonLexer},
		{"java unicode-escaped newline in a comment", "A.java", "// x \\u000a String s = jane;", ReasonLexer},
		{"java unicode escape with many u", "A.java", "char c = \\uuu0027x\\u0027;", ReasonLexer},
		{"markdown", "README.md", "# Hi", ReasonProse},
		{"testdata", "pkg/testdata/x.go", "package x", ReasonData},
		{"generated", "api/v1/check.pb.go", "package v1", ReasonGenerated},
		{"lockfile", "package-lock.json", "{}", ReasonLockfile},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := maskOne(t, addedFile(tt.path, tt.in))
			if f.Mode != ModeCounts || f.Reason != tt.reason {
				t.Errorf("mode %s reason %q, want counts %q", f.Mode, f.Reason, tt.reason)
			}
			if len(f.Hunks) != 0 {
				t.Errorf("counts-only file has hunks: %v", f.Hunks)
			}
		})
	}
}

func TestPartialContext(t *testing.T) {
	diff := "--- a/a.go\n+++ b/a.go\n@@ -10,3 +10,3 @@\n x\n-y := 1\n+y := 2\n z\n"
	if f := maskOne(t, []byte(diff)); f.Reason != ReasonPartial {
		t.Errorf("go: reason %q, want %q", f.Reason, ReasonPartial)
	}
	// JSON has nothing that spans lines, so any hunk can be lexed on its own.
	diff = "--- a/c.json\n+++ b/c.json\n@@ -10,2 +10,2 @@\n {\n-  \"owner\": \"jane\"\n+  \"owner\": \"tom\"\n"
	f := maskOne(t, []byte(diff))
	if f.Mode != ModeMasked {
		t.Fatalf("json: mode %s (%s), want masked", f.Mode, f.Reason)
	}
	if got, want := maskedText(&f), "  \"<str>\": \"<str>\"\n  \"<str>\": \"<str>\""; got != want {
		t.Errorf("json: got\n%s\nwant\n%s", got, want)
	}
}

func TestFacts(t *testing.T) {
	tests := []struct {
		name     string
		old, new string
		want     Facts
	}{
		{"copy", `x := "Save"`, `x := "Save changes"`, Facts{LiteralsChanged: true}},
		{"comment", "x := 1 // a", "x := 1 // b", Facts{CommentsChanged: true}},
		{"code", "x := 1", "x := 2", Facts{CodeChanged: true}},
		{"whitespace", "x := 1", "x  :=  1", Facts{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			diff := fmt.Sprintf("--- a/a.go\n+++ b/a.go\n@@ -1,1 +1,1 @@\n-%s\n+%s\n", tt.old, tt.new)
			f := maskOne(t, []byte(diff))
			if f.Facts == nil || *f.Facts != tt.want {
				t.Errorf("facts %+v, want %+v", f.Facts, tt.want)
			}
		})
	}
}

func TestDiffParsing(t *testing.T) {
	t.Run("a removed SQL comment is not a file header", func(t *testing.T) {
		diff := "--- a/q.sql\n+++ b/q.sql\n@@ -1,2 +1,1 @@\n--- note\n SELECT 1;\n"
		f := maskOne(t, []byte(diff))
		if f.Removed != 1 || f.Added != 0 || maskedText(&f) != "-- <comment>" {
			t.Errorf("got %+v: %q", f, maskedText(&f))
		}
	})
	t.Run("rename and binary", func(t *testing.T) {
		diff := "diff --git a/old.png b/new.png\nsimilarity index 90%\nrename from old.png\nrename to new.png\nBinary files a/old.png and b/new.png differ\n"
		f := maskOne(t, []byte(diff))
		if f.Status != "renamed" || f.OldPath != "old.png" || f.Path != "new.png" || f.Mode != ModeBinary {
			t.Errorf("got %+v", f)
		}
	})
	t.Run("short hunk is an error", func(t *testing.T) {
		if _, err := Mask([]byte("--- a/x.go\n+++ b/x.go\n@@ -1,3 +1,3 @@\n x\n"), Options{}); err == nil {
			t.Error("want an error")
		}
	})
	t.Run("section headings are dropped", func(t *testing.T) {
		diff := "--- a/a.go\n+++ b/a.go\n@@ -1,1 +1,1 @@ var owner = \"jane@example.com\"\n-x := 1\n+x := 2\n"
		f := maskOne(t, []byte(diff))
		if f.Hunks[0].Header != "@@ -1,1 +1,1 @@" {
			t.Errorf("header %q", f.Hunks[0].Header)
		}
	})
}

func TestRedactPath(t *testing.T) {
	for in, want := range map[string]string{
		"pkg/x.go":                                 "pkg/x.go",
		"testdata/jane@example.com.json":           "testdata/<redacted>.json",
		"subjects/07700900123/notes/1987-04-12.go": "subjects/<redacted>/notes/<redacted>.go",
	} {
		if got := redactPath(in); got != want {
			t.Errorf("redactPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestContextAndBudget(t *testing.T) {
	var src strings.Builder
	for i := range 20 {
		fmt.Fprintf(&src, "x%d := %d\n", i, i)
	}
	diff := addedFile("a.go", src.String())

	res, err := Mask(diff, Options{MaxLines: 5})
	if err != nil {
		t.Fatal(err)
	}
	if f := res.Files[0]; !f.Truncated || len(f.Hunks) != 1 || f.Hunks[0].Header != "@@ -0,0 +1,5 @@" ||
		len(f.Hunks[0].Lines) != 5 || !res.Summary.Truncated {
		t.Errorf("budget: got %+v", f)
	}

	old := strings.Replace(src.String(), "x10 := 10", "x10 := 11", 1)
	var b strings.Builder
	b.WriteString("--- a/a.go\n+++ b/a.go\n@@ -1,20 +1,20 @@\n")
	oldLines, newLines := strings.Split(old, "\n"), strings.Split(src.String(), "\n")
	for i := range 20 {
		if oldLines[i] == newLines[i] {
			b.WriteString(" " + oldLines[i] + "\n")
			continue
		}
		b.WriteString("-" + oldLines[i] + "\n+" + newLines[i] + "\n")
	}
	res, err = Mask([]byte(b.String()), Options{Context: 2})
	if err != nil {
		t.Fatal(err)
	}
	h := res.Files[0].Hunks
	if len(h) != 1 || h[0].Header != "@@ -9,5 +9,5 @@" || len(h[0].Lines) != 6 {
		t.Errorf("context: got %+v", h)
	}
}

func TestBudgetShared(t *testing.T) {
	var big, small strings.Builder
	for i := range 100 {
		fmt.Fprintf(&big, "b%d := %d\n", i, i)
	}
	for i := range 4 {
		fmt.Fprintf(&small, "s%d := %d\n", i, i)
	}
	// The big file comes first, so spending the budget in file order would
	// leave nothing for the small one.
	diff := append(addedFile("a.go", big.String()), addedFile("b.go", small.String())...)
	res, err := Mask(diff, Options{MaxLines: 10})
	if err != nil {
		t.Fatal(err)
	}
	a, b := res.Files[0], res.Files[1]
	if !a.Truncated || len(a.Hunks) != 1 || a.Hunks[0].Header != "@@ -0,0 +1,6 @@" {
		t.Errorf("big file: got %+v", a)
	}
	if b.Truncated || len(b.Hunks) != 1 || len(b.Hunks[0].Lines) != 4 {
		t.Errorf("small file: got %+v", b)
	}
	if !res.Summary.Truncated {
		t.Error("summary not truncated")
	}
}

func TestBudgetDropsContextOnlyCut(t *testing.T) {
	var b strings.Builder
	b.WriteString("--- a/a.go\n+++ b/a.go\n@@ -1,8 +1,8 @@\n")
	for i := range 8 {
		if i == 5 {
			fmt.Fprintf(&b, "-x%d := 0\n+x%d := 1\n", i, i)
			continue
		}
		fmt.Fprintf(&b, " x%d := %d\n", i, i)
	}
	// Three lines of context come before the change, so a three-line cut
	// would be context alone.
	res, err := Mask([]byte(b.String()), Options{MaxLines: 3})
	if err != nil {
		t.Fatal(err)
	}
	if f := res.Files[0]; !f.Truncated || len(f.Hunks) != 0 {
		t.Errorf("got %+v", f)
	}
}

func TestPathTags(t *testing.T) {
	tests := []struct {
		path string
		want []string
	}{
		{"svc/internal/handler.go", nil},
		{"svc/internal/handler_test.go", []string{TagTest}},
		{"portal/src/Button.test.tsx", []string{TagTest, TagUI}},
		{"svc/internal/repository/seeddata/flags.sql", []string{TagData}},
		{"svc/testdata/case.json", []string{TagData}},
		{"go.mod", []string{TagManifest}},
		{"go.sum", []string{TagLockfile}},
		{"api/v1/check.pb.go", []string{TagGenerated}},
		{"svc/migrations/0042_add_index.sql", []string{TagMigration}},
		{".github/workflows/ci.yml", []string{TagCI}},
		{"infra/gcp/main.tf", []string{TagIaC}},
		{"docs/guide.md", []string{TagDocs}},
		{"portal/src/Side.module.css", []string{TagStyles}},
		{"portal/src/messages/en.json", []string{TagI18n}},
		{"portal/src/locales/fr.yaml", []string{TagI18n}},
		{"portal/src/messages/format.ts", nil},
	}
	for _, tt := range tests {
		if got := pathTags(tt.path); !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.path, got, tt.want)
		}
	}
}
