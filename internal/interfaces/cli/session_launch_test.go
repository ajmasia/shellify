package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// launchEnv runs the real sfy against a tmux server of its own. A second server
// gives it terminals: each of its windows is a real one, where sfy can attach.
type launchEnv struct {
	t        *testing.T
	dir      string
	sfy      string
	tested   []string
	terminal []string
}

func newLaunchEnv(t *testing.T, shell string) *launchEnv {
	t.Helper()
	t.Parallel()
	for _, program := range []string{"tmux", shell} {
		if _, err := exec.LookPath(program); err != nil {
			if os.Getenv("CI") != "" {
				t.Fatalf("%s is needed to test the launch", program)
			}
			t.Skipf("%s is not installed", program)
		}
	}

	// Under /tmp: a socket's path has a short limit, which macOS' own temp folder goes past.
	dir, err := os.MkdirTemp("/tmp", "sfy")
	require.NoError(t, err)
	dir, err = filepath.EvalSymlinks(dir)
	require.NoError(t, err)

	e := &launchEnv{t: t, dir: dir, sfy: filepath.Join(dir, "sfy")}
	for _, name := range []string{"home", "work", "tested", "terminal"} {
		require.NoError(t, os.Mkdir(filepath.Join(dir, name), 0o700))
	}
	// Without a config, zsh asks a new user to write one. The global one of Ubuntu may
	// ask too, about the permissions of the completions.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "home", ".zshrc"), nil, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "home", ".zshenv"), []byte("skip_global_compinit=1\n"), 0o600))
	// With a command in it, as most have: bash 5 behaves differently then.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "home", ".bashrc"), []byte("shopt -s checkwinsize\nalias exit='exit'\n"), 0o600))
	base := []string{
		"HOME=" + filepath.Join(dir, "home"), "PATH=" + os.Getenv("PATH"), "SHELL=" + shell, "TERM=xterm-256color",
		"LANG=en_US.UTF-8", "TMPDIR=" + dir, "SHELLIFY_CONFIG_DIR=" + filepath.Join(dir, "config"),
	}
	e.tested = append([]string{"TMUX_TMPDIR=" + filepath.Join(dir, "tested")}, base...)
	e.terminal = append([]string{"TMUX_TMPDIR=" + filepath.Join(dir, "terminal")}, base...)

	t.Cleanup(func() {
		_, _ = e.run(e.tested, "tmux", "kill-server")
		_, _ = e.run(e.terminal, "tmux", "kill-server")
		_ = os.RemoveAll(dir)
	})

	build := exec.Command("go", "build", "-o", e.sfy, "github.com/ajmasia/shellify/cmd/sfy")
	out, err := build.CombinedOutput()
	require.NoError(t, err, string(out))

	e.must(e.terminal, "tmux", "-f", "/dev/null", "new-session", "-d", "-s", "terminal", "-x", "160", "-y", "50")
	e.must(e.tested, e.sfy, "project", "create", "demo")
	return e
}

func (e *launchEnv) run(env []string, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Env = env
	cmd.Dir = e.dir
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (e *launchEnv) must(env []string, name string, args ...string) string {
	e.t.Helper()
	out, err := e.run(env, name, args...)
	require.NoError(e.t, err, out)
	return out
}

// create saves a session from its YAML, where {dir} is the test's folder.
func (e *launchEnv) create(yaml string) {
	e.t.Helper()
	file := filepath.Join(e.dir, "session.yaml")
	require.NoError(e.t, os.WriteFile(file, []byte(strings.ReplaceAll(yaml, "{dir}", e.dir)), 0o600))
	e.must(e.tested, e.sfy, "session", "import", file, "-p", "demo")
}

// inTerminal runs a command in a new terminal that is not inside the tested tmux.
func (e *launchEnv) inTerminal(name, command string) {
	e.t.Helper()
	env := "env -u TMUX -u TMUX_PANE TMUX_TMPDIR=" + filepath.Join(e.dir, "tested") + " "
	e.must(e.terminal, "tmux", "new-window", "-d", "-n", name, env+command+"; sleep 60")
}

func (e *launchEnv) eventually(what string, ok func() bool) {
	e.t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if ok() {
			return
		}
	}
	screens, _ := e.run(e.terminal, "sh", "-c", "for w in $(tmux list-windows -F '#{window_id}'); do tmux capture-pane -p -t $w; done")
	sessions, _ := e.run(e.tested, "tmux", "list-panes", "-a", "-F", "#{session_name}:#{window_name} #{pane_start_command}")
	require.Fail(e.t, "never happened: "+what, "screens:\n%s\npanes:\n%s", screens, sessions)
}

func (e *launchEnv) hasFile(name, content string) {
	e.t.Helper()
	e.eventually(name+" with "+content, func() bool {
		data, err := os.ReadFile(filepath.Join(e.dir, name))
		return err == nil && string(data) == content
	})
}

func (e *launchEnv) clientIsOn(session string) {
	e.t.Helper()
	e.eventually("the client on "+session, func() bool {
		out, _ := e.run(e.tested, "tmux", "list-clients", "-F", "#{client_session}")
		return out == session
	})
}

const envSession = `
name: infra
workingDirectory: "{dir}/work"
env:
  GREETING: hello world
  ALL: "$TOOLS ${GREETING}"
  TOOLS: "$HOME/bin:tools"
  HOOK: "history -a;"
windows:
  - name: one
    panes:
      - command: env | grep -E '^(ALL|GREETING|HOOK|TOOLS|WORKING_DIR)=' | sort > {dir}/a
      - command: env | grep -E '^(ALL|GREETING|HOOK|TOOLS|WORKING_DIR)=' | sort > {dir}/b
  - name: two
    panes:
      - command: env | grep -E '^(ALL|GREETING|HOOK|TOOLS|WORKING_DIR)=' | sort > {dir}/c
      - command: env | grep -E '^(ALL|GREETING|HOOK|TOOLS|WORKING_DIR)=' | sort > {dir}/d
`

func TestLaunchGivesTheVariablesToEveryPane(t *testing.T) {
	for _, running := range []bool{false, true} {
		name := "server not running"
		if running {
			name = "server already running"
		}
		t.Run(name, func(t *testing.T) {
			e := newLaunchEnv(t, "/bin/bash")
			e.create(envSession)
			if running {
				e.must(e.tested, "tmux", "new-session", "-d", "-s", "other")
			}

			e.inTerminal("launch", e.sfy+" session launch infra -p demo")

			want := "ALL=" + e.dir + "/home/bin:tools hello world\nGREETING=hello world\nHOOK=history -a;\nTOOLS=" + e.dir + "/home/bin:tools\nWORKING_DIR=" + e.dir + "/work\n"
			for _, file := range []string{"a", "b", "c", "d"} {
				e.hasFile(file, want)
			}
		})
	}
}

func TestLaunchRunsCommandsAsTyped(t *testing.T) {
	e := newLaunchEnv(t, "/bin/bash")
	commands := []string{
		`X=1; echo "[$X]" '$X' "it's"`,
		"echo `echo back` $(echo paren) \"$(echo 'nested \"quotes\"')\"",
		`printf '%s\n' 'a\b' "c\\d" e\ f`,
		`echo '!' "100%" '#{session_name}' '~' *`,
		`echo background & wait`,
		`echo comment # not this`,
		`(echo last) &`,
	}

	yaml := "name: typed\nworkingDirectory: \"{dir}/work\"\nwindows:\n  - name: main\n    panes:\n"
	for i, command := range commands {
		out := filepath.Join(e.dir, "typed-"+string(rune('a'+i)))
		yaml += "      - command: |-\n          exec 3>&1 >" + out + "; " + command + "\n"
	}
	yaml = strings.ReplaceAll(yaml, "    panes:\n", "    direction: vertical\n    panes:\n")
	e.create(yaml)
	e.inTerminal("launch", e.sfy+" session launch typed -p demo")

	for i, command := range commands {
		shell := exec.Command("/bin/bash", "-c", command)
		shell.Dir = filepath.Join(e.dir, "work")
		want, err := shell.Output()
		require.NoError(t, err)
		e.hasFile("typed-"+string(rune('a'+i)), string(want))
	}
}

const postSession = `
name: post
postCommands:
  - touch {dir}/post
windows:
  - name: main
    panes:
      - command: echo ready
`

func TestLaunchFromInsideTmuxSwitchesToTheSession(t *testing.T) {
	e := newLaunchEnv(t, "/bin/bash")
	e.create(postSession)
	e.must(e.tested, "tmux", "new-session", "-d", "-s", "start")
	e.inTerminal("client", "tmux attach-session -t start")
	e.clientIsOn("start")

	inside := func(command string) {
		e.must(e.tested, "tmux", "send-keys", "-t", "start:", e.sfy+" session "+command+" post -p demo", "Enter")
		e.clientIsOn("demo_post")
	}
	back := func() {
		e.must(e.tested, "tmux", "switch-client", "-t", "start")
		e.clientIsOn("start")
	}

	inside("launch")
	e.eventually("the notice about postCommands", func() bool {
		out, _ := e.run(e.tested, "tmux", "capture-pane", "-p", "-t", "start:")
		return strings.Contains(out, "postCommands")
	})
	back()
	inside("launch")
	back()
	inside("attach")

	assert.NoFileExists(t, filepath.Join(e.dir, "post"))
}

func TestLaunchFromOutsideRunsPostCommandsOnLeaving(t *testing.T) {
	e := newLaunchEnv(t, "/bin/bash")
	e.create(postSession)
	e.inTerminal("launch", e.sfy+" session launch post -p demo")
	e.clientIsOn("demo_post")
	assert.NoFileExists(t, filepath.Join(e.dir, "post"))

	e.must(e.tested, "tmux", "detach-client", "-s", "demo_post")
	e.hasFile("post", "")
}

func TestLaunchNeedsARecentTmux(t *testing.T) {
	e := newLaunchEnv(t, "/bin/bash")
	e.create(postSession)

	bin := filepath.Join(e.dir, "old")
	require.NoError(t, os.Mkdir(bin, 0o700))
	fake := "#!/bin/sh\n[ \"$1\" = -V ] && echo 'tmux 3.1c' && exit\ntouch " + e.dir + "/called\n"
	require.NoError(t, os.WriteFile(filepath.Join(bin, "tmux"), []byte(fake), 0o700))

	out, err := e.run(append(e.tested, "PATH="+bin+":"+os.Getenv("PATH")), e.sfy, "session", "launch", "post", "-p", "demo")

	assert.Error(t, err)
	assert.Contains(t, out, "3.1c")
	assert.Contains(t, out, "3.2")
	assert.NoFileExists(t, filepath.Join(e.dir, "called"))
}

var testShells = []string{"/bin/bash", "/bin/zsh"}

func newShellEnv(t *testing.T, shell string) *launchEnv {
	t.Helper()
	e := newLaunchEnv(t, shell)
	require.NoError(t, os.Mkdir(filepath.Join(e.dir, "work", "sub"), 0o700))
	return e
}

// ctrlC stops the sleep a pane runs, once it is in the foreground (a + in its state).
func (e *launchEnv) ctrlC(pane string) {
	e.t.Helper()
	e.eventually(pane+" running", func() bool {
		out, _ := e.run(e.tested, "sh", "-c", `ps -o stat=,args= -t "$(tmux display-message -p -t `+pane+` '#{pane_tty}')"`)
		return regexp.MustCompile(`(?m)^\S*\+\S*\s+sleep 100$`).MatchString(out)
	})
	e.must(e.tested, "tmux", "send-keys", "-t", pane, "C-c")
}

// typed types a command in a pane until its shell, which may still be starting, runs it.
func (e *launchEnv) typed(pane, command, file, content string) {
	e.t.Helper()
	e.eventually(file+" with "+content, func() bool {
		_, _ = e.run(e.tested, "tmux", "send-keys", "-t", pane, command+" > "+filepath.Join(e.dir, file), "Enter")
		time.Sleep(50 * time.Millisecond)
		data, err := os.ReadFile(filepath.Join(e.dir, file))
		return err == nil && string(data) == content
	})
}

func TestCtrlCLeavesAShellInThePane(t *testing.T) {
	for _, shell := range testShells {
		t.Run(shell, func(t *testing.T) {
			e := newShellEnv(t, shell)
			server := "#!/bin/sh\ntrap 'kill $!; exit 0' INT\nsleep 100 &\nwait\n"
			require.NoError(t, os.WriteFile(filepath.Join(e.dir, "server"), []byte(server), 0o700))
			e.create(`
name: stop
workingDirectory: "{dir}/work"
windows:
  - name: single
    panes:
      - command: sleep 100
  - name: chain
    panes:
      - command: cd sub && export FOO=kept && sleep 100 && touch {dir}/chain
  - name: loop
    panes:
      - command: while true; do sleep 100; done
  - name: strict
    panes:
      - command: set -u; while true; do sleep 100; done
  - name: cleanup
    panes:
      - command: "{dir}/server; touch {dir}/cleaned"
  - name: fg
    panes:
      - command: sleep 100 & sleep 0.2; fg; touch {dir}/fg-ended
`)
			e.inTerminal("launch", e.sfy+" session launch stop -p demo")
			e.clientIsOn("demo_stop")

			shells := map[string]string{"single": "/work -\n", "chain": "/work/sub kept\n", "cleanup": "/work -\n", "fg": "/work -\n", "loop": "/work -\n", "strict": "/work -\n"}
			for window, want := range shells {
				e.ctrlC("demo_stop:" + window)
				e.typed("demo_stop:"+window, `echo "$PWD ${FOO:--}"`, "after-"+window, e.dir+want)
			}
			assert.NoFileExists(t, filepath.Join(e.dir, "chain"))
			e.hasFile("cleaned", "")
		})
	}
}

func TestTheShellKeepsWhatTheCommandDid(t *testing.T) {
	for _, shell := range testShells {
		t.Run(shell, func(t *testing.T) {
			e := newShellEnv(t, shell)
			e.create(`
name: state
workingDirectory: "{dir}/work"
windows:
  - name: keeps
    panes:
      - command: cd sub && export FOO=kept
  - name: exits
    panes:
      - command: touch {dir}/exited; exit 1
  - name: fails
    panes:
      - command: touch {dir}/failed; false; exit
`)
			e.inTerminal("launch", e.sfy+" session launch state -p demo")
			e.clientIsOn("demo_state")

			e.typed("demo_state:keeps", `echo "$PWD $FOO"`, "state", e.dir+"/work/sub kept\n")
			e.hasFile("exited", "")
			e.hasFile("failed", "")
			e.eventually("the panes that exit closed", func() bool {
				out, _ := e.run(e.tested, "tmux", "list-windows", "-t", "demo_state", "-F", "#{window_name}")
				return out == "keeps"
			})
		})
	}
}
