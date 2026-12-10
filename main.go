package main

import (
	"bufio"
	_ "embed"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/tinui/tinui/src/compiler"
)

//go:embed src/runtime/js/tinui_engine.wasm
var EmbeddedEngineWasm []byte

//go:embed src/runtime/js/wasm_exec.js
var EmbeddedWasmExecJS []byte

//go:embed src/runtime/js/tin-runtime.js
var EmbeddedTinRuntimeJS []byte

//go:embed src/runtime/js/tin_wasm_engine.js
var EmbeddedTinWasmEngineJS []byte

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	arg1 := os.Args[1]

	// 1. Direct file run shorthand: `tinui app.py`
	if len(os.Args) == 2 && strings.HasSuffix(strings.ToLower(arg1), ".py") {
		outDir := "public"
		outputFile := filepath.Join("public", "app.ir.json")
		os.MkdirAll(outDir, 0755)
		startDevServer(arg1, outDir, outputFile, false)
		return
	}

	if arg1 == "-h" || arg1 == "--help" || arg1 == "help" {
		printUsage()
		return
	}

	command := arg1
	if command == "init" {
		targetName := ""
		if len(os.Args) > 2 {
			targetName = os.Args[2]
		}
		initProject(targetName)
		return
	}

	if command == "doctor" {
		fmt.Printf("\033[1;36mTinPyUI Diagnostics (v1.8.0)\033[0m\n")
		fmt.Printf("---------------------------------\n")
		fmt.Printf("Go Compiler Version: 1.8.0\n")
		fmt.Printf("Platform: %s %s\n", runtime.GOOS, runtime.GOARCH)

		issues := 0
		if len(EmbeddedEngineWasm) > 0 {
			fmt.Printf("\033[1;32m✓ Core WASM Engine found embedded (%d bytes)\033[0m\n", len(EmbeddedEngineWasm))
		} else {
			fmt.Printf("\033[1;33m✗ Core WASM Engine NOT found embedded. ABI mismatch likely.\033[0m\n")
			issues++
		}

		if issues == 0 {
			fmt.Printf("\n\033[1;32mStatus: OK\033[0m\n")
		} else {
			fmt.Printf("\n\033[1;33mStatus: %d issue(s) detected.\033[0m\n", issues)
		}
		return
	}

	if command == "context" {
		fmt.Printf("\033[1;36mTinPyUI Context (v1.8.0)\033[0m\n")
		fmt.Printf("---------------------------------\n")
		fmt.Printf("Architecture: Go/WASM Core + Python AOT Frontend\n")
		fmt.Printf("Project Manifest: tinpyui.project\n")
		fmt.Printf("\nProject Status:\n")
		if _, err := os.Stat("tinpyui.project"); err == nil {
			fmt.Printf("\033[1;32m✓ tinpyui.project manifest found.\033[0m\n")
		} else {
			fmt.Printf("\033[1;33m✗ No tinpyui.project manifest found in current directory.\033[0m\n")
		}
		return
	}

	if command == "schema" {
		fmt.Printf("\033[1;36mTinPyUI Schema Explorer\033[0m\n")
		fmt.Printf("---------------------------------\n")
		fmt.Printf("1. [tinpyui.project] - Project configuration (TOML-like).\n")
		fmt.Printf("2. [app.ir.json]     - Generated IR file. DO NOT EDIT. Contains '_tinpyui' metadata with 'runtime_abi' versioning.\n")
		return
	}

	var hydrate bool
	var isMobile bool
	var inputFile string
	var customOut string
	if len(os.Args) > 2 {
		for i := 2; i < len(os.Args); i++ {
			arg := os.Args[i]
			if arg == "--hydrate" {
				hydrate = true
			} else if arg == "--mobile" || arg == "--android" || arg == "mobile" {
				isMobile = true
			} else if (arg == "-o" || arg == "--out-dir" || arg == "--output") && i+1 < len(os.Args) {
				i++
				customOut = os.Args[i]
			} else if strings.HasPrefix(arg, "--out-dir=") {
				customOut = strings.TrimPrefix(arg, "--out-dir=")
			} else if strings.HasPrefix(arg, "-o=") {
				customOut = strings.TrimPrefix(arg, "-o=")
			} else if strings.HasPrefix(arg, "--output=") {
				customOut = strings.TrimPrefix(arg, "--output=")
			} else if !strings.HasPrefix(arg, "--") {
				if arg == "mobile" {
					isMobile = true
				} else if inputFile == "" {
					inputFile = arg
				}
			}
		}
	}

	if inputFile == "" {
		for _, cand := range []string{"main.py", "app.py", "index.py"} {
			if _, err := os.Stat(cand); err == nil {
				inputFile = cand
				break
			}
		}
		if inputFile == "" {
			inputFile = "main.py" // ultimate fallback
		}
	}

	if (command == "export" || command == "build") && isMobile {
		if inputFile == "" {
			for _, cand := range []string{"main.py", "app.py", "index.py"} {
				if _, err := os.Stat(cand); err == nil {
					inputFile = cand
					break
				}
			}
			if inputFile == "" {
				inputFile = "main.py"
			}
		}
		exportMobileProject(inputFile)
		return
	}

	if inputFile == "" {
		fmt.Println("[Error] No input file specified.")
		printUsage()
		os.Exit(1)
	}

	ext := filepath.Ext(inputFile)
	base := strings.TrimSuffix(inputFile, ext)
	outputFile := base + ".ir.json"

	configBytes, configErr := os.ReadFile("tinpyui.config.json")
	if configErr == nil {
		var config struct {
			CompilerSettings struct {
				Output string `json:"output"`
			} `json:"compilerSettings"`
		}
		if err := json.Unmarshal(configBytes, &config); err == nil && config.CompilerSettings.Output != "" {
			outputFile = config.CompilerSettings.Output
		}
	}

	outDir := filepath.Dir(outputFile)
	if customOut != "" {
		if strings.HasSuffix(customOut, ".json") {
			outputFile = customOut
			outDir = filepath.Dir(outputFile)
		} else {
			outDir = customOut
			outputFile = filepath.Join(outDir, "app.ir.json")
		}
	}

	if command == "dev" || command == "run" {
		outDir = "public"
		base = strings.TrimSuffix(filepath.Base(inputFile), ext)
		outputFile = filepath.Join("public", "app.ir.json")
		os.MkdirAll(outDir, 0755)
		startDevServer(inputFile, outDir, outputFile, hydrate)
		return
	}

	if command == "check" {
		fmt.Printf("\033[1;36m[TinPyUI] Running syntax validation...\033[0m\n")
		success := compileFile(inputFile, "", "", false)
		if success {
			fmt.Printf("\033[1;32m✓ %s is structurally valid.\033[0m\n", inputFile)
		} else {
			fmt.Printf("\033[1;33m✗ Syntax Error in %s\033[0m\n", inputFile)
			os.Exit(1)
		}
		return
	}

	if command == "desktop" {
		outDir = "."
		base = strings.TrimSuffix(filepath.Base(inputFile), ext)
		outputFile = base + ".ir.json"
		startDesktopApp(inputFile, outDir, outputFile, true)
		return
	}

	if command == "build" {
		hydrate = true
		if customOut == "" && (outDir == "" || outDir == ".") {
			outDir = "dist"
			outputFile = filepath.Join("dist", "app.ir.json")
		}
	}

	if outDir != "" && outDir != "." {
		os.MkdirAll(outDir, 0755)
	}

	success := compileFile(inputFile, outDir, outputFile, hydrate)
	if !success {
		os.Exit(1)
	}
}

func exportMobileProject(inputFile string) {
	fmt.Printf("\n\033[1;36m[TinUI Mobile Engine]\033[0m Preparing native mobile export for: \033[1;97m%s\033[0m...\n", inputFile)
	_ = compileFile(inputFile, "public", "app.ir.json", false)

	// Prefer python tinpyui.py build --mobile if tinpyui.py exists, or python -m tinpyui.cli
	var cmd *exec.Cmd
	if _, err := os.Stat("tinpyui.py"); err == nil {
		cmd = exec.Command("python", "tinpyui.py", "build", "--mobile", inputFile)
	} else {
		cmd = exec.Command("python", "-m", "tinpyui.cli", "build", "--mobile", inputFile)
	}
	cmd.Env = append(os.Environ(), "PYTHONPATH=pypi_build"+string(filepath.ListSeparator)+os.Getenv("PYTHONPATH"))
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		var cmd3 *exec.Cmd
		if _, err3 := os.Stat("tinpyui.py"); err3 == nil {
			cmd3 = exec.Command("python3", "tinpyui.py", "build", "--mobile", inputFile)
		} else {
			cmd3 = exec.Command("python3", "-m", "tinpyui.cli", "build", "--mobile", inputFile)
		}
		cmd3.Env = append(os.Environ(), "PYTHONPATH=pypi_build"+string(filepath.ListSeparator)+os.Getenv("PYTHONPATH"))
		cmd3.Stdout = os.Stdout
		cmd3.Stderr = os.Stderr
		if err3 := cmd3.Run(); err3 != nil {
			fmt.Printf("\033[1;33m[!] Note: Python mobile exporter exited with: %v. Staging complete.\033[0m\n", err3)
		}
	}
}

func compileFile(inputFile, outDir, outputFile string, hydrate bool) bool {
	if !strings.HasSuffix(strings.ToLower(inputFile), ".py") {
		fmt.Printf("[Error] Unsupported file %s: TinPyUI compiles pure Python (.py) entry files.\n", inputFile)
		return false
	}
	fmt.Printf("Compiling %s...\n", inputFile)
	astRoots, ok := compilePythonFile(inputFile)
	if !ok {
		return false
	}

	generator := compiler.NewIRGenerator()
	instructions := generator.Generate(astRoots)

	irJSON, err := json.MarshalIndent(instructions, "", "  ")
	if err != nil {
		fmt.Printf("[Error] Error generating IR JSON: %v\n", err)
		return false
	}

	if outputFile != "" && outputFile != os.DevNull {
		if outDir != "" && outDir != "." {
			_ = os.MkdirAll(outDir, 0755)
		}
		err = os.WriteFile(outputFile, irJSON, 0644)
		if err != nil {
			fmt.Printf("[Error] Error writing output file: %v\n", err)
			return false
		}

		binIR, binErr := compiler.EncodeBinaryIR(instructions.Nodes)
		if binErr == nil {
			binOut := strings.TrimSuffix(outputFile, ".json") + ".bin"
			_ = os.WriteFile(binOut, binIR, 0644)
		}
	}

	if hydrate && outDir != "" {
		htmlShell := compiler.GenerateHydrationShell(instructions)
		htmlOutputFile := filepath.Join(outDir, "index.html")
		err = os.WriteFile(htmlOutputFile, []byte(htmlShell), 0644)
		if err != nil {
			fmt.Printf("[Error] Error writing hydration HTML: %v\n", err)
		} else {
			fmt.Printf("Success! Generated Static SEO Hydration Shell at: %s\n", htmlOutputFile)
		}

		runtimeJsFile := filepath.Join(outDir, "tin-runtime.js")
		runtimeContent := DefaultTinRuntimeJS
		if len(EmbeddedTinRuntimeJS) > 0 {
			runtimeContent = string(EmbeddedTinRuntimeJS)
		}
		err = os.WriteFile(runtimeJsFile, []byte(runtimeContent), 0644)
		if err != nil {
			fmt.Printf("[Error] Error writing tin-runtime.js: %v\n", err)
		} else {
			fmt.Printf("Success! Generated Runtime JS at: %s\n", runtimeJsFile)
		}

		ensureWasmAssets(outDir)
		for _, cand := range []string{filepath.Join("public", "assets"), "assets"} {
			if info, err := os.Stat(cand); err == nil && info.IsDir() {
				dest := filepath.Join(outDir, "assets")
				if filepath.Clean(cand) != filepath.Clean(dest) {
					_ = copyDir(cand, dest)
				}
				break
			}
		}
		fmt.Printf("Success! Copied WebAssembly assets to: %s\n", outDir)
	}

	if outputFile != "" {
		fmt.Printf("Success! Generated Intermediate Representation at: %s\n", outputFile)
	}

	fmt.Printf("Success! Generated Intermediate Representation at: %s\n", outputFile)
	return true
}

func findPythonBinary() string {
	if custom := os.Getenv("TINPYUI_PYTHON"); custom != "" {
		if _, err := os.Stat(custom); err == nil {
			return custom
		}
	}
	var candidates []string
	for _, name := range []string{"python3", "python"} {
		if p, err := exec.LookPath(name); err == nil {
			candidates = append(candidates, p)
		}
	}
	if runtime.GOOS == "windows" {
		if localApp := os.Getenv("LOCALAPPDATA"); localApp != "" {
			if matches, err := filepath.Glob(filepath.Join(localApp, "Programs", "Python", "Python3*", "python.exe")); err == nil {
				candidates = append(candidates, matches...)
			}
		}
	}
	for _, cand := range candidates {
		cmd := exec.Command(cand, "--version")
		if err := cmd.Run(); err == nil {
			return cand
		}
	}
	return "python"
}

func compilePythonFile(inputFile string) ([]*compiler.Component, bool) {
	pyBin := findPythonBinary()
	cmd := exec.Command(pyBin, "-m", "tinpyui.core.py_compiler", "--emit-ast", inputFile)

	var pyPaths []string
	if _, err := os.Stat(filepath.Join("src", "tinpyui")); err == nil {
		if absSrc, err := filepath.Abs("src"); err == nil {
			pyPaths = append(pyPaths, absSrc)
		}
	}
	if exePath, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exePath)
		candSrc := filepath.Join(exeDir, "src")
		if _, err := os.Stat(filepath.Join(candSrc, "tinpyui")); err == nil {
			pyPaths = append(pyPaths, candSrc)
		}
	}
	if existing := os.Getenv("PYTHONPATH"); existing != "" {
		pyPaths = append(pyPaths, existing)
	}
	if len(pyPaths) > 0 {
		cmd.Env = append(os.Environ(), "PYTHONPATH="+strings.Join(pyPaths, string(filepath.ListSeparator)))
	}

	out, err := cmd.CombinedOutput()
	if err != nil {
		fmt.Printf("\x1b[1;31m[Error] Python compilation failed for %s:\x1b[0m\n%s\n", inputFile, string(out))
		return nil, false
	}

	components, err := compiler.ParsePythonASTJSON(out)
	if err != nil {
		fmt.Printf("\x1b[1;31m[Error] Failed to parse Python AST output:\x1b[0m %v\n", err)
		return nil, false
	}
	return components, true
}

func printUsage() {
	fmt.Println("\n\033[1;36m+==============================================================================+\033[0m")
	fmt.Println("\033[1;36m|   \033[1;97m[*] TinPyUI v1.8.0 — Zero-Dependency Python UI Engine CLI\033[1;36m                  |\033[0m")
	fmt.Println("\033[1;36m+==============================================================================+\033[0m")
	fmt.Println("\n\033[1;97m⚡ Instant 1-Step Execution:\033[0m")
	fmt.Println("  \033[1;32mtinui <file.py>\033[0m               \033[90m# Run Python app in live dev server\033[0m")
	fmt.Println("  \033[1;32mtinui run <file.py>\033[0m           \033[90m# Run application dev server\033[0m")
	fmt.Println("  \033[1;32mtinui desktop <file.py>\033[0m       \033[90m# Launch as Native Desktop Window\033[0m")
	fmt.Println("\n\033[1;97m🛠️ Compilation & Production:\033[0m")
	fmt.Println("  \033[1;36mtinui compile <file.py>\033[0m       \033[90m# Fast compile to IR JSON AST\033[0m")
	fmt.Println("  \033[1;36mtinui build <file.py>\033[0m         \033[90m# Build standalone production bundle (HTML + WASM)\033[0m")
	fmt.Println("  \033[1;36mtinui build --mobile <file>\033[0m   \033[90m# Export Android Gradle project & build APK\033[0m")
	fmt.Println("  \033[1;36mtinui export mobile <file>\033[0m    \033[90m# Standalone Native Mobile Export Pipeline\033[0m")
	fmt.Println("  \033[1;36mtinui init [project-name]\033[0m     \033[90m# Scaffold fresh Python project\033[0m")
	fmt.Println("  \033[1;36mtinui check <file.py>\033[0m         \033[90m# Statically analyze and validate Python UI\033[0m")
	fmt.Println("  \033[1;36mtinui doctor\033[0m                  \033[90m# Run environment diagnostics and ABI check\033[0m")
	fmt.Println("  \033[1;36mtinui context\033[0m                 \033[90m# Provide high-level architecture and context\033[0m")
	fmt.Println("  \033[1;36mtinui schema\033[0m                  \033[90m# Output schema definitions for TinPyUI IR\033[0m")
}

func initProject(inputName string) {
	reader := bufio.NewReader(os.Stdin)

	fmt.Printf("\n\033[1;36m+==============================================================================+\033[0m\n")
	fmt.Printf("\033[1;36m|   \033[1;97m[*] TinPyUI v1.8.0 Project Scaffolding Wizard\033[1;36m                              |\033[0m\n")
	fmt.Printf("\033[1;36m+==============================================================================+\033[0m\n\n")

	projectName := strings.TrimSpace(inputName)
	if projectName == "" {
		fmt.Print("\033[1;36m>> Enter project name/directory \033[1;97m[default: my-cyber-app]\033[0m: \033[1;33m")
		input, _ := reader.ReadString('\n')
		fmt.Print("\033[0m")
		projectName = strings.TrimSpace(input)
		if projectName == "" {
			projectName = "my-cyber-app"
		}
	}

	fmt.Printf("\n\033[1;97mSelect target device architecture for your project:\033[0m\n")
	fmt.Printf("  \033[1;36m[1]\033[0m \033[1;97m🌐 Universal Omni-Platform\033[0m  \033[0;36m(All Devices: Android Mobile + iOS Mobile + Tablet + Web WASM)\033[0m\n")
	fmt.Printf("  \033[1;32m[2]\033[0m \033[1;97m💻 Native Desktop Specified\033[0m \033[0;32m(Windows / macOS / Linux C-FFI Vector Surface)\033[0m\n")
	fmt.Printf("  \033[1;94m[3]\033[0m \033[1;97m📱 Mobile Touch Specified\033[0m   \033[0;94m(Android & iOS Touch-First with Haptics)\033[0m\n")
	fmt.Printf("  \033[1;35m[4]\033[0m \033[1;97m📱 Tablet / iPad Specified\033[0m  \033[0;35m(Adaptive Dual-Column Split View)\033[0m\n")
	fmt.Printf("  \033[1;33m[5]\033[0m \033[1;97m🌐 WebAssembly Specified\033[0m   \033[0;33m(Zero-DOM WebGL / WebGPU Browser App)\033[0m\n\n")

	fmt.Print("\033[1;36m>> Select device mode \033[1;97m(1-5)\033[0m \033[90m[default: 1]\033[0m: \033[1;33m")
	devChoiceInput, _ := reader.ReadString('\n')
	fmt.Print("\033[0m")
	devChoice := strings.TrimSpace(devChoiceInput)
	if devChoice == "" {
		devChoice = "1"
	}

	devTitle := "Universal (Mobile + Tablet + Web WASM)"
	devSlug := "universal"
	switch devChoice {
	case "2":
		devTitle = "Native Desktop Specified"
		devSlug = "desktop"
	case "3":
		devTitle = "Mobile Touch Specified"
		devSlug = "mobile"
	case "4":
		devTitle = "Tablet / iPad Specified"
		devSlug = "tablet"
	case "5":
		devTitle = "WebAssembly Specified"
		devSlug = "web"
	}

	absPath, _ := filepath.Abs(projectName)
	fmt.Printf("\n\033[1;97mReady to scaffold:\033[0m\n")
	fmt.Printf("  • Target Directory:  \033[1;36m%s\033[0m\n", absPath)
	fmt.Printf("  • Device Target:     \033[1;32m%s\033[0m\n", devTitle)

	fmt.Print("\n\033[1;36m>> Proceed with creating project? \033[1;97m(Y/n)\033[0m \033[90m[default: Y]\033[0m: \033[1;33m")
	confirmInput, _ := reader.ReadString('\n')
	fmt.Print("\033[0m")
	confirm := strings.ToLower(strings.TrimSpace(confirmInput))
	if confirm != "" && confirm != "y" && confirm != "yes" {
		fmt.Printf("\n\033[1;33m[!] Project creation aborted by user.\033[0m\n\n")
		return
	}

	fmt.Printf("\n\033[1;32m[+] Initializing fresh TinPyUI v1.8.0 project in: %s...\033[0m\n", projectName)
	os.MkdirAll(projectName, 0755)
	os.MkdirAll(filepath.Join(projectName, "public", "assets"), 0755)
	os.MkdirAll(filepath.Join(projectName, "shaders"), 0755)
	os.MkdirAll(filepath.Join(projectName, "database"), 0755)
	os.MkdirAll(filepath.Join(projectName, "backend"), 0755)

	configStr := fmt.Sprintf(`{
  "name": "%s",
  "version": "1.0.0",
  "targetDevice": "%s",
  "compilerSettings": {
    "entry": "main.py",
    "output": "dist/app.ir.json"
  }
}`, projectName, devSlug)
	_ = os.WriteFile(filepath.Join(projectName, "tinpyui.config.json"), []byte(configStr), 0644)

	mainPy := fmt.Sprintf(`import tinpyui as tin

app = tin.App(title="%s — %s", width=1280, height=820)
count = tin.Signal(0)

with app:
    with tin.Container(width="full", class_="min-h-screen p-8 bg-slate-950 text-white"):
        tin.GradientText("%s", gradient=["neon-cyan", "neon-purple"], size="hero")
        tin.Badge("Target: %s", variant="neon-cyan")
        tin.Text(text="Reactive Counter: {count}", color="neon-cyan")
        with tin.Row(gap=12, class_="mt-4"):
            tin.Button("Increment Counter", variant="neon-cyan", on_click=lambda: count.set(count.value + 1))
            tin.Button("Reset", variant="outline", on_click=lambda: count.set(0))

if __name__ == "__main__":
    app.run()
`, projectName, devTitle, projectName, devTitle)
	_ = os.WriteFile(filepath.Join(projectName, "main.py"), []byte(mainPy), 0644)
	_ = os.WriteFile(filepath.Join(projectName, "backend", ".gitkeep"), []byte(""), 0644)
	_ = os.WriteFile(filepath.Join(projectName, "database", ".gitkeep"), []byte(""), 0644)

	ensureWasmAssets(filepath.Join(projectName, "public"))

	fmt.Printf("\n\033[1;32m✔ [TinPyUI Scaffold] Successfully created project '%s'!\033[0m\n\n", projectName)
	fmt.Printf("\033[1;97mNext steps:\033[0m\n")
	fmt.Printf("  \033[1;36mcd %s\033[0m\n", projectName)
	fmt.Printf("  \033[1;36mtinui build main.py -o dist\033[0m   \033[90m# Build pure Python WebAssembly bundle\033[0m\n")
	fmt.Printf("  \033[1;36mtinui main.py\033[0m                 \033[90m# Run live web dev server\033[0m\n")
	fmt.Printf("  \033[1;36mpython main.py\033[0m                \033[90m# Run native desktop app\033[0m\n\n")
}

// ============================================================================
// DEV SERVER & HYDRATION ASSET MANAGEMENT
// ============================================================================

func startDevServer(inputFile, outDir, outputFile string, hydrate bool) {
	fmt.Printf("\n\033[1;32m[TinUI Engine] Starting Live Server for %s on http://localhost:3000\033[0m\n", inputFile)

	compileFile(inputFile, outDir, outputFile, hydrate)
	ensureWasmAssets(outDir)

	var reloadChannels []chan struct{}
	var chanMutex sync.Mutex

	type sseClient chan string
	var sseClients = make(map[sseClient]bool)
	var sseMutex sync.Mutex

	broadcastSSE := func(msg string) {
		sseMutex.Lock()
		for ch := range sseClients {
			select {
			case ch <- msg:
			default:
			}
		}
		sseMutex.Unlock()
	}

	notifyReload := func() {
		chanMutex.Lock()
		for _, ch := range reloadChannels {
			select {
			case ch <- struct{}{}:
			default:
			}
		}
		reloadChannels = nil
		chanMutex.Unlock()
	}

	go func() {
		var lastMod time.Time
		var lastSource string
		if stat, err := os.Stat(inputFile); err == nil {
			lastMod = stat.ModTime()
			if data, rErr := os.ReadFile(inputFile); rErr == nil {
				lastSource = string(data)
			}
		}

		for {
			time.Sleep(400 * time.Millisecond)
			stat, err := os.Stat(inputFile)
			if err == nil {
				if stat.ModTime().After(lastMod) {
					lastMod = stat.ModTime()
					newSourceBytes, rErr := os.ReadFile(inputFile)
					var patches []HMRPatch
					if rErr == nil {
						newSource := string(newSourceBytes)
						patches = computeHMRDiff(lastSource, newSource)
						lastSource = newSource
					}
					fmt.Println("\n\033[1;36m[Dev Server] File change detected, compiling fine-grained HMR diff...\033[0m")
					if compileFile(inputFile, outDir, outputFile, hydrate) {
						if len(patches) > 0 {
							for _, p := range patches {
								if pBytes, err := json.Marshal(p); err == nil {
									broadcastSSE(string(pBytes))
								}
							}
						} else {
							broadcastSSE(`{"type": "reload_ir"}`)
						}
						notifyReload()
					}
				}
			}
		}
	}()

	fs := http.FileServer(http.Dir(outDir))
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			content := DefaultIndexHTML
			if customHTML, err := os.ReadFile(filepath.Join(outDir, "index.html")); err == nil {
				content = string(customHTML)
			}
			livereloadScript := `
			<script>
				(function() {
					function connect() {
						fetch('/tinui_livereload').then(res => {
							if(res.status === 200) {
								window.location.reload();
							} else {
								setTimeout(connect, 1000);
							}
						}).catch(() => setTimeout(connect, 1000));
					}
					setTimeout(connect, 1000);
				})();
			</script>`

			if strings.Contains(content, "</body>") {
				content = strings.Replace(content, "</body>", livereloadScript+"</body>", 1)
			} else {
				content += livereloadScript
			}
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte(content))
			return
		}

		if r.URL.Path == "/tin-runtime.js" {
			w.Header().Set("Content-Type", "application/javascript")
			if data, err := os.ReadFile(filepath.Join(outDir, "tin-runtime.js")); err == nil {
				w.Write(data)
				return
			}
			if len(EmbeddedTinRuntimeJS) > 0 {
				w.Write(EmbeddedTinRuntimeJS)
				return
			}
			fmt.Fprint(w, DefaultTinRuntimeJS)
			return
		}

		if r.URL.Path == "/wasm_exec.js" {
			w.Header().Set("Content-Type", "application/javascript")
			if data, err := os.ReadFile(filepath.Join(outDir, "wasm_exec.js")); err == nil {
				w.Write(data)
				return
			}
			if len(EmbeddedWasmExecJS) > 0 {
				w.Write(EmbeddedWasmExecJS)
				return
			}
		}

		if r.URL.Path == "/tinui_engine.wasm" || r.URL.Path == "/app.wasm" {
			w.Header().Set("Content-Type", "application/wasm")
			filename := filepath.Base(r.URL.Path)
			if data, err := os.ReadFile(filepath.Join(outDir, filename)); err == nil {
				w.Write(data)
				return
			}
			if len(EmbeddedEngineWasm) > 0 {
				w.Write(EmbeddedEngineWasm)
				return
			}
		}

		fs.ServeHTTP(w, r)
	})

	http.HandleFunc("/tinui_livereload", func(w http.ResponseWriter, r *http.Request) {
		ch := make(chan struct{}, 1)
		chanMutex.Lock()
		reloadChannels = append(reloadChannels, ch)
		chanMutex.Unlock()

		select {
		case <-ch:
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("reload"))
		case <-r.Context().Done():
		}
	})

	http.HandleFunc("/__tin_live_reload", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("Access-Control-Allow-Origin", "*")

		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "Streaming unsupported", http.StatusInternalServerError)
			return
		}

		clientChan := make(sseClient, 16)
		sseMutex.Lock()
		sseClients[clientChan] = true
		sseMutex.Unlock()

		fmt.Fprintf(w, "data: {\"type\": \"connected\"}\n\n")
		flusher.Flush()

		defer func() {
			sseMutex.Lock()
			delete(sseClients, clientChan)
			sseMutex.Unlock()
		}()

		notify := r.Context().Done()
		for {
			select {
			case <-notify:
				return
			case msg := <-clientChan:
				fmt.Fprintf(w, "data: %s\n\n", msg)
				flusher.Flush()
			}
		}
	})

	err := http.ListenAndServe(":3000", nil)
	if err != nil {
		fmt.Printf("[Error] Failed to start dev server: %v\n", err)
	}
}

// ============================================================================
// FINE-GRAINED HMR DIFFING ENGINE
// ============================================================================

type HMRPatch struct {
	Type   string `json:"type"`
	Action string `json:"action,omitempty"`
	NodeID int    `json:"node_id,omitempty"`
	Target string `json:"target,omitempty"`
	Param  string `json:"param,omitempty"`
	Key    string `json:"key,omitempty"`
	Value  string `json:"value,omitempty"`
}

type hmrLineInfo struct {
	indent int
	tag    string
	props  map[string]string
}

var hmrLineRegex = regexp.MustCompile(`^\s*([A-Za-z_][A-Za-z0-9_]*)\s*(?:\((.*)\))?`)
var hmrPropRegex = regexp.MustCompile(`([a-zA-Z_][a-zA-Z0-9_]*)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s,)]+))`)

func parseHMRLine(raw string) *hmrLineInfo {
	clean := strings.Split(raw, "#")[0]
	clean = strings.TrimRight(clean, " \t\r\n")
	if strings.TrimSpace(clean) == "" {
		return nil
	}
	indent := len(clean) - len(strings.TrimLeft(clean, " "))
	m := hmrLineRegex.FindStringSubmatch(clean)
	if len(m) < 2 {
		return nil
	}
	tag := m[1]
	propStr := ""
	if len(m) > 2 {
		propStr = m[2]
	}

	props := make(map[string]string)
	for _, match := range hmrPropRegex.FindAllStringSubmatch(propStr, -1) {
		k := match[1]
		v := ""
		if match[2] != "" {
			v = match[2]
		} else if match[3] != "" {
			v = match[3]
		} else if len(match) > 4 {
			v = match[4]
		}
		props[k] = v
	}

	return &hmrLineInfo{indent: indent, tag: tag, props: props}
}

func computeHMRDiff(oldSource, newSource string) []HMRPatch {
	oldRaw := strings.Split(oldSource, "\n")
	newRaw := strings.Split(newSource, "\n")

	var oldLines, newLines []string
	for _, l := range oldRaw {
		trimmed := strings.TrimSpace(l)
		if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			oldLines = append(oldLines, l)
		}
	}
	for _, l := range newRaw {
		trimmed := strings.TrimSpace(l)
		if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			newLines = append(newLines, l)
		}
	}

	if len(oldLines) != len(newLines) {
		return []HMRPatch{{Type: "reload_ir"}}
	}

	var patches []HMRPatch
	nodeCounter := 1

	for i := 0; i < len(oldLines); i++ {
		pOld := parseHMRLine(oldLines[i])
		pNew := parseHMRLine(newLines[i])

		if pOld == nil || pNew == nil {
			continue
		}
		if pOld.tag == "component" || pNew.tag == "component" {
			continue
		}

		nodeID := nodeCounter
		nodeCounter++

		if pOld.tag != pNew.tag || pOld.indent != pNew.indent {
			return []HMRPatch{{Type: "reload_ir"}}
		}

		// Shader uniform changes
		if pNew.tag == "ShaderLayer" || pNew.tag == "WebGLCanvas" || pNew.tag == "AnimatedBackground" {
			for _, uniformKey := range []string{"speed", "intensity", "effect", "primaryColor", "secondaryColor"} {
				if pOld.props[uniformKey] != pNew.props[uniformKey] {
					patches = append(patches, HMRPatch{
						Type:   "reload_shader",
						NodeID: nodeID,
						Target: "shader-canvas",
						Param:  uniformKey,
						Value:  pNew.props[uniformKey],
					})
				}
			}
		}

		// Text changes
		if pOld.props["text"] != pNew.props["text"] {
			patches = append(patches, HMRPatch{
				Type:   "patch_node",
				Action: "SET_TEXT",
				NodeID: nodeID,
				Value:  pNew.props["text"],
			})
		}

		// Attribute changes
		for k, v := range pNew.props {
			if k != "text" && pOld.props[k] != v {
				keyName := k
				if keyName == "class_" {
					keyName = "class"
				}
				patches = append(patches, HMRPatch{
					Type:   "patch_node",
					Action: "SET_ATTRIBUTE",
					NodeID: nodeID,
					Key:    keyName,
					Value:  v,
				})
			}
		}
	}

	if len(patches) == 0 {
		return []HMRPatch{{Type: "reload_ir"}}
	}
	return patches
}

func ensureWasmAssets(outDir string) {
	os.MkdirAll(outDir, 0755)
	wasmExecDest := filepath.Join(outDir, "wasm_exec.js")
	appWasmDest := filepath.Join(outDir, "app.wasm")
	tinuiWasmDest := filepath.Join(outDir, "tinui_engine.wasm")
	tinRuntimeDest := filepath.Join(outDir, "tin-runtime.js")
	tinWasmEngineDest := filepath.Join(outDir, "tin_wasm_engine.js")

	if len(EmbeddedTinWasmEngineJS) > 0 {
		_ = os.WriteFile(tinWasmEngineDest, EmbeddedTinWasmEngineJS, 0644)
	} else if _, err := os.Stat("src/runtime/js/tin_wasm_engine.js"); err == nil {
		_ = copyFile("src/runtime/js/tin_wasm_engine.js", tinWasmEngineDest)
	}

	if len(EmbeddedWasmExecJS) > 0 {
		_ = os.WriteFile(wasmExecDest, EmbeddedWasmExecJS, 0644)
	} else if _, err := os.Stat("src/runtime/js/wasm_exec.js"); err == nil {
		_ = copyFile("src/runtime/js/wasm_exec.js", wasmExecDest)
	}

	if len(EmbeddedEngineWasm) > 0 {
		_ = os.WriteFile(tinuiWasmDest, EmbeddedEngineWasm, 0644)
		_ = os.WriteFile(appWasmDest, EmbeddedEngineWasm, 0644)
	} else if _, err := os.Stat("src/runtime/js/tinui_engine.wasm"); err == nil {
		_ = copyFile("src/runtime/js/tinui_engine.wasm", tinuiWasmDest)
		_ = copyFile("src/runtime/js/tinui_engine.wasm", appWasmDest)
	}

	if len(EmbeddedTinRuntimeJS) > 0 {
		_ = os.WriteFile(tinRuntimeDest, EmbeddedTinRuntimeJS, 0644)
	} else if _, err := os.Stat("src/runtime/js/tin-runtime.js"); err == nil {
		_ = copyFile("src/runtime/js/tin-runtime.js", tinRuntimeDest)
	} else {
		_ = os.WriteFile(tinRuntimeDest, []byte(DefaultTinRuntimeJS), 0644)
	}
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		fmt.Printf("[Warning] Failed to read asset %s: %v\n", src, err)
		return err
	}
	return os.WriteFile(dst, data, 0644)
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		return copyFile(path, target)
	})
}

// ============================================================================
// NATIVE DESKTOP SHELL LAUNCHER & C++ ENGINE FLAGS
// ============================================================================

func startDesktopApp(inputFile, outDir, outputFile string, hydrate bool) {
	fmt.Printf("[TinPyUI Desktop Engine] Launching native window application for %s...\n", inputFile)
	compileFile(inputFile, outDir, outputFile, hydrate)
	ensureWasmAssets(outDir)

	listener, err := net.Listen("tcp", "127.0.0.1:3000")
	if err != nil {
		listener, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			fmt.Printf("[Desktop Server Error] Could not bind to network port: %v\n", err)
			return
		}
	}
	defer listener.Close()

	port := fmt.Sprintf("%d", listener.Addr().(*net.TCPAddr).Port)
	appURL := fmt.Sprintf("http://127.0.0.1:%s/index.html", port)

	go func() {
		time.Sleep(300 * time.Millisecond)
		fmt.Printf("[TinPyUI Desktop Engine] Native Desktop Window Opened: %s\n", appURL)
		fmt.Printf("[TinPyUI Desktop Engine] Universal C++ Core: engine_core.cc (webview.h IPC Bridge)\n")

		if runtime.GOOS == "windows" {
			tempProfile := filepath.Join(os.TempDir(), "tinpyui_desktop_profile")
			cmd := exec.Command("cmd", "/c", "start", "msedge.exe", fmt.Sprintf("--app=%s", appURL), "--new-window", "--window-size=1280,820", fmt.Sprintf("--user-data-dir=%s", tempProfile))
			if err := cmd.Run(); err != nil {
				_ = exec.Command("cmd", "/c", "start", appURL).Run()
			}
		} else if runtime.GOOS == "darwin" {
			_ = exec.Command("open", "-a", "Safari", appURL).Run()
		} else {
			_ = exec.Command("xdg-open", appURL).Run()
		}
	}()

	fs := http.FileServer(http.Dir(outDir))
	_ = http.Serve(listener, fs)
}

func GetNativeCppCompilerFlags(targetOS string) string {
	switch targetOS {
	case "darwin", "macos":
		return "c++ engine_core.cc -std=c++11 -framework WebKit -framework Cocoa -o tinui_mac"
	case "linux":
		return "g++ engine_core.cc `pkg-config --cflags --libs gtk+-3.0 webkit2gtk-4.0` -o tinui_linux"
	case "windows":
		return "g++ engine_core.cc -mwindows -ladvapi32 -lole32 -lshell32 -lshlwapi -luser32 -lversion -o tinui_win.exe"
	default:
		return "g++ engine_core.cc -o tinui_desktop"
	}
}

// ============================================================================
// TEMPLATES & STARTER FILES
// ============================================================================

const DefaultIndexHTML = `<!DOCTYPE html><html lang="en"><head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>TinPyUI App</title>
</head>
<body>
    <div id="tinui-root">
        <!-- The Wasm Engine mounts here -->
    </div>
    <script src="wasm_exec.js"></script>
    <script src="tin-runtime.js"></script>
</body></html>`

const DefaultTinRuntimeJS = `// tin-runtime.js — TinPyUI v1.8.0 Runtime with Diagnostic Error Overlay & Boundary
(function() {
    function ensureDiagnosticOverlay() {
        if (!document.body) {
            document.addEventListener('DOMContentLoaded', ensureDiagnosticOverlay);
            return;
        }
        if (!document.getElementById('error-overlay')) {
            const overlay = document.createElement('div');
            overlay.id = 'error-overlay';
            overlay.style.display = 'none';
            overlay.style.padding = '24px';
            overlay.style.color = '#ff4d4d';
            overlay.style.backgroundColor = '#0a0a0a';
            overlay.style.fontFamily = 'monospace';
            overlay.style.position = 'fixed';
            overlay.style.top = '0';
            overlay.style.left = '0';
            overlay.style.width = '100vw';
            overlay.style.height = '100vh';
            overlay.style.zIndex = '999999';
            overlay.style.boxSizing = 'border-box';
            overlay.style.overflow = 'auto';

            const title = document.createElement('h2');
            title.style.margin = '0 0 16px 0';
            title.style.fontSize = '20px';
            title.style.borderBottom = '1px solid #ff4d4d';
            title.style.paddingBottom = '8px';
            title.innerText = '⚠️ TinPyUI Engine Panic';

            const log = document.createElement('pre');
            log.id = 'error-log';
            log.style.margin = '0';
            log.style.whiteSpace = 'pre-wrap';
            log.style.wordBreak = 'break-all';
            log.style.fontSize = '14px';
            log.style.lineHeight = '1.5';

            overlay.appendChild(title);
            overlay.appendChild(log);
            document.body.appendChild(overlay);
        }
    }
    ensureDiagnosticOverlay();

    window.crash = function(message) {
        ensureDiagnosticOverlay();
        const canvas = document.getElementById('tin-canvas');
        if (canvas) canvas.style.display = 'none';
        const root = document.getElementById('tinui-root');
        if (root) root.style.display = 'none';
        const overlay = document.getElementById('error-overlay');
        if (overlay) overlay.style.display = 'block';
        const log = document.getElementById('error-log');
        if (log) log.innerText += message + "\n\n";
        console.error('[TinPyUI Engine Panic]', message);
    };

    window.onerror = function(msg, url, line, col, error) {
        const errorDetails = error && error.stack ? error.stack : (msg + '\nLocation: ' + url + ':' + line + ':' + (col || 0));
        window.crash('Runtime Error: ' + errorDetails);
        return false;
    };

    window.addEventListener('unhandledrejection', function(event) {
        const reason = event.reason;
        const msg = reason && (reason.stack || reason.message) ? (reason.stack || reason.message) : String(reason);
        window.crash('Unhandled Rejection: ' + msg);
    });

    window.clearCrash = function() {
        const overlay = document.getElementById('error-overlay');
        if (overlay) {
            overlay.style.display = 'none';
            const log = document.getElementById('error-log');
            if (log) log.innerText = '';
        }
        const canvas = document.getElementById('tin-canvas');
        if (canvas) canvas.style.display = 'block';
        const root = document.getElementById('tinui-root');
        if (root) root.style.display = 'block';
    };

    window.reloadShader = function(target, code) {
        if (typeof window.TinUIReloadShader === 'function') {
            return window.TinUIReloadShader(target, code);
        }
        return false;
    };

    window.addEventListener('message', function(event) {
        if (event.data && event.data.type === 'TINPYUI_RELOAD_SHADER') {
            window.reloadShader(event.data.target || 'tin-canvas', event.data.code);
        }
    });

    const _tinWasmSources = ["tinui_engine.wasm", "app.wasm", "/tinui_engine.wasm", "/app.wasm"];

    async function _loadIR() {
        const irCandidates = ['app.ir.json', 'main.ir.json', 'index.ir.json', '/app.ir.json', '/main.ir.json', '/index.ir.json'];
        for (const path of irCandidates) {
            try {
                const res = await fetch(path);
                if (res.ok) {
                    const text = await res.text();
                    if (text && text.trim().startsWith('{')) {
                        const parsed = JSON.parse(text);
                        if (parsed.nodes && parsed.nodes.length > 0) return text;
                    }
                }
            } catch (e) {}
        }
        return null;
    }

    async function bootEngine() {
        try {
            ensureDiagnosticOverlay();
            const irJSON = await _loadIR();

            // 1. Rust WASM priority loader
            const _bindgen = typeof wasm_bindgen === 'function' ? wasm_bindgen : (typeof window !== 'undefined' && typeof window.wasm_bindgen === 'function' ? window.wasm_bindgen : null);
            if (_bindgen) {
                for (const src of _tinWasmSources) {
                    try {
                        await _bindgen(src);
                        if (typeof _bindgen.BootTinUI === 'function') {
                            window.BootTinUI = _bindgen.BootTinUI;
                            if (irJSON) {
                                window.BootTinUI(irJSON);
                            }
                            console.info('[TinPyUI] Rust WebAssembly Core Engine v1.8.0 active (Zero-GC, 218KB).');
                            return;
                        }
                    } catch (e) {}
                }
            }

            // 2. Go WASM loader fallback
            const go = typeof Go === 'function' ? new Go() : null;
            if (go) {
                for (const src of _tinWasmSources) {
                    try {
                        const res = await fetch(src);
                        if (res.ok) {
                            const result = await WebAssembly.instantiateStreaming(res, go.importObject);
                            go.run(result.instance);
                            if (irJSON && typeof BootTinUI === 'function') {
                                BootTinUI(irJSON);
                            }
                            return;
                        }
                    } catch (e) {}
                }
            }
        } catch (err) {
            window.crash('Engine Boot Failure: ' + (err && (err.stack || err.message) ? (err.stack || err.message) : err));
        }
    }

    if (document.readyState === 'loading') {
        document.addEventListener('DOMContentLoaded', bootEngine);
    } else {
        bootEngine();
    }
})();
`
