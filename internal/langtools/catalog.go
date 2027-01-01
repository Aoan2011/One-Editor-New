// Package langtools ships the built-in Language Tools catalog: language
// servers, external formatters and debug adapters with their language and
// extension mappings, root markers, initialization options, settings and
// install links. The catalog is data-only; the app detects whether each
// executable exists on PATH and writes selected servers into lspServers.
package langtools

import (
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/one-editor-new/one-editor-new/internal/config"
)

// Language maps one language id to the file extensions it owns in the
// catalog.
type Language struct {
	ID         string
	Extensions []string
}

// Server describes one language server in the built-in catalog.
type Server struct {
	ID                    string
	Name                  string
	Description           string
	Command               string
	Languages             []Language
	RootMarkers           []string
	InitializationOptions map[string]any
	Settings              map[string]any
	// Overrides carries per-language initialization/settings tweaks merged on
	// top of InitializationOptions when the server starts for that language.
	Overrides  map[string]map[string]any
	InlayHints *bool
	InstallURL string
}

// Tool describes one formatter or debug adapter catalog entry.
type Tool struct {
	ID          string
	Name        string
	Description string
	Command     string
	Languages   []string
	InstallURL  string
}

// LanguageIDs returns the language ids served by s in catalog order.
func (s Server) LanguageIDs() []string {
	out := make([]string, 0, len(s.Languages))
	for _, l := range s.Languages {
		if l.ID != "" {
			out = append(out, l.ID)
		}
	}
	return out
}

// Extensions returns every file extension mapped to lang, or all mapped
// extensions when lang is empty.
func (s Server) Extensions(lang string) []string {
	var out []string
	for _, l := range s.Languages {
		if lang != "" && l.ID != lang {
			continue
		}
		out = append(out, l.Extensions...)
	}
	return out
}

// Executable returns the first field of the command line (the binary looked up
// on PATH).
func (s Server) Executable() string {
	parts := strings.Fields(s.Command)
	if len(parts) == 0 {
		return ""
	}
	return parts[0]
}

// InitializationOptionsFor returns the server's initialization options merged
// with any per-language override for lang.
func (s Server) InitializationOptionsFor(lang string) map[string]any {
	base := cloneMap(s.InitializationOptions)
	if ov := s.Overrides[strings.ToLower(lang)]; len(ov) > 0 {
		if base == nil {
			base = map[string]any{}
		}
		for k, v := range cloneMap(ov) {
			base[k] = v
		}
	}
	return base
}

// ToConfig converts s into the lspServers settings entry written when the
// entry is enabled.
func (s Server) ToConfig() config.LSPServerConfig {
	cfg := config.LSPServerConfig{
		ID:                    s.ID,
		Command:               s.Command,
		Languages:             s.LanguageIDs(),
		RootMarkers:           append([]string(nil), s.RootMarkers...),
		InitializationOptions: cloneMap(s.InitializationOptions),
		Settings:              cloneMap(s.Settings),
	}
	if s.InlayHints != nil {
		v := *s.InlayHints
		cfg.InlayHints = &v
	}
	return cfg
}

// ToolConvertedCommand returns the executable of a tool.
func (t Tool) Executable() string {
	parts := strings.Fields(t.Command)
	if len(parts) == 0 {
		return ""
	}
	return parts[0]
}

func cloneMap(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = cloneValue(v)
	}
	return out
}

func cloneValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		return cloneMap(x)
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = cloneValue(item)
		}
		return out
	default:
		return v
	}
}

func boolPtr(v bool) *bool { return &v }

func lang(id string, exts ...string) Language {
	return Language{ID: id, Extensions: exts}
}

// catalogServers is the built-in LSP server catalog (28 entries).
func catalogServers() []Server {
	return []Server{
		{
			ID: "gopls", Name: "Go (gopls)", Description: "Official Go language server",
			Command: "gopls", Languages: []Language{lang("go", ".go")},
			RootMarkers:           []string{"go.mod", "go.work", ".git"},
			InitializationOptions: map[string]any{"usePlaceholders": true},
			Settings:              map[string]any{"gopls": map[string]any{"usePlaceholders": true, "staticcheck": false}},
			InlayHints:            boolPtr(true),
			InstallURL:            "https://pkg.go.dev/golang.org/x/tools/gopls#readme",
		},
		{
			ID: "typescript-language-server", Name: "TypeScript/JavaScript", Description: "TypeScript and JavaScript language server",
			Command: "typescript-language-server --stdio",
			Languages: []Language{
				lang("typescript", ".ts", ".mts", ".cts"),
				lang("tsx", ".tsx"),
				lang("javascript", ".js", ".mjs", ".cjs"),
				lang("jsx", ".jsx"),
			},
			RootMarkers:           []string{"tsconfig.json", "jsconfig.json", "package.json", ".git"},
			InitializationOptions: map[string]any{"hostInfo": "one-editor-new"},
			Settings: map[string]any{"typescript": map[string]any{
				"inlayHints": map[string]any{"parameterNames": map[string]any{"enabled": "literals"}},
			}},
			Overrides: map[string]map[string]any{
				"tsx": {"typescript": map[string]any{"inlayHints": map[string]any{"parameterNames": map[string]any{"enabled": "all"}}}},
				"jsx": {"typescript": map[string]any{"inlayHints": map[string]any{"parameterNames": map[string]any{"enabled": "all"}}}},
			},
			InlayHints: boolPtr(true),
			InstallURL: "https://github.com/typescript-language-server/typescript-language-server#installation",
		},
		{
			ID: "pyright", Name: "Python (Pyright)", Description: "Static type checker and language server for Python",
			Command: "pyright-langserver --stdio", Languages: []Language{lang("python", ".py", ".pyi")},
			RootMarkers:           []string{"pyproject.toml", "pyrightconfig.json", "setup.py", "requirements.txt"},
			InitializationOptions: map[string]any{"python": map[string]any{"analysis": map[string]any{"typeCheckingMode": "basic"}}},
			Settings: map[string]any{"python": map[string]any{"analysis": map[string]any{
				"typeCheckingMode": "basic",
				"inlayHints":       map[string]any{"variableTypes": true, "callArgumentNames": true, "returnTypes": true},
			}}},
			InlayHints: boolPtr(true),
			InstallURL: "https://github.com/microsoft/pyright#installation",
		},
		{
			ID: "clangd", Name: "C/C++ (clangd)", Description: "LLVM C/C++ language server",
			Command: "clangd", Languages: []Language{lang("c", ".c", ".h"), lang("cpp", ".cc", ".cpp", ".cxx", ".hpp", ".hh", ".hxx")},
			RootMarkers:           []string{"compile_commands.json", "CMakeLists.txt", ".clangd", ".git"},
			InitializationOptions: map[string]any{"clangdFileStatus": true},
			Settings:              map[string]any{"clangd": map[string]any{"arguments": []any{"--background-index"}}},
			InlayHints:            boolPtr(true),
			InstallURL:            "https://clangd.llvm.org/installation",
		},
		{
			ID: "rust-analyzer", Name: "Rust (rust-analyzer)", Description: "Rust language server",
			Command: "rust-analyzer", Languages: []Language{lang("rust", ".rs")},
			RootMarkers:           []string{"Cargo.toml", "rust-toolchain.toml", ".git"},
			InitializationOptions: map[string]any{"cargo": map[string]any{"buildScripts": map[string]any{"enable": true}}, "procMacro": map[string]any{"enable": true}},
			Settings: map[string]any{"rust-analyzer": map[string]any{
				"inlayHints": map[string]any{"typeHints": true, "parameterHints": true, "chainingHints": true},
			}},
			InlayHints: boolPtr(true),
			InstallURL: "https://rust-analyzer.github.io/manual.html#installation",
		},
		{
			ID: "jdtls", Name: "Java (jdtls)", Description: "Eclipse JDT language server for Java",
			Command: "jdtls", Languages: []Language{lang("java", ".java")},
			RootMarkers:           []string{"pom.xml", "build.gradle", "build.gradle.kts", ".project"},
			InitializationOptions: map[string]any{"java": map[string]any{"signatureHelp": map[string]any{"enabled": true}}},
			Settings:              map[string]any{"java": map[string]any{"signatureHelp": map[string]any{"enabled": true}}},
			InstallURL:            "https://github.com/eclipse-jdtls/eclipse.jdt.ls#installation",
		},
		{
			ID: "omnisharp", Name: "C# (OmniSharp)", Description: "C# language server",
			Command: "omnisharp --languageserver", Languages: []Language{lang("csharp", ".cs", ".csproj", ".sln")},
			RootMarkers: []string{"*.sln", "*.csproj", "global.json", ".git"},
			Settings:    map[string]any{"csharp": map[string]any{"enableRoslynAnalyzers": true}},
			InstallURL:  "https://github.com/OmniSharp/omnisharp-roslyn",
		},
		{
			ID: "lua-language-server", Name: "Lua", Description: "Sumneko/LuaLS language server",
			Command: "lua-language-server", Languages: []Language{lang("lua", ".lua")},
			RootMarkers:           []string{".luarc.json", ".luarc.jsonc", "stylua.toml", ".git"},
			InitializationOptions: map[string]any{"Lua": map[string]any{"hint": map[string]any{"enable": true}}},
			Settings:              map[string]any{"Lua": map[string]any{"hint": map[string]any{"enable": true}}},
			InstallURL:            "https://github.com/LuaLS/lua-language-server/wiki/Build-and-Run",
		},
		{
			ID: "ruby-lsp", Name: "Ruby (ruby-lsp)", Description: "Shopify Ruby language server",
			Command: "ruby-lsp", Languages: []Language{lang("ruby", ".rb", ".rake", ".gemspec")},
			RootMarkers: []string{"Gemfile", "Rakefile", ".ruby-version"},
			Settings:    map[string]any{"rubyLsp": map[string]any{"enabledFeatures": map[string]any{"inlayHint": true}}},
			InstallURL:  "https://github.com/Shopify/ruby-lsp",
		},
		{
			ID: "phpactor", Name: "PHP (phpactor)", Description: "PHP language server",
			Command: "phpactor language-server", Languages: []Language{lang("php", ".php")},
			RootMarkers: []string{"composer.json", ".git"},
			Settings:    map[string]any{"phpactor": map[string]any{"language_server_phpstan_enabled": false}},
			InstallURL:  "https://phpactor.readthedocs.io/en/master/usage/language-server.html",
		},
		{
			ID: "bash-language-server", Name: "Shell (bash-language-server)", Description: "Bash/sh language server",
			Command: "bash-language-server start", Languages: []Language{lang("shell", ".sh", ".bash", ".zsh")},
			RootMarkers: []string{".shellcheckrc", ".git"},
			Settings:    map[string]any{"bashIde": map[string]any{"shellcheckEnabled": true}},
			InstallURL:  "https://github.com/bash-lsp/bash-language-server#installation",
		},
		{
			ID: "yaml-language-server", Name: "YAML", Description: "Red Hat YAML language server",
			Command: "yaml-language-server --stdio", Languages: []Language{lang("yaml", ".yaml", ".yml")},
			RootMarkers:           []string{".yamllint", ".yamllint.yaml", ".git"},
			InitializationOptions: map[string]any{"yaml": map[string]any{"schemaStore": map[string]any{"enable": true}}},
			Settings:              map[string]any{"yaml": map[string]any{"validate": true, "hover": true}},
			InstallURL:            "https://github.com/redhat-developer/yaml-language-server",
		},
		{
			ID: "vscode-json-language-server", Name: "JSON", Description: "VS Code JSON language server",
			Command: "vscode-json-language-server --stdio", Languages: []Language{lang("json", ".json", ".jsonc")},
			RootMarkers: []string{"tsconfig.json", "package.json", ".git"},
			Settings:    map[string]any{"json": map[string]any{"validate": map[string]any{"enable": true}}},
			InstallURL:  "https://github.com/microsoft/vscode-languageserver-node",
		},
		{
			ID: "vscode-css-language-server", Name: "CSS/SCSS/Less", Description: "VS Code stylesheet language server",
			Command:     "vscode-css-language-server --stdio",
			Languages:   []Language{lang("css", ".css"), lang("scss", ".scss"), lang("less", ".less")},
			RootMarkers: []string{"package.json", ".git"},
			Settings:    map[string]any{"css": map[string]any{"validate": true}, "scss": map[string]any{"validate": true}},
			InstallURL:  "https://github.com/microsoft/vscode-languageserver-node",
		},
		{
			ID: "vscode-html-language-server", Name: "HTML", Description: "VS Code HTML language server",
			Command: "vscode-html-language-server --stdio", Languages: []Language{lang("html", ".html", ".htm")},
			RootMarkers: []string{"package.json", ".git"},
			Settings:    map[string]any{"html": map[string]any{"suggest": map[string]any{"html5": true}}},
			InstallURL:  "https://github.com/microsoft/vscode-languageserver-node",
		},
		{
			ID: "vscode-markdown-language-server", Name: "Markdown", Description: "VS Code Markdown language server",
			Command: "vscode-markdown-language-server --stdio", Languages: []Language{lang("markdown", ".md", ".markdown")},
			RootMarkers: []string{".git", "README.md"},
			Settings:    map[string]any{"markdown": map[string]any{"validate": true}},
			InstallURL:  "https://github.com/microsoft/vscode-markdown-languageservice",
		},
		{
			ID: "tailwindcss-language-server", Name: "Tailwind CSS", Description: "Tailwind CSS IntelliSense language server",
			Command:     "tailwindcss-language-server --stdio",
			Languages:   []Language{lang("tailwindcss", ".css", ".pcss")},
			RootMarkers: []string{"tailwind.config.js", "tailwind.config.ts", "package.json"},
			Settings:    map[string]any{"tailwindCSS": map[string]any{"validate": true}},
			InstallURL:  "https://github.com/tailwindlabs/tailwindcss-intellisense",
		},
		{
			ID: "texlab", Name: "LaTeX (texlab)", Description: "LaTeX language server",
			Command: "texlab", Languages: []Language{lang("latex", ".tex", ".bib", ".sty", ".cls")},
			RootMarkers: []string{".latexmkrc", "latexmkrc", ".git"},
			Settings:    map[string]any{"texlab": map[string]any{"build": map[string]any{"onSave": false}}},
			InstallURL:  "https://github.com/latex-lsp/texlab#installation",
		},
		{
			ID: "terraform-ls", Name: "Terraform", Description: "HashiCorp Terraform language server",
			Command:     "terraform-ls serve",
			Languages:   []Language{lang("terraform", ".tf", ".tfvars"), lang("hcl", ".hcl")},
			RootMarkers: []string{".terraform", ".terraform.lock.hcl", "*.tf"},
			Settings:    map[string]any{"terraform": map[string]any{"experimentalFeatures": map[string]any{"validateOnSave": true}}},
			InstallURL:  "https://github.com/hashicorp/terraform-ls",
		},
		{
			ID: "dockerfile-language-server", Name: "Dockerfile", Description: "Dockerfile language server",
			Command:     "docker-langserver --stdio",
			Languages:   []Language{lang("dockerfile", ".dockerfile")},
			RootMarkers: []string{"Dockerfile", "compose.yaml", ".git"},
			Settings:    map[string]any{"dockerfile": map[string]any{"validate": true}},
			InstallURL:  "https://github.com/rcjsuen/dockerfile-language-server",
		},
		{
			ID: "sqls", Name: "SQL (sqls)", Description: "SQL language server",
			Command: "sqls", Languages: []Language{lang("sql", ".sql")},
			RootMarkers: []string{".sqls.yml", ".git"},
			Settings:    map[string]any{"sqls": map[string]any{"lowerCaseKeywords": false}},
			InstallURL:  "https://github.com/sqls-server/sqls",
		},
		{
			ID: "elixir-ls", Name: "Elixir (ElixirLS)", Description: "Elixir language server",
			Command: "language_server.sh", Languages: []Language{lang("elixir", ".ex", ".exs")},
			RootMarkers: []string{"mix.exs", ".git"},
			Settings:    map[string]any{"elixirLS": map[string]any{"dialyzerEnabled": true}},
			InstallURL:  "https://github.com/elixir-lsp/elixir-ls",
		},
		{
			ID: "gleam", Name: "Gleam", Description: "Gleam language server",
			Command: "gleam lsp", Languages: []Language{lang("gleam", ".gleam")},
			RootMarkers: []string{"gleam.toml", ".git"},
			InstallURL:  "https://gleam.run/",
		},
		{
			ID: "zls", Name: "Zig (zls)", Description: "Zig language server",
			Command: "zls", Languages: []Language{lang("zig", ".zig")},
			RootMarkers: []string{"build.zig", "build.zig.zon"},
			Settings:    map[string]any{"zls": map[string]any{"enable_inlay_hints": true}},
			InlayHints:  boolPtr(true),
			InstallURL:  "https://github.com/zigtools/zls",
		},
		{
			ID: "dart", Name: "Dart", Description: "Dart analysis server",
			Command: "dart language-server --protocol=lsp", Languages: []Language{lang("dart", ".dart")},
			RootMarkers: []string{"pubspec.yaml", "analysis_options.yaml"},
			Settings:    map[string]any{"dart": map[string]any{"analysisExcludedFolders": []any{}}},
			InstallURL:  "https://dart.dev/tools/analysis",
		},
		{
			ID: "vue-language-server", Name: "Vue", Description: "Vue language server",
			Command: "vue-language-server --stdio", Languages: []Language{lang("vue", ".vue")},
			RootMarkers: []string{"package.json", "vite.config.ts", "vue.config.js"},
			Settings:    map[string]any{"vue": map[string]any{"inlayHints": map[string]any{"ref": true}}},
			InstallURL:  "https://github.com/vuejs/language-tools",
		},
		{
			ID: "svelte-language-server", Name: "Svelte", Description: "Svelte language server",
			Command: "svelteserver --stdio", Languages: []Language{lang("svelte", ".svelte")},
			RootMarkers: []string{"svelte.config.js", "svelte.config.ts", "package.json"},
			Settings:    map[string]any{"svelte": map[string]any{"plugin": map[string]any{"typescript": map[string]any{"enabled": true}}}},
			InstallURL:  "https://github.com/sveltejs/language-tools",
		},
		{
			ID: "astro-ls", Name: "Astro", Description: "Astro language server",
			Command: "astro-ls --stdio", Languages: []Language{lang("astro", ".astro")},
			RootMarkers: []string{"astro.config.mjs", "astro.config.ts", "package.json"},
			Settings:    map[string]any{"astro": map[string]any{"typescript": map[string]any{"enabled": true}}},
			InstallURL:  "https://github.com/withastro/language-tools",
		},
		{
			ID: "kotlin-language-server", Name: "Kotlin", Description: "Kotlin language server",
			Command:     "kotlin-language-server",
			Languages:   []Language{lang("kotlin", ".kt", ".kts")},
			RootMarkers: []string{"build.gradle.kts", "settings.gradle.kts", "pom.xml"},
			Settings:    map[string]any{"kotlin": map[string]any{"inlayHints": map[string]any{"enabled": true}}},
			InlayHints:  boolPtr(true),
			InstallURL:  "https://github.com/fwcd/kotlin-language-server",
		},
		{
			ID: "sourcekit-lsp", Name: "Swift (sourcekit-lsp)", Description: "Swift language server",
			Command: "sourcekit-lsp", Languages: []Language{lang("swift", ".swift")},
			RootMarkers: []string{"Package.swift", ".git"},
			Settings:    map[string]any{"sourcekit-lsp": map[string]any{"inlayHints": map[string]any{"enabled": true}}},
			InstallURL:  "https://github.com/swiftlang/sourcekit-lsp",
		},
	}
}

// Servers returns a copy of the built-in LSP server catalog.
func Servers() []Server {
	in := catalogServers()
	out := make([]Server, len(in))
	for i, s := range in {
		out[i] = cloneServer(s)
	}
	return out
}

func cloneServer(s Server) Server {
	out := s
	out.Languages = make([]Language, len(s.Languages))
	for i, l := range s.Languages {
		out.Languages[i] = Language{ID: l.ID, Extensions: append([]string(nil), l.Extensions...)}
	}
	out.RootMarkers = append([]string(nil), s.RootMarkers...)
	out.InitializationOptions = cloneMap(s.InitializationOptions)
	out.Settings = cloneMap(s.Settings)
	if s.Overrides != nil {
		out.Overrides = make(map[string]map[string]any, len(s.Overrides))
		for lang, ov := range s.Overrides {
			out.Overrides[lang] = cloneMap(ov)
		}
	}
	if s.InlayHints != nil {
		v := *s.InlayHints
		out.InlayHints = &v
	}
	return out
}

// Find returns the catalog server with id.
func Find(id string) (Server, bool) {
	for _, s := range catalogServers() {
		if s.ID == id {
			return cloneServer(s), true
		}
	}
	return Server{}, false
}

// LookupCommand returns the first catalog server whose executable matches bin
// (compared by base name, case-insensitively on Windows).
func LookupCommand(bin string) (Server, bool) {
	bin = strings.TrimSpace(bin)
	if bin == "" {
		return Server{}, false
	}
	base := strings.ToLower(filepath.Base(bin))
	for _, s := range catalogServers() {
		if strings.ToLower(filepath.Base(s.Executable())) == base {
			return cloneServer(s), true
		}
	}
	return Server{}, false
}

// InstallURLForCommand returns the catalog install URL for bin, if known.
func InstallURLForCommand(bin string) string {
	if s, ok := LookupCommand(bin); ok {
		return s.InstallURL
	}
	return ""
}

// ExtensionInstructionHint maps bin to a friendly install command for missing
// server notifications (empty when unknown).
func InstallHintForCommand(bin string) string {
	switch strings.ToLower(filepath.Base(strings.TrimSpace(bin))) {
	case "gopls":
		return "go install golang.org/x/tools/gopls@latest"
	case "typescript-language-server":
		return "npm install -g typescript-language-server typescript"
	case "pyright-langserver":
		return "npm install -g pyright"
	case "rust-analyzer":
		return "rustup component add rust-analyzer"
	case "clangd":
		return "install clangd via your package manager or LLVM release"
	case "lua-language-server":
		return "install lua-language-server from LuaLS releases"
	case "yaml-language-server":
		return "npm install -g yaml-language-server"
	case "vscode-json-language-server", "vscode-css-language-server", "vscode-html-language-server":
		return "npm install -g vscode-langservers-extracted"
	case "bash-language-server":
		return "npm install -g bash-language-server"
	default:
		return ""
	}
}

// Formatters returns the external formatter catalog.
func Formatters() []Tool {
	return []Tool{
		{ID: "gofmt", Name: "gofmt", Description: "Go source formatter", Command: "gofmt", Languages: []string{"go"}, InstallURL: "https://pkg.go.dev/cmd/gofmt"},
		{ID: "prettier", Name: "Prettier", Description: "JavaScript/TypeScript/CSS/HTML/Markdown formatter", Command: "prettier --stdin-filepath {file}", Languages: []string{"javascript", "typescript", "tsx", "jsx", "css", "scss", "html", "json", "markdown", "yaml", "vue", "svelte"}, InstallURL: "https://prettier.io/docs/install"},
		{ID: "ruff", Name: "Ruff format", Description: "Python formatter and linter", Command: "ruff format --stdin-filename {file} -", Languages: []string{"python"}, InstallURL: "https://docs.astral.sh/ruff/installation/"},
		{ID: "rustfmt", Name: "rustfmt", Description: "Rust formatter", Command: "rustfmt", Languages: []string{"rust"}, InstallURL: "https://github.com/rust-lang/rustfmt"},
		{ID: "clang-format", Name: "clang-format", Description: "C/C++/Java formatter", Command: "clang-format", Languages: []string{"c", "cpp", "java"}, InstallURL: "https://clang.llvm.org/docs/ClangFormat.html"},
		{ID: "stylua", Name: "StyLua", Description: "Lua formatter", Command: "stylua -", Languages: []string{"lua"}, InstallURL: "https://github.com/JohnnyMorganz/StyLua"},
		{ID: "shfmt", Name: "shfmt", Description: "Shell formatter", Command: "shfmt", Languages: []string{"shell"}, InstallURL: "https://github.com/mvdan/sh"},
		{ID: "php-cs-fixer", Name: "PHP CS Fixer", Description: "PHP formatter", Command: "php-cs-fixer fix --using-cache=no --quiet -", Languages: []string{"php"}, InstallURL: "https://cs.symfony.com/"},
	}
}

// DebugAdapters returns the debug adapter catalog exposed by Language Tools
// (the debugger runtime arrives in P7).
func DebugAdapters() []Tool {
	return []Tool{
		{ID: "delve", Name: "Delve", Description: "Go debug adapter", Command: "dlv dap", Languages: []string{"go"}, InstallURL: "https://github.com/go-delve/delve/tree/master/service/dap"},
		{ID: "debugpy", Name: "debugpy", Description: "Python debug adapter", Command: "python -m debugpy.adapter", Languages: []string{"python"}, InstallURL: "https://github.com/microsoft/debugpy"},
		{ID: "codelldb", Name: "CodeLLDB", Description: "Rust/C/C++ debug adapter", Command: "codelldb --port 0", Languages: []string{"rust", "c", "cpp"}, InstallURL: "https://github.com/vadimcn/codelldb"},
		{ID: "lldb-dap", Name: "lldb-dap", Description: "LLDB debug adapter", Command: "lldb-dap", Languages: []string{"rust", "c", "cpp", "swift"}, InstallURL: "https://lldb.llvm.org/tools/lldb-dap/"},
		{ID: "gdb", Name: "GDB", Description: "GNU debugger adapter", Command: "gdb --interpreter=dap", Languages: []string{"c", "cpp"}, InstallURL: "https://sourceware.org/gdb/"},
		{ID: "netcoredbg", Name: "NetCoreDbg", Description: ".NET debug adapter", Command: "netcoredbg --interpreter=vscode", Languages: []string{"csharp"}, InstallURL: "https://github.com/Samsung/netcoredbg"},
		{ID: "php-debug", Name: "PHP Debug", Description: "PHP Xdebug adapter", Command: "php-debug-adapter", Languages: []string{"php"}, InstallURL: "https://github.com/xdebug/vscode-php-debug"},
		{ID: "bash-debug", Name: "Bash Debug", Description: "Bash debug adapter", Command: "bash-debug-adapter", Languages: []string{"shell"}, InstallURL: "https://github.com/rogalmic/vscode-bash-debug"},
		{ID: "js-debug", Name: "js-debug", Description: "JavaScript/TypeScript debug adapter", Command: "js-debug-adapter", Languages: []string{"javascript", "typescript", "tsx", "jsx"}, InstallURL: "https://github.com/microsoft/vscode-js-debug"},
	}
}

// Validate checks the catalog invariants: unique ids, non-empty commands,
// valid language/extension mappings, root markers, JSON-serializable option
// maps and valid install URLs. It returns the first problem with the entry id.
func Validate() error {
	ids := map[string]bool{}
	for _, s := range catalogServers() {
		if strings.TrimSpace(s.ID) == "" || strings.TrimSpace(s.Name) == "" {
			return fmt.Errorf("langtools: server with empty id or name")
		}
		if ids[s.ID] {
			return fmt.Errorf("langtools: duplicate server id %q", s.ID)
		}
		ids[s.ID] = true
		if strings.TrimSpace(s.Command) == "" {
			return fmt.Errorf("langtools: %s has empty command", s.ID)
		}
		if len(s.Languages) == 0 {
			return fmt.Errorf("langtools: %s has no languages", s.ID)
		}
		langSet := map[string]bool{}
		for _, l := range s.Languages {
			if strings.TrimSpace(l.ID) == "" {
				return fmt.Errorf("langtools: %s has language without id", s.ID)
			}
			if langSet[l.ID] {
				return fmt.Errorf("langtools: %s duplicate language %q", s.ID, l.ID)
			}
			langSet[l.ID] = true
			if len(l.Extensions) == 0 {
				return fmt.Errorf("langtools: %s language %s has no extensions", s.ID, l.ID)
			}
			for _, e := range l.Extensions {
				if !strings.HasPrefix(e, ".") || len(e) < 2 {
					return fmt.Errorf("langtools: %s language %s invalid extension %q", s.ID, l.ID, e)
				}
			}
		}
		for _, m := range s.RootMarkers {
			if strings.TrimSpace(m) == "" {
				return fmt.Errorf("langtools: %s has empty root marker", s.ID)
			}
		}
		for lang := range s.Overrides {
			if !langSet[lang] {
				return fmt.Errorf("langtools: %s override for unknown language %q", s.ID, lang)
			}
		}
		for name, v := range map[string]any{
			"initializationOptions": s.InitializationOptions,
			"settings":              s.Settings,
			"overrides":             s.Overrides,
		} {
			if v == nil {
				continue
			}
			if _, err := json.Marshal(v); err != nil {
				return fmt.Errorf("langtools: %s %s not JSON serializable: %w", s.ID, name, err)
			}
		}
		if err := validateURL(s.ID, s.InstallURL); err != nil {
			return err
		}
	}
	if len(ids) < 23 {
		return fmt.Errorf("langtools: catalog has %d servers, want at least 23", len(ids))
	}
	for _, group := range []struct {
		name  string
		tools []Tool
	}{
		{"formatter", Formatters()},
		{"debug adapter", DebugAdapters()},
	} {
		seen := map[string]bool{}
		for _, t := range group.tools {
			if strings.TrimSpace(t.ID) == "" || strings.TrimSpace(t.Name) == "" || strings.TrimSpace(t.Command) == "" {
				return fmt.Errorf("langtools: %s entry missing id/name/command", group.name)
			}
			if seen[t.ID] {
				return fmt.Errorf("langtools: duplicate %s id %q", group.name, t.ID)
			}
			seen[t.ID] = true
			if len(t.Languages) == 0 {
				return fmt.Errorf("langtools: %s %s has no languages", group.name, t.ID)
			}
			if err := validateURL(t.ID, t.InstallURL); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateURL(id, raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return fmt.Errorf("langtools: %s invalid install URL %q", id, raw)
	}
	return nil
}
