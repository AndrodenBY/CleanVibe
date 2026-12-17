//go:build windows

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"
)

// End-to-end helpers: they run the real cleanvibe.exe as a child process.
// All state lives in temp folders and one temp HKCU key. No admin rights needed.

const e2eUninstall = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`

const fakeAppSrc = `package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func main() {
	exe, _ := os.Executable()
	dir := filepath.Dir(exe)
	if len(os.Args) > 1 && os.Args[1] == "wait" {
		fmt.Println("ready")
		time.Sleep(10 * time.Minute)
		return
	}
	a, _ := os.ReadFile(filepath.Join(dir, "data.txt"))
	b, _ := os.ReadFile(filepath.Join(dir, "nested", "deep.txt"))
	fmt.Printf("%s|%s", a, b)
}
`

var (
	e2eOnce      sync.Once
	e2eBin       string
	e2eBinErr    error
	e2ePlainOnce sync.Once
	e2ePlain     string
	e2ePlainErr  error
	e2eAppOnce   sync.Once
	e2eApp       string
	e2eAppErr    error
	e2eToolDir   string
)

func e2eTool() string {
	if e2eToolDir == "" {
		e2eToolDir, _ = os.MkdirTemp("", "cvtool")
	}
	return e2eToolDir
}

func e2eGoBuild(dir, out string, args ...string) ([]byte, error) {
	c := exec.Command("go", append([]string{"build", "-o", out}, args...)...)
	c.Dir = dir
	return c.CombinedOutput()
}

// e2eBinary builds the real cleanvibe.exe once per test run, with the test hooks (-tags crashtest).
func e2eBinary(t *testing.T) string {
	t.Helper()
	e2eOnce.Do(func() {
		e2eBin = filepath.Join(e2eTool(), "cleanvibe.exe")
		if out, err := e2eGoBuild(".", e2eBin, "-tags", "crashtest", "."); err != nil {
			e2eBinErr = fmt.Errorf("%v: %s", err, out)
		}
	})
	if e2eBinErr != nil {
		t.Fatal(e2eBinErr)
	}
	return e2eBin
}

// e2ePlainBinary builds cleanvibe.exe without tags, as released. It ignores the test hooks.
func e2ePlainBinary(t *testing.T) string {
	t.Helper()
	e2ePlainOnce.Do(func() {
		e2ePlain = filepath.Join(e2eTool(), "cleanvibe-plain.exe")
		if out, err := e2eGoBuild(".", e2ePlain, "."); err != nil {
			e2ePlainErr = fmt.Errorf("%v: %s", err, out)
		}
	})
	if e2ePlainErr != nil {
		t.Fatal(e2ePlainErr)
	}
	return e2ePlain
}

// e2eFakeExe compiles the tiny fake app once and returns the exe path.
func e2eFakeExe(t *testing.T) string {
	t.Helper()
	e2eAppOnce.Do(func() {
		dir := filepath.Join(e2eTool(), "fakeapp")
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "main.go"), []byte(fakeAppSrc), 0o644)
		os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module fakeapp\n\ngo 1.21\n"), 0o644)
		e2eApp = filepath.Join(e2eTool(), "fakeapp.exe")
		if out, err := e2eGoBuild(dir, e2eApp, "."); err != nil {
			e2eAppErr = fmt.Errorf("%v: %s", err, out)
		}
	})
	if e2eAppErr != nil {
		t.Fatal(e2eAppErr)
	}
	return e2eApp
}

func TestMain(m *testing.M) {
	code := runGuardedJournal(m)
	if e2eToolDir != "" {
		os.RemoveAll(e2eToolDir)
	}
	os.Exit(code)
}

// e2eEnv is one test sandbox: own journal folder, own app folders.
type e2eEnv struct {
	t      *testing.T
	local  string    // fake LOCALAPPDATA (journal lives here)
	src    string    // app folder
	dst    string    // target (does not exist yet)
	regKey string    // temp uninstall key, relative to HKCU
	child  *e2eChild // set by startBin, watched by waitState
}

func newE2E(t *testing.T) *e2eEnv {
	t.Helper()
	if testing.Short() {
		t.Skip("child-process e2e test, skipped with -short")
	}
	root := t.TempDir()
	e := &e2eEnv{t: t, local: filepath.Join(root, "local"), src: filepath.Join(root, "apps", "FakeApp"),
		dst: filepath.Join(root, "moved", "FakeApp")}
	os.MkdirAll(e.local, 0o755)
	exe := e2eFakeExe(t)
	b, _ := os.ReadFile(exe)
	e2eWrite(t, filepath.Join(e.src, "fakeapp.exe"), string(b))
	e2eWrite(t, filepath.Join(e.src, "data.txt"), "hello-data")
	e2eWrite(t, filepath.Join(e.src, "nested", "deep.txt"), "deep-data")
	e2eWrite(t, filepath.Join(e.src, "nested", "more", "x.bin"), string(bytes.Repeat([]byte{7, 8, 9}, 5000)))
	return e
}

func e2eWrite(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

// register creates a temp HKCU uninstall entry with InstallLocation = src. It is removed at test end.
func (e *e2eEnv) register() {
	e.t.Helper()
	e.regKey = e2eUninstall + `\CleanVibeE2E-` + fmt.Sprint(time.Now().UnixNano())
	k, _, err := registry.CreateKey(registry.CURRENT_USER, e.regKey, registry.SET_VALUE)
	if err != nil {
		e.t.Skip("cannot write HKCU:", err)
	}
	k.SetStringValue("DisplayName", "CleanVibe E2E fake app")
	k.SetStringValue("InstallLocation", e.src)
	k.Close()
	e.t.Cleanup(func() { registry.DeleteKey(registry.CURRENT_USER, e.regKey) })
}

func (e *e2eEnv) installLoc() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, e.regKey, registry.QUERY_VALUE)
	if err != nil {
		e.t.Fatal(err)
	}
	defer k.Close()
	v, _, _ := k.GetStringValue("InstallLocation")
	return v
}

// run runs cleanvibe.exe with extra env entries. It returns combined output and the exit code.
func (e *e2eEnv) run(env []string, args ...string) (string, int) {
	e.t.Helper()
	return e.runBin(e2eBinary(e.t), env, args...)
}

func (e *e2eEnv) runBin(bin string, env []string, args ...string) (string, int) {
	e.t.Helper()
	c := exec.Command(bin, args...)
	c.Env = append(os.Environ(), "LOCALAPPDATA="+e.local)
	c.Env = append(c.Env, env...)
	out, err := c.CombinedOutput()
	code := 0
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			e.t.Fatal(err)
		}
		code = ee.ExitCode()
	}
	return string(out), code
}

// move runs "cleanvibe move src dst" on the copy path (CLEANVIBE_FORCE_COPY) because the test box has one fixed drive.
func (e *e2eEnv) move(env ...string) (string, int) {
	return e.run(append([]string{"CLEANVIBE_FORCE_COPY=1"}, env...), "move", e.src, e.dst)
}

// journal returns the states of all records in the temp journal.
func (e *e2eEnv) states() []string {
	e.t.Helper()
	b, err := os.ReadFile(filepath.Join(e.local, "cleanvibe", "moves.json"))
	if err != nil {
		return nil
	}
	var rs []record
	if err := json.Unmarshal(b, &rs); err != nil {
		e.t.Fatal(err)
	}
	var out []string
	for _, r := range rs {
		out = append(out, r.State)
	}
	return out
}

// runFake runs the fake app exe at dir and returns what it prints.
func e2eRunFake(t *testing.T, dir string) string {
	t.Helper()
	out, err := exec.Command(filepath.Join(dir, "fakeapp.exe")).CombinedOutput()
	if err != nil {
		t.Fatalf("fake app at %s failed: %v %s", dir, err, out)
	}
	return string(out)
}

// startFake starts the fake app in "wait" mode (it keeps its exe open) and kills it at test end.
func e2eStartFake(t *testing.T, dir string) *exec.Cmd {
	t.Helper()
	c := exec.Command(filepath.Join(dir, "fakeapp.exe"), "wait")
	out, _ := c.StdoutPipe()
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Process.Kill(); c.Wait() })
	buf := make([]byte, 5)
	if _, err := out.Read(buf); err != nil {
		t.Fatal("fake app did not start:", err)
	}
	return c
}

// treeHash is a hash of all relative paths, kinds and file contents under root.
func e2eHash(t *testing.T, root string) string {
	t.Helper()
	h := sha256.New()
	var paths []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		paths = append(paths, p)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(paths)
	for _, p := range paths {
		rel, _ := filepath.Rel(root, p)
		st, _ := os.Lstat(p)
		fmt.Fprintf(h, "%s|%v|", rel, st.IsDir())
		if !st.IsDir() {
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			h.Write(b)
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func e2eIsPlainDir(p string) bool {
	st, err := os.Lstat(p)
	return err == nil && st.IsDir() && !isJunction(p)
}

// e2eChild is a cleanvibe.exe started in the background. Read out only after done is closed.
type e2eChild struct {
	cmd  *exec.Cmd
	out  bytes.Buffer
	done chan struct{}
}

// stop kills the child and waits until it is gone, so its lock is free after this.
func (c *e2eChild) stop() { c.cmd.Process.Kill(); <-c.done }

// startBin starts cleanvibe.exe in the background (same env as run) and kills it at test end.
// waitState watches it and fails at once if it exits early.
func (e *e2eEnv) startBin(env []string, args ...string) *e2eChild {
	e.t.Helper()
	c := &e2eChild{cmd: exec.Command(e2eBinary(e.t), args...), done: make(chan struct{})}
	c.cmd.Env = append(append(os.Environ(), "LOCALAPPDATA="+e.local), env...)
	c.cmd.Stdout, c.cmd.Stderr = &c.out, &c.out
	if err := c.cmd.Start(); err != nil {
		e.t.Fatal(err)
	}
	go func() { c.cmd.Wait(); close(c.done) }()
	e.child = c
	e.t.Cleanup(c.stop)
	return c
}

// waitState waits until the journal holds a record in this state.
// If the startBin child exits first, it fails at once with the child's output.
func (e *e2eEnv) waitState(state string) {
	e.t.Helper()
	start := time.Now()
	for time.Since(start) < 10*time.Second {
		for _, s := range e.states() {
			if s == state {
				e.t.Logf("reached %q after %v", state, time.Since(start))
				return
			}
		}
		if e.child != nil {
			select {
			case <-e.child.done:
				e.t.Fatalf("child exited (%v) after %v before journal reached %q, output:\n%s",
					e.child.cmd.ProcessState, time.Since(start), state, e.child.out.String())
			default:
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	e.t.Fatalf("journal never reached state %q after %v, states %v", state, time.Since(start), e.states())
}
