// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package lang

// What several of the languages share.
var (
	doubleQuoted = String{Open: `"`, Close: `"`}
	singleQuoted = String{Open: "'", Close: "'"}
	formatted    = String{Open: `"`, Close: `"`, Format: true}
	slashStar    = [][2]string{{"/*", "*/"}}
)

// The languages. Text is another, and [All] lists them.
//
//nolint:goconst // The words of a language are clearest where they are.
var (
	// Go is the Go programming language.
	Go = &Language{
		Name: "go", Aliases: []string{"golang"}, Files: []string{"*.go"},
		LineComment: "//", BlockComments: slashStar, Calls: true, TypeAfter: true, Indent: "\t",
		Strings:       []String{formatted, singleQuoted, {Open: "`", Close: "`", Raw: true, Lines: true}},
		Keywords:      "break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var",
		Types:         "any bool byte comparable complex64 complex128 error float32 float64 int int8 int16 int32 int64 rune string uint uint8 uint16 uint32 uint64 uintptr",
		Constants:     "true false nil iota",
		NameFunctions: "func", NameTypes: "type",
	}

	// C is C.
	C = &Language{
		Name: "c", Files: []string{"*.c", "*.h"},
		LineComment: "//", BlockComments: slashStar, Calls: true, Upper: true, TypeBefore: true, Directive: "#",
		Strings:   []String{formatted, singleQuoted},
		Prefixes:  "L u U u8",
		Keywords:  "alignas alignof asm auto break case const constexpr continue default do else enum extern for goto if inline register restrict return sizeof static static_assert struct switch thread_local typedef typeof union volatile while",
		Types:     "bool char double float int long short signed unsigned void size_t ssize_t ptrdiff_t intptr_t uintptr_t wchar_t int8_t int16_t int32_t int64_t uint8_t uint16_t uint32_t uint64_t FILE va_list",
		Constants: "true false NULL nullptr stdin stdout stderr EOF",
		NameTypes: "struct union enum",
	}

	// CPP is C++.
	CPP = &Language{
		Name: "cpp", Aliases: []string{"c++", "cc", "cxx", "hpp", "cuda"},
		Files:       []string{"*.cpp", "*.cc", "*.cxx", "*.hpp", "*.hh", "*.hxx", "*.ipp", "*.ino", "*.cu", "*.cuh"},
		LineComment: "//", BlockComments: slashStar, Calls: true, Upper: true, TypeBefore: true, Directive: "#",
		Strings:   []String{{Open: `R"(`, Close: `)"`, Raw: true, Lines: true}, formatted, singleQuoted},
		Prefixes:  "L u U u8",
		Keywords:  "alignas alignof and and_eq asm auto bitand bitor break case catch class co_await co_return co_yield compl concept const const_cast consteval constexpr constinit continue decltype default delete do dynamic_cast else enum explicit export extern final for friend goto if import inline module mutable namespace new noexcept not not_eq operator or or_eq override private protected public register reinterpret_cast requires return sizeof static static_assert static_cast struct switch template this thread_local throw try typedef typeid typename union using virtual volatile while xor xor_eq",
		Types:     "bool char char8_t char16_t char32_t double float int long short signed unsigned void size_t ssize_t ptrdiff_t wchar_t int8_t int16_t int32_t int64_t uint8_t uint16_t uint32_t uint64_t string string_view vector map set unordered_map unordered_set optional variant unique_ptr shared_ptr",
		Constants: "true false NULL nullptr",
		NameTypes: "class struct union enum namespace concept",
	}

	// CSharp is C#.
	CSharp = &Language{
		Name: "csharp", Aliases: []string{"c#", "cs"}, Files: []string{"*.cs", "*.csx"},
		LineComment: "//", BlockComments: slashStar, Calls: true, Capitals: true, CapitalFunctions: true, Directive: "#",
		Strings: []String{
			{Open: `"""`, Close: `"""`, Raw: true, Lines: true},
			{Open: `@"`, Close: `"`, Raw: true, Doubled: true, Lines: true},
			{Open: `$"`, Close: `"`, Code: [2]string{"{", "}"}},
			doubleQuoted, singleQuoted,
		},
		Keywords:  "abstract as async await base break case catch checked class const continue default delegate do else enum event explicit extern finally fixed for foreach get global goto if implicit in init interface internal is lock nameof namespace new operator out override params partial private protected public readonly record ref required return sealed set sizeof stackalloc static struct switch this throw try typeof unchecked unsafe using var virtual volatile when where while with yield",
		Types:     "bool byte char decimal double dynamic float int long nint nuint object sbyte short string uint ulong ushort void",
		Constants: "true false null",
		NameTypes: "class struct interface enum record namespace new",
	}

	// Java is Java.
	Java = &Language{
		Name: "java", Files: []string{"*.java"},
		LineComment: "//", BlockComments: slashStar, Calls: true, Capitals: true, Attributes: "@",
		Strings:   []String{{Open: `"""`, Close: `"""`, Lines: true}, formatted, singleQuoted},
		Keywords:  "abstract assert break case catch class const continue default do else enum exports extends final finally for goto if implements import instanceof interface module native new non-sealed package permits private protected public record requires return sealed static strictfp super switch synchronized this throw throws transient try var volatile when while yield",
		Types:     "boolean byte char double float int long short void",
		Constants: "true false null",
		NameTypes: "class interface enum record",
	}

	// Kotlin is Kotlin.
	Kotlin = &Language{
		Name: "kotlin", Aliases: []string{"kt"}, Files: []string{"*.kt", "*.kts"},
		LineComment: "//", BlockComments: slashStar, NestedComments: true, Calls: true, Capitals: true, Attributes: "@", Variables: "$",
		Strings: []String{
			{Open: `"""`, Close: `"""`, Raw: true, Lines: true, Variables: true, Code: [2]string{"${", "}"}},
			{Open: `"`, Close: `"`, Variables: true, Code: [2]string{"${", "}"}},
			singleQuoted,
		},
		Keywords:      "abstract actual annotation as break by catch class companion const constructor continue crossinline data do else enum expect external final finally for fun get if import in infix init inline inner interface internal is lateinit noinline object open operator out override package private protected public reified return sealed set super suspend tailrec this throw try typealias val value var vararg when where while",
		Constants:     "true false null",
		NameFunctions: "fun", NameTypes: "class interface object typealias",
	}

	// Swift is Swift.
	Swift = &Language{
		Name: "swift", Files: []string{"*.swift"}, Programs: []string{"swift"},
		LineComment: "//", BlockComments: slashStar, NestedComments: true, Calls: true, Capitals: true, Attributes: "@", Directive: "#",
		Strings: []String{
			{Open: `"""`, Close: `"""`, Lines: true, Code: [2]string{`\(`, ")"}},
			{Open: `"`, Close: `"`, Code: [2]string{`\(`, ")"}},
		},
		Keywords:      "actor any as associatedtype async await borrowing break case catch class consuming continue convenience default defer deinit didSet do else enum extension fallthrough fileprivate final for func get guard if import in indirect infix init inout internal is isolated lazy let mutating nonisolated nonmutating open operator optional override postfix precedencegroup prefix private protocol public repeat required rethrows return self Self set some static struct subscript super switch throw throws try typealias unowned var weak where while willSet",
		Constants:     "true false nil",
		NameFunctions: "func", NameTypes: "class struct enum protocol extension actor typealias",
	}

	// Rust is Rust.
	Rust = &Language{
		Name: "rust", Aliases: []string{"rs"}, Files: []string{"*.rs"},
		LineComment: "//", BlockComments: slashStar, NestedComments: true,
		Calls: true, Capitals: true, Macros: true, Lifetimes: true, Attributes: "#",
		Strings: []String{
			{Open: `r##"`, Close: `"##`, Raw: true, Lines: true},
			{Open: `r#"`, Close: `"#`, Raw: true, Lines: true},
			{Open: `r"`, Close: `"`, Raw: true, Lines: true},
			{Open: `"`, Close: `"`, Lines: true, Code: [2]string{"{", "}"}, Placeholders: true},
			singleQuoted,
		},
		Prefixes:      "b c",
		Keywords:      "as async await break const continue crate dyn else enum extern fn for if impl in let loop macro_rules match mod move mut pub ref return self static struct super trait type union unsafe use where while yield",
		Types:         "bool char f32 f64 i8 i16 i32 i64 i128 isize str u8 u16 u32 u64 u128 usize Self",
		Constants:     "true false None Some Ok Err",
		NameFunctions: "fn", NameTypes: "struct enum trait type union mod",
	}

	// Zig is Zig.
	Zig = &Language{
		Name: "zig", Files: []string{"*.zig", "*.zon"},
		LineComment: "//", Calls: true, Capitals: true, Attributes: "@",
		Strings:       []String{doubleQuoted, singleQuoted},
		Keywords:      "addrspace align allowzero and anyframe anytype asm async await break callconv catch comptime const continue defer else enum errdefer error export extern fn for if inline linksection noalias noinline nosuspend opaque or orelse packed pub resume return struct suspend switch test threadlocal try union unreachable usingnamespace var volatile while",
		Types:         "anyerror anyopaque bool comptime_float comptime_int f16 f32 f64 f80 f128 i8 i16 i32 i64 i128 isize noreturn type u1 u2 u4 u8 u16 u32 u64 u128 usize void",
		Constants:     "true false null undefined",
		NameFunctions: "fn",
	}

	// Dart is Dart.
	Dart = &Language{
		Name: "dart", Files: []string{"*.dart"}, Programs: []string{"dart"},
		LineComment: "//", BlockComments: slashStar, NestedComments: true, Calls: true, Capitals: true, Attributes: "@", Variables: "$", Indent: "  ",
		Strings: []String{
			{Open: `"""`, Close: `"""`, Lines: true, Variables: true, Code: [2]string{"${", "}"}},
			{Open: "'''", Close: "'''", Lines: true, Variables: true, Code: [2]string{"${", "}"}},
			{Open: `"`, Close: `"`, Variables: true, Code: [2]string{"${", "}"}},
			{Open: "'", Close: "'", Variables: true, Code: [2]string{"${", "}"}},
		},
		Prefixes:  "r",
		Keywords:  "abstract as assert async await base break case catch class const continue covariant default deferred do dynamic else enum export extends extension external factory final finally for get hide if implements import in interface is late library mixin new of on operator part required rethrow return sealed set show static super switch sync this throw try typedef var when while with yield",
		Types:     "bool double int num void",
		Constants: "true false null",
		NameTypes: "class enum mixin extension typedef",
	}

	// Scala is Scala.
	Scala = &Language{
		Name: "scala", Files: []string{"*.scala", "*.sc", "*.sbt"}, Programs: []string{"scala"},
		LineComment: "//", BlockComments: slashStar, NestedComments: true, Calls: true, Capitals: true, Attributes: "@", Variables: "$", Indent: "  ",
		Strings: []String{
			{Open: `"""`, Close: `"""`, Raw: true, Lines: true, Variables: true, Code: [2]string{"${", "}"}}, {Open: `"`, Close: `"`, Variables: true, Code: [2]string{"${", "}"}}, singleQuoted,
		},
		Prefixes:      "s f raw",
		Keywords:      "abstract case catch class def derives do else end enum export extends extension final finally for forSome given if implicit import infix inline lazy match new object open opaque override package private protected return sealed super then this throw trait transparent try type using val var while with yield",
		Constants:     "true false null",
		NameFunctions: "def", NameTypes: "class object trait type enum",
	}

	// JavaScript is JavaScript, also with JSX.
	JavaScript = &Language{
		Name: "javascript", Aliases: []string{"js", "jsx", "node", "ecmascript"}, Files: []string{"*.js", "*.mjs", "*.cjs", "*.jsx"},
		Programs:    []string{"node", "bun"},
		LineComment: "//", BlockComments: slashStar, Calls: true, Capitals: true, Regexps: true, Attributes: "@", NameChars: "$",
		Strings:       []String{doubleQuoted, singleQuoted, {Open: "`", Close: "`", Lines: true, Code: [2]string{"${", "}"}}},
		Keywords:      "as async await break case catch class const continue debugger default delete do else export extends finally for from function get if import in instanceof let new of return set static super switch this throw try typeof using var void while with yield",
		Constants:     "true false null undefined NaN Infinity",
		NameFunctions: "function", NameTypes: "class",
	}

	// TypeScript is TypeScript, also with TSX.
	TypeScript = &Language{
		Name: "typescript", Aliases: []string{"ts", "tsx"}, Files: []string{"*.ts", "*.mts", "*.cts", "*.tsx"}, Programs: []string{"deno", "ts-node", "tsx"},
		LineComment: "//", BlockComments: slashStar, Calls: true, Capitals: true, Regexps: true, Attributes: "@", NameChars: "$",
		Strings:       JavaScript.Strings,
		Keywords:      JavaScript.Keywords + " abstract asserts declare enum implements infer interface is keyof module namespace override private protected public readonly satisfies type unique",
		Types:         "any bigint boolean never number object string symbol unknown",
		Constants:     JavaScript.Constants,
		NameFunctions: "function", NameTypes: "class interface type enum namespace",
	}

	// PHP is PHP, without the HTML around it.
	PHP = &Language{
		Name: "php", Files: []string{"*.php", "*.phtml"}, Programs: []string{"php"},
		LineComment: "//", LineComments: []string{"#"}, BlockComments: slashStar, Calls: true, Capitals: true, Variables: "$", IgnoreCase: true, HereDoc: "<<<",
		Strings:       []String{{Open: `"`, Close: `"`, Lines: true, Variables: true, Code: [2]string{"{", "}"}}, {Open: "'", Close: "'", Lines: true}},
		Keywords:      "abstract and array as break callable case catch class clone const continue declare default do echo else elseif empty enddeclare endfor endforeach endif endswitch endwhile enum exit extends final finally fn for foreach function global goto if implements include include_once instanceof insteadof interface isset list match namespace new or print private protected public readonly require require_once return static switch throw trait try unset use var while xor yield",
		Types:         "bool float int iterable mixed never object string void",
		Constants:     "true false null self parent",
		NameFunctions: "function", NameTypes: "class interface trait enum namespace",
	}

	// Python is Python.
	Python = &Language{
		Name: "python", Aliases: []string{"py", "python3", "mojo", "cython"}, Files: []string{"*.py", "*.pyi", "*.pyw", "*.pyx", "*.pxd", "*.mojo", "SConstruct"}, Programs: []string{"python", "uv"},
		LineComment: "#", Calls: true, Capitals: true, Attributes: "@", Indent: "    ", IndentAfter: "{[(:",
		Strings: []String{
			{Open: `"""`, Close: `"""`, Lines: true}, {Open: "'''", Close: "'''", Lines: true}, formatted, {Open: "'", Close: "'", Format: true},
		},
		Prefixes:      "r R b B f F u U t br Br bR BR rb rB Rb RB fr Fr fR FR rf rF Rf RF",
		Keywords:      "and as assert async await break case class continue def del elif else except finally for from global if import in is lambda match nonlocal not or pass raise return try type while with yield",
		Types:         "bool bytearray bytes complex dict float frozenset int list object set str tuple",
		Constants:     "True False None NotImplemented Ellipsis self cls",
		NameFunctions: "def", NameTypes: "class type",
	}

	// Ruby is Ruby.
	Ruby = &Language{
		Name: "ruby", Aliases: []string{"rb"}, Files: []string{"*.rb", "*.rake", "*.gemspec", "Gemfile", "Rakefile", "Vagrantfile", "Brewfile"},
		Programs:    []string{"ruby"},
		LineComment: "#", BlockComments: [][2]string{{"=begin", "=end"}}, Calls: true, Capitals: true, Regexps: true,
		Variables: "$@", Symbols: ":", HereDoc: "<<", Indent: "  ", IndentAfter: "{[(|", NameChars: "?",
		Strings:       []String{{Open: `"`, Close: `"`, Lines: true, Code: [2]string{"#{", "}"}}, {Open: "'", Close: "'", Lines: true}, doubleBacktick},
		Keywords:      "BEGIN END alias and begin break case class def defined? do else elsif end ensure extend for if in include module next not or prepend private protected public raise redo rescue retry return self super then undef unless until when while yield require require_relative attr_accessor attr_reader attr_writer",
		Constants:     "true false nil __FILE__ __LINE__",
		NameFunctions: "def", NameTypes: "class module",
	}

	// Lua is Lua.
	Lua = &Language{
		Name: "lua", Files: []string{"*.lua"}, Programs: []string{"lua", "luajit"},
		LineComment: "--", BlockComments: [][2]string{{"--[[", "]]"}, {"--[=[", "]=]"}}, Calls: true, Upper: true, IndentAfter: "{[(",
		Strings:       []String{formatted, {Open: "'", Close: "'", Format: true}, {Open: "[[", Close: "]]", Raw: true, Lines: true}, {Open: "[=[", Close: "]=]", Raw: true, Lines: true}},
		Keywords:      "and break do else elseif end for function goto if in local not or repeat return then until while",
		Constants:     "true false nil self",
		NameFunctions: "function",
	}

	// Perl is Perl.
	Perl = &Language{
		Name: "perl", Aliases: []string{"pl"}, Files: []string{"*.pl", "*.pm", "*.t"}, Programs: []string{"perl"},
		LineComment: "#", BlockComments: [][2]string{{"=pod", "=cut"}, {"=head1", "=cut"}}, SpacedComments: true, Calls: true, Upper: true, Regexps: true,
		Variables: "$@%", HereDoc: "<<",
		Strings:       []String{{Open: `"`, Close: `"`, Lines: true, Variables: true}, {Open: "'", Close: "'", Lines: true}},
		Keywords:      "and cmp continue die do each else elsif eq eval for foreach ge given gt if last le local lt my ne next no not or our package print printf redo require return say state sub unless until use wantarray warn when while x xor",
		Functions:     "abs bless chomp chop chr close defined delete exists grep hex index int join keys lc length map oct open ord pop pos push qw rand read ref reverse rindex shift sort splice split sprintf substr uc unlink unshift values",
		NameFunctions: "sub", NameTypes: "package",
	}

	// Elixir is Elixir.
	Elixir = &Language{
		Name: "elixir", Aliases: []string{"ex", "exs"}, Files: []string{"*.ex", "*.exs"}, Programs: []string{"elixir"},
		LineComment: "#", Calls: true, Capitals: true, Attributes: "@", Symbols: ":", NameChars: "?", Indent: "  ",
		Strings:       []String{{Open: `"""`, Close: `"""`, Lines: true, Code: [2]string{"#{", "}"}}, {Open: `"`, Close: `"`, Lines: true, Code: [2]string{"#{", "}"}}, singleQuoted},
		Keywords:      "after alias and case catch cond def defdelegate defexception defguard defimpl defmacro defmodule defp defprotocol defstruct do else end fn for if import in not or quote raise receive require rescue super try unless unquote use when with",
		Constants:     "true false nil",
		NameFunctions: "def defp defmacro defguard", NameTypes: "defmodule defprotocol defimpl",
	}

	// Haskell is Haskell.
	Haskell = &Language{
		Name: "haskell", Aliases: []string{"hs"}, Files: []string{"*.hs", "*.lhs"}, Programs: []string{"runhaskell", "stack"},
		LineComment: "--", BlockComments: [][2]string{{"{-", "-}"}}, NestedComments: true, Capitals: true, Lifetimes: true, NameChars: "'",
		Strings:  []String{doubleQuoted, singleQuoted},
		Keywords: "as case class data default deriving do else family forall foreign hiding if import in infix infixl infixr instance let module newtype of qualified then type where",
	}

	// Shell is the language of sh, bash, zsh and the like.
	Shell = &Language{
		Name: "shell", Aliases: []string{"sh", "bash", "zsh", "ksh", "shellscript", "console"},
		Files:       []string{"*.sh", "*.bash", "*.zsh", "*.ksh", ".bashrc", ".bash_profile", ".profile", ".zshrc", ".zshenv", ".envrc", ".env", ".env.*", "PKGBUILD"},
		Programs:    []string{"sh", "bash", "zsh", "ksh", "dash", "ash"},
		LineComment: "#", SpacedComments: true, Variables: "$", HereDoc: "<<", NameChars: "-", IndentAfter: "{(",
		Strings: []String{
			{Open: `"`, Close: `"`, Lines: true, Variables: true, Code: [2]string{"$(", ")"}},
			{Open: "$'", Close: "'"},
			{Open: "'", Close: "'", Raw: true, Lines: true},
		},
		Keywords:      "break case continue declare do done elif else esac exit export fi for function if in local readonly return select then time trap typeset unset until while",
		Functions:     "alias bg bind builtin cat cd chmod chown command cp curl echo eval exec false fg find getopts git grep hash head jobs kill let ln ls mkdir mktemp mv popd printf pushd pwd read rm sed set shift sleep sort source sudo tail tee test touch tr true type ulimit umask unalias uniq wait wc xargs",
		NameFunctions: "function",
	}

	// PowerShell is PowerShell.
	PowerShell = &Language{
		Name: "powershell", Aliases: []string{"ps1", "pwsh"}, Files: []string{"*.ps1", "*.psm1", "*.psd1"}, Programs: []string{"pwsh"},
		LineComment: "#", BlockComments: [][2]string{{"<#", "#>"}}, IgnoreCase: true, Variables: "$", NameChars: "-", Calls: true,
		Strings: []String{
			{Open: `@"`, Close: `"@`, Raw: true, Lines: true, Variables: true},
			{Open: "@'", Close: "'@", Raw: true, Lines: true},
			{Open: `"`, Close: `"`, Raw: true, Doubled: true, Lines: true, Variables: true},
			{Open: "'", Close: "'", Raw: true, Doubled: true, Lines: true},
		},
		Keywords:      "begin break catch class continue data do dynamicparam else elseif end enum exit filter finally for foreach from function hidden if in param process return static switch throw trap try until using while -and -or -not -eq -ne -gt -ge -lt -le -like -notlike -match -notmatch -contains -in -is -as",
		NameFunctions: "function filter", NameTypes: "class enum",
	}

	// SQL is SQL, with words of the common databases.
	SQL = &Language{
		Name: "sql", Aliases: []string{"postgresql", "postgres", "mysql", "sqlite"}, Files: []string{"*.sql", "*.ddl", "*.psql"},
		LineComment: "--", BlockComments: slashStar, IgnoreCase: true, Calls: true, Variables: "$@", IndentAfter: "(",
		Strings:   []String{{Open: "'", Close: "'", Raw: true, Doubled: true, Lines: true}, {Open: `"`, Close: `"`, Raw: true, Doubled: true}, {Open: "`", Close: "`", Raw: true}, {Open: "$$", Close: "$$", Raw: true, Lines: true}},
		Keywords:  "add all alter analyze and any as asc begin between by cascade case cast check collate column commit concurrently conflict constraint create cross current database default deferrable delete desc distinct do drop each else end escape except execute exists explain extension fetch filter following for foreign from full function generated grant group having if ignore ilike immediate in index inner insert intersect into is isolation join key language lateral left level like limit local lock materialized merge natural no not nothing nulls of offset on only or order outer over partition policy preceding primary procedure range recursive references refresh release rename replace restrict return returning returns revoke right role rollback row rows savepoint schema select sequence set show some start statement table temp temporary then to transaction trigger truncate type union unique unlogged update using vacuum values view volatile when where window with within",
		Types:     "bigint bigserial binary bit blob boolean bool box bytea char character cidr date datetime decimal double enum float inet int integer interval json jsonb macaddr money numeric point precision real serial smallint text time timestamp timestamptz tinyint uuid varbinary varchar varying xml zone",
		Constants: "true false null unknown current_date current_time current_timestamp current_user",
	}

	// JSON is JSON, also with comments.
	JSON = &Language{
		Name: "json", Aliases: []string{"jsonc", "json5", "jsonl", "ndjson"},
		Files:       []string{"*.json", "*.jsonc", "*.json5", "*.jsonl", "*.ndjson", "*.geojson", "*.webmanifest", "*.tfstate", ".prettierrc", ".babelrc", "flake.lock"},
		LineComment: "//", BlockComments: slashStar, Keys: ":", IndentAfter: "{[",
		Strings:   []String{doubleQuoted, singleQuoted},
		Constants: "true false null",
	}

	// TOML is TOML.
	TOML = &Language{
		Name: "toml", Files: []string{"*.toml", "Cargo.lock", "poetry.lock", "uv.lock", "Pipfile"},
		LineComment: "#", Keys: "=.", NameChars: "-", Sections: true, IndentAfter: "{[",
		Strings: []String{
			{Open: `"""`, Close: `"""`, Lines: true}, {Open: "'''", Close: "'''", Raw: true, Lines: true}, doubleQuoted, {Open: "'", Close: "'", Raw: true},
		},
		Constants: "true false inf nan",
	}

	// INI is what many settings files are in, such as those of systemd and git.
	INI = &Language{
		Name: "ini", Aliases: []string{"conf", "cfg", "properties", "systemd", "desktop", "editorconfig", "gitconfig"},
		Files: []string{
			"*.ini", "*.conf", "*.cfg", "*.properties", "*.service", "*.timer", "*.socket", "*.mount", "*.desktop",
			".editorconfig", ".gitconfig", ".gitmodules", ".npmrc",
		},
		LineComment: "#", LineComments: []string{";"}, SpacedComments: true, Keys: "=:", NameChars: "-.", Sections: true, IgnoreCase: true,
		Strings:   []String{doubleQuoted},
		Constants: "true false yes no on off",
	}

	// HCL is the language of Terraform and the like.
	HCL = &Language{
		Name: "hcl", Aliases: []string{"terraform", "tf"}, Files: []string{"*.hcl", "*.tf", "*.tfvars", "*.nomad"},
		LineComment: "#", LineComments: []string{"//"}, BlockComments: slashStar, Calls: true, Keys: "=", NameChars: "-", HereDoc: "<<", Indent: "  ",
		Strings:   []String{{Open: `"`, Close: `"`, Code: [2]string{"${", "}"}}},
		Keywords:  "check data dynamic for for_each if in import locals module moved output provider provisioner resource terraform variable",
		Types:     "any bool list map number object set string tuple",
		Constants: "true false null",
	}

	// Nix is the language of Nix.
	Nix = &Language{
		Name: "nix", Files: []string{"*.nix"},
		LineComment: "#", BlockComments: slashStar, Keys: "=", NameChars: "-'", Indent: "  ",
		Strings:   []String{{Open: `"`, Close: `"`, Lines: true, Code: [2]string{"${", "}"}}, {Open: "''", Close: "''", Raw: true, Lines: true, Code: [2]string{"${", "}"}}},
		Keywords:  "assert else if in inherit let or rec then with",
		Functions: "abort builtins import map toString throw",
		Constants: "true false null",
	}

	// Protobuf is the language of Protocol Buffers.
	Protobuf = &Language{
		Name: "protobuf", Aliases: []string{"proto"}, Files: []string{"*.proto"},
		LineComment: "//", BlockComments: slashStar, Capitals: true, Indent: "  ",
		Strings:       []String{doubleQuoted, singleQuoted},
		Keywords:      "edition enum extend extensions import map max message oneof option optional package public repeated required reserved returns rpc service stream syntax to weak",
		Types:         "bool bytes double fixed32 fixed64 float int32 int64 sfixed32 sfixed64 sint32 sint64 string uint32 uint64",
		Constants:     "true false",
		NameFunctions: "rpc", NameTypes: "message enum service",
	}

	// GraphQL is GraphQL.
	GraphQL = &Language{
		Name: "graphql", Aliases: []string{"gql"}, Files: []string{"*.graphql", "*.gql", "*.graphqls"},
		LineComment: "#", Capitals: true, Variables: "$", Attributes: "@", Keys: ":", Indent: "  ",
		Strings:   []String{{Open: `"""`, Close: `"""`, Lines: true}, doubleQuoted},
		Keywords:  "directive enum extend fragment implements input interface mutation on query repeatable scalar schema subscription type union",
		Constants: "true false null",
		NameTypes: "type input interface enum union scalar fragment", NameFunctions: "query mutation subscription",
	}

	// Makefile is the language of make.
	Makefile = &Language{
		Name: "makefile", Aliases: []string{"make", "mk"}, Files: []string{"Makefile", "makefile", "GNUmakefile", "*.mk", "*.mak"}, Programs: []string{"make"},
		LineComment: "#", SpacedComments: true, Variables: "$", Targets: true, FirstKeywords: true, Keys: "=", NameChars: "-", Indent: "\t", IndentAfter: ":",
		Strings:  []String{{Open: `"`, Close: `"`, Variables: true}, {Open: "'", Close: "'", Raw: true}},
		Keywords: "define else endef endif export ifdef ifeq ifndef ifneq include override unexport vpath",
	}

	// Dockerfile is the language of container images.
	Dockerfile = &Language{
		Name: "dockerfile", Aliases: []string{"docker", "containerfile"}, Files: []string{"Dockerfile", "Dockerfile.*", "*.dockerfile", "Containerfile", "Containerfile.*"},
		LineComment: "#", SpacedComments: true, IgnoreCase: true, FirstKeywords: true, Variables: "$", HereDoc: "<<", NameChars: "-", Keys: "=",
		Strings:  []String{{Open: `"`, Close: `"`, Variables: true}, {Open: "'", Close: "'", Raw: true}},
		Keywords: "add arg as cmd copy entrypoint env expose from healthcheck label maintainer onbuild run shell stopsignal user volume workdir",
	}

	// R is R.
	R = &Language{
		Name: "r", Aliases: []string{"rscript"}, Files: []string{"*.r", "*.R", ".Rprofile"}, Programs: []string{"Rscript"},
		LineComment: "#", Calls: true, NameChars: ".", Indent: "  ",
		Strings:   []String{{Open: `"`, Close: `"`, Lines: true, Format: true}, {Open: "'", Close: "'", Lines: true}},
		Keywords:  "break else for function if in next repeat return while",
		Constants: "TRUE FALSE NULL NA NaN Inf",
	}

	// Julia is Julia.
	Julia = &Language{
		Name: "julia", Aliases: []string{"jl"}, Files: []string{"*.jl"}, Programs: []string{"julia"},
		LineComment: "#", BlockComments: [][2]string{{"#=", "=#"}}, NestedComments: true, Calls: true, Capitals: true, Attributes: "@", Variables: "$", Symbols: ":", NameChars: "!",
		Strings:       []String{{Open: `"""`, Close: `"""`, Lines: true, Variables: true, Code: [2]string{"$(", ")"}}, {Open: `"`, Close: `"`, Lines: true, Variables: true, Code: [2]string{"$(", ")"}}},
		Prefixes:      "r b raw",
		Keywords:      "abstract baremodule begin break catch const continue do else elseif end export finally for function global if import in isa let local macro module mutable primitive quote return struct try type using where while",
		Constants:     "true false nothing missing",
		NameFunctions: "function macro", NameTypes: "struct module type",
	}

	doubleBacktick = String{Open: "`", Close: "`"}
)
