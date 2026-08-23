package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestBuildPrompt(t *testing.T) {
	t.Setenv("SHELL", "/bin/zsh")
	p := buildPrompt("list js files recursively")

	wants := []string{
		"Request: list js files recursively",
		"shell: /bin/zsh",
		"OS: " + runtime.GOOS,
		"arch: " + runtime.GOARCH,
		"cwd: ",
		"single-line",
		"No markdown",
	}
	for _, want := range wants {
		if !strings.Contains(p, want) {
			t.Errorf("prompt missing %q\n--- prompt ---\n%s", want, p)
		}
	}
}

// useTempConfig points XDG_CONFIG_HOME at a fresh directory.
func useTempConfig(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	return filepath.Join(dir, "aicmd.toml")
}

// writeFakeCodex installs a fake codex CLI: it logs its argv to the file
// named by AICMD_FAKE_ARGS, drains the stdin prompt, emits a fake thinking
// line on stderr, and writes a canned command to the -o file.
func writeFakeCodex(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("AICMD_FAKE_ARGS", filepath.Join(dir, "args"))
	script := `#!/bin/sh
printf '%s\n' "$@" > "$AICMD_FAKE_ARGS"
out=
while [ $# -gt 0 ]; do
  if [ "$1" = "-o" ]; then out=$2; shift 2; continue; fi
  shift
done
cat > /dev/null
echo "fake thinking line" >&2
printf 'ls -la\n' > "$out"
`
	bin := filepath.Join(dir, "codex")
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestRunVerbose(t *testing.T) {
	const testModel = "codex/gpt-5.6-terra/none"
	cases := []struct {
		name    string
		argv    []string
		verbose bool
	}{
		{"quiet", []string{"-m", testModel, "list", "files"}, false},
		{"verbose short", []string{"-x", "-m", testModel, "list", "files"}, true},
		{"verbose long", []string{"--verbose", "--model", testModel, "list", "files"}, true},
		{"verbose after prompt", []string{"list", "files", "--verbose", "-m", testModel}, true},
		{"verbose model override", []string{"-x", "-m", "codex/gpt-5/high", "list", "files"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			useTempConfig(t)
			writeFakeCodex(t)
			devnull, err := os.Open(os.DevNull)
			if err != nil {
				t.Fatal(err)
			}
			defer devnull.Close()

			var out, errb strings.Builder
			if err := Run("dev", tc.argv, devnull, &out, &errb); err != nil {
				t.Fatal(err)
			}
			if got := strings.TrimSpace(out.String()); got != "ls -la" {
				t.Errorf("stdout = %q, want %q", got, "ls -la")
			}

			args, err := os.ReadFile(os.Getenv("AICMD_FAKE_ARGS"))
			if err != nil {
				t.Fatal(err)
			}
			if has := strings.Contains(string(args), "model_reasoning_summary"); has != tc.verbose {
				t.Errorf("reasoning summary flag present=%v, verbose=%v\nargv:\n%s", has, tc.verbose, args)
			}

			stderr := errb.String()
			if tc.verbose {
				wantModel := testModel
				if tc.name == "verbose model override" {
					wantModel = "codex/gpt-5/high"
				}
				header := "── CONFIGURATION " + strings.Repeat("─", 47) + "\n\nmodel     " + wantModel + "\nclipboard false\n"
				if !strings.HasPrefix(stderr, header) {
					t.Errorf("verbose stderr missing configuration header %q:\n%s", header, stderr)
				}
				if want := "fake thinking line"; !strings.Contains(stderr, want) {
					t.Errorf("verbose stderr missing %q:\n%s", want, stderr)
				}
			} else if stderr != "" {
				t.Errorf("quiet stderr should be empty, got:\n%s", stderr)
			}
		})
	}
}

func TestRunFlags(t *testing.T) {
	t.Run("version aliases", func(t *testing.T) {
		for _, arg := range []string{"-v", "--version"} {
			var out, errb strings.Builder
			if err := Run("dev", []string{arg}, os.Stdin, &out, &errb); err != nil {
				t.Fatalf("run(%q): %v", arg, err)
			}
			if got, want := out.String(), "aicmd dev\n"; got != want {
				t.Errorf("run(%q) output = %q, want %q", arg, got, want)
			}
		}
	})

	t.Run("model aliases", func(t *testing.T) {
		for _, arg := range []string{"-m", "--model"} {
			t.Run(arg, func(t *testing.T) {
				useTempConfig(t)
				writeFakeCodex(t)
				devnull, err := os.Open(os.DevNull)
				if err != nil {
					t.Fatal(err)
				}
				defer devnull.Close()

				var out, errb strings.Builder
				if err := Run("dev", []string{arg, "codex/gpt-5/medium", "list", "files"}, devnull, &out, &errb); err != nil {
					t.Fatal(err)
				}
				argv, err := os.ReadFile(os.Getenv("AICMD_FAKE_ARGS"))
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(string(argv), "gpt-5") {
					t.Errorf("provider argv missing model override:\n%s", argv)
				}
			})
		}
	})

	t.Run("help uses stdout", func(t *testing.T) {
		var out, errb strings.Builder
		if err := Run("dev", []string{"--help"}, os.Stdin, &out, &errb); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "Usage:") {
			t.Errorf("help output missing usage:\n%s", out.String())
		}
		if errb.String() != "" {
			t.Errorf("help wrote to stderr:\n%s", errb.String())
		}
		for _, invalid := range []string{"  -model", "  -verbose", "  -version"} {
			if strings.Contains(out.String(), invalid) {
				t.Errorf("help advertises invalid flag form %q:\n%s", invalid, out.String())
			}
		}
	})

	t.Run("empty pipeline is an error", func(t *testing.T) {
		devnull, err := os.Open(os.DevNull)
		if err != nil {
			t.Fatal(err)
		}
		defer devnull.Close()

		var out, errb strings.Builder
		if err := Run("dev", nil, devnull, &out, &errb); err == nil || !strings.Contains(err.Error(), "no prompt") {
			t.Fatalf("empty pipeline error = %v, want no prompt", err)
		}
	})
}

func TestIntersperseFlags(t *testing.T) {
	got, err := intersperseFlags([]string{"list", "files", "--model", "codex/gpt-5/low", "--verbose"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"--model", "codex/gpt-5/low", "--verbose", "list", "files"}
	if !slices.Equal(got, want) {
		t.Errorf("intersperseFlags() = %q, want %q", got, want)
	}

	got, err = intersperseFlags([]string{"show", "--", "--version"})
	if err != nil {
		t.Fatal(err)
	}
	want = []string{"show", "--version"}
	if !slices.Equal(got, want) {
		t.Errorf("intersperseFlags() with separator = %q, want %q", got, want)
	}
}

func TestCheckFlagDashes(t *testing.T) {
	for _, argv := range [][]string{{"-version"}, {"-verbose"}, {"-model", "x"}, {"--v"}, {"--m", "x"}, {"--x"}} {
		if err := checkFlagDashes(argv); err == nil {
			t.Errorf("checkFlagDashes(%q) should fail", argv)
		}
	}
	for _, argv := range [][]string{{"-v"}, {"--version"}, {"-x"}, {"--verbose"}, {"-m", "x"}, {"--model", "x"}} {
		if err := checkFlagDashes(argv); err != nil {
			t.Errorf("checkFlagDashes(%q): %v", argv, err)
		}
	}
}

// writeFakeAgy installs a fake agy CLI: it logs its argv to AICMD_FAKE_ARGS,
// saves stdin to AICMD_FAKE_STDIN, and emits stream-json selected by
// AICMD_FAKE_MODE ("success", "error", "rawerror").
