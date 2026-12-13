// Package archtest holds the import rules and the "who may call this" rules of
// the repo. The rules keep the dangerous calls in the one package that checks
// them first, so a broken rule is a safety bug and not a matter of style.
package archtest

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	root = "github.com/DInnovatives/valkey-vm-operator/"
	mod  = root + "internal/"
)

// layer gives each core package its layer. A package imports lower layers only.
var layer = map[string]int{
	"spec": 0, "machine": 0, "store": 0, "valkey": 0,
	"render": 1, "record": 1, "vkops": 1, "guard": 1,
	"engine": 2,
	"loop":   3, "forced": 3,
	"cli": 4,
}

// boundary gives each plug-in and test helper the one package of ours it may import.
var boundary = map[string]string{
	"connector/ec2":       "machine",
	"connector/docker":    "machine",
	"store/dynamo":        "store",
	"machine/fake":        "machine",
	"machine/faulty":      "machine",
	"machine/machinetest": "machine",
	"store/storetest":     "store",
	"vkops/fake":          "vkops",
}

// banned may not be pulled in by a core package, directly or through another package.
var banned = []string{
	"github.com/aws/", "github.com/docker/", "github.com/moby/", "cloud.google.com/", "github.com/Azure/",
	"k8s.io/", "sigs.k8s.io/",
	mod + "connector/", mod + "store/dynamo",
}

// callers lists the functions that only the named packages or files may name.
// Paths are relative to internal/. The receiver of a method is ignored.
var callers = []struct {
	pkg, name string // pkg "" means a function of that name in any package of ours
	allowed   []string
}{
	{"machine", "NewRetireTicket", []string{"guard"}},
	{"machine", "GuardStopper", []string{"forced"}},
	{"machine", "NewStopTicket", []string{"forced"}},
	{"machine", "NewStartTicket", []string{"forced"}},
	{"vkops", "NewPromoteTicket", []string{"forced"}},
	{"vkops", "Takeover", []string{"forced"}},
	{"vkops", "BumpEpoch", []string{"forced"}},
	{"", "DialNew", []string{"engine/view.go"}},
	{"record", "SetSpec", []string{"cli"}},
	{"record", "Replace", []string{"cli"}},
	{"record", "CancelDelete", []string{"cli"}},
	{"forced", "Kinds", []string{"cli/takeover.go", "cli/recover.go", "cli/resume.go", "cli/cancel.go"}},
	{"forced", "Closing", []string{"cli/takeover.go", "cli/recover.go", "cli/resume.go", "cli/cancel.go"}},
	{"guard", "CheckRetire", []string{"engine"}},
}

// rawUsers are the packages that may call a method of machine.Raw or
// machine.RawStopper. Everything else goes through the guard.
var rawUsers = []string{"machine", "machine/faulty", "machine/machinetest"}

// The three import tests look at the packages that exist. A name in a table
// above whose package is not built yet is only a rule that waits for it.

func TestNoCloudBelowTheLine(t *testing.T) {
	for _, pkg := range ourPackages(t) {
		if _, ok := layer[pkg]; !ok {
			continue
		}
		for _, dep := range goList(t, "-deps", mod+pkg) {
			if isBanned(dep) {
				t.Errorf("%s pulls in %s", pkg, dep)
			}
		}
	}
}

func TestLayersPointDown(t *testing.T) {
	for _, pkg := range ourPackages(t) {
		l, isCore := layer[pkg]
		if _, isPlugIn := boundary[pkg]; !isCore && !isPlugIn && pkg != "archtest" {
			t.Errorf("package %s is in neither table of this test, so no rule covers it", pkg)
		}
		if !isCore {
			continue
		}
		for _, dep := range imports(t, pkg) {
			if !layerAllows(pkg, dep) {
				t.Errorf("%s (layer %d) imports %s", pkg, l, dep)
			}
		}
	}
}

func TestPlugInsSeeOnlyTheirBoundary(t *testing.T) {
	for _, pkg := range ourPackages(t) {
		if _, ok := boundary[pkg]; !ok {
			continue
		}
		for _, dep := range imports(t, pkg) {
			if !plugInAllows(pkg, dep) {
				t.Errorf("%s imports %s", pkg, dep)
			}
		}
	}
}

func TestCallers(t *testing.T) {
	for _, tags := range []string{"", "kit"} {
		for _, p := range load(t, tags, mod+"...") {
			for _, problem := range callerProblems(p) {
				t.Errorf("tags %q: %s", tags, problem)
			}
		}
	}
}

func TestGoModClean(t *testing.T) {
	text, err := os.ReadFile("../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if bad := goModProblem(string(text)); bad != "" {
		t.Errorf("go.mod names %s", bad)
	}
}

func TestNoKitSwitchInRelease(t *testing.T) {
	for _, p := range load(t, "", mod+"...", root+"cmd/...") {
		for _, problem := range kitSwitchProblems(p) {
			t.Error(problem)
		}
	}
}

// The tests below feed broken code to the rules. Most packages are not
// built yet, so without them a rule that never fires would look like a pass.

func TestImportRulesCatchBadImports(t *testing.T) {
	for _, c := range []struct {
		pkg, dep string
		want     bool
	}{
		{"engine", mod + "machine", true},
		{"engine", root + "kit/results", true},
		{"engine", "fmt", true},
		{"engine", mod + "engine", false},
		{"engine", mod + "cli", false},
		{"engine", mod + "machine/fake", false},
		{"engine", root + "kit/lab", false},
		{"guard", mod + "record", false},
		{"loop", mod + "forced", false},
		{"spec", mod + "machine", false},
		{"spec", root + "kit/results", false},
	} {
		if got := layerAllows(c.pkg, c.dep); got != c.want {
			t.Errorf("layerAllows(%s, %s) = %v", c.pkg, c.dep, got)
		}
	}
	for _, c := range []struct {
		pkg, dep string
		want     bool
	}{
		{"store/storetest", mod + "store", true},
		{"store/dynamo", "github.com/aws/aws-sdk-go-v2/service/dynamodb", true},
		{"store/storetest", mod + "store/dynamo", false},
		{"connector/docker", mod + "spec", false},
		{"connector/docker", mod + "machine/fake", false},
	} {
		if got := plugInAllows(c.pkg, c.dep); got != c.want {
			t.Errorf("plugInAllows(%s, %s) = %v", c.pkg, c.dep, got)
		}
	}
	for dep, want := range map[string]bool{
		"github.com/aws/aws-sdk-go-v2/aws": true,
		"k8s.io/client-go":                 true,
		mod + "connector/docker":           true,
		mod + "store/dynamo":               true,
		mod + "store":                      false,
		"net/http":                         false,
	} {
		if got := isBanned(dep); got != want {
			t.Errorf("isBanned(%s) = %v", dep, got)
		}
	}
}

func TestCallersCatchBadCalls(t *testing.T) {
	// Small stand-ins for the real packages, with the names the rules look for.
	src := newSources(t)
	src.add("machine", "machine.go", `package machine
type Raw interface { Terminate() }
type RawStopper interface { ForceStop() }
type Machines interface { Terminate() }
func NewRetireTicket() {}
func GuardStopper() {}
func NewStopTicket() {}
func NewStartTicket() {}`)
	src.add("vkops", "vkops.go", `package vkops
type Dialer interface { DialNew() }
func NewPromoteTicket() {}
func Takeover() {}
func BumpEpoch() {}`)
	src.add("record", "record.go", "package record\nfunc SetSpec() {}\nfunc Replace() {}\nfunc CancelDelete() {}")
	src.add("forced", "forced.go", "package forced\nfunc Kinds() {}\nfunc Closing() {}")
	src.add("guard", "guard.go", "package guard\nfunc CheckRetire() {}")

	for _, c := range []struct {
		in, file, body string // body: declarations that use the stand-ins
		bad            bool
	}{
		{"guard", "guard.go", "func f() { machine.NewRetireTicket() }", false},
		{"engine", "x.go", "func f() { machine.NewRetireTicket() }", true},
		{"engine", "x.go", "var f = machine.NewRetireTicket", true}, // named, not called
		{"machine/machinetest", "x.go", "func f() { machine.NewRetireTicket() }", false},
		{"machine/machinetest", "x.go", "func f() { vkops.Takeover() }", true},
		{"forced", "x.go", "func f() { machine.GuardStopper(); machine.NewStopTicket(); machine.NewStartTicket(); vkops.NewPromoteTicket(); vkops.Takeover(); vkops.BumpEpoch() }", false},
		{"loop", "x.go", "func f() { machine.GuardStopper() }", true},
		{"loop", "x.go", "func f() { machine.NewStopTicket() }", true},
		{"loop", "x.go", "func f() { machine.NewStartTicket() }", true},
		{"loop", "x.go", "func f() { vkops.NewPromoteTicket() }", true},
		{"loop", "x.go", "func f() { vkops.Takeover() }", true},
		{"loop", "x.go", "func f() { vkops.BumpEpoch() }", true},
		{"engine", "view.go", "func f(d vkops.Dialer) { d.DialNew() }", false},
		{"engine", "x.go", "func f(d vkops.Dialer) { d.DialNew() }", true},
		{"cli", "x.go", "func f() { record.SetSpec(); record.Replace(); record.CancelDelete() }", false},
		{"engine", "x.go", "func f() { record.SetSpec() }", true},
		{"engine", "x.go", "func f() { record.Replace() }", true},
		{"engine", "x.go", "func f() { record.CancelDelete() }", true},
		{"cli", "cancel.go", "func f() { forced.Kinds(); forced.Closing() }", false},
		{"cli", "loop.go", "func f() { forced.Kinds() }", true},
		{"cli", "loop.go", "func f() { forced.Closing() }", true},
		{"engine", "x.go", "func f() { guard.CheckRetire() }", false},
		{"cli", "x.go", "func f() { guard.CheckRetire() }", true},
		{"machine/faulty", "x.go", "func f(r machine.Raw) { r.Terminate() }", false},
		{"engine", "x.go", "func f(r machine.Machines) { r.Terminate() }", false},
		{"engine", "x.go", "func f(r machine.Raw) { r.Terminate() }", true},
		{"forced", "x.go", "func f(r machine.RawStopper) { r.ForceStop() }", true},
		{"engine", "x.go", "type w struct{ machine.Raw }\nfunc f(r w) { r.Terminate() }", true},
		{"engine", "x.go", "type w = machine.Raw\nfunc f(r w) { r.Terminate() }", true},
	} {
		got := callerProblems(src.check(c.in, c.file, c.body))
		if (len(got) > 0) != c.bad {
			t.Errorf("%s/%s: %s\nproblems: %v, want some: %v", c.in, c.file, c.body, got, c.bad)
		}
	}
}

func TestGoModCheckCatchesBadModules(t *testing.T) {
	for text, want := range map[string]string{
		"require github.com/stretchr/testify v1.0.0": "testify",
		"require k8s.io/api v0.1.0":                  "k8s.io/",
		"require sigs.k8s.io/yaml v1.0.0":            "k8s.io/",
		"require github.com/alexflint/go-arg v1.6.1": "",
	} {
		if got := goModProblem(text); got != want {
			t.Errorf("goModProblem(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestKitSwitchCheckCatchesSwitches(t *testing.T) {
	for _, c := range []struct {
		body string
		bad  bool
	}{
		{`const env = "VALKEY_VM_HALT_AT"`, true},
		{`const env = "VALKEY_VM_" + "HALT_AT"`, true},
		{`const mode = "always"`, true},
		{`const mode = "never"`, false},
		{`type Input struct { KitDebug bool }`, true},
		{`type clock struct { at int }; func (c *clock) Now() int { return c.at }`, true},
		{`type clock struct{}; func (clock) Now() int { return 0 }`, false},
		{`type env struct { Halt func(string) error }`, false},
	} {
		got := kitSwitchProblems(newSources(t).check("engine", "x.go", c.body))
		if (len(got) > 0) != c.bad {
			t.Errorf("%s\nproblems: %v, want some: %v", c.body, got, c.bad)
		}
	}
}

// The rules themselves.

func isBanned(dep string) bool {
	return slices.ContainsFunc(banned, func(b string) bool { return strings.HasPrefix(dep+"/", b) })
}

func layerAllows(pkg, dep string) bool {
	if !strings.HasPrefix(dep, root) {
		return true
	}
	if dep == root+"kit/results" {
		return layer[pkg] > 0
	}
	l, ok := layer[strings.TrimPrefix(dep, mod)]
	return ok && l < layer[pkg]
}

func plugInAllows(pkg, dep string) bool {
	return !strings.HasPrefix(dep, root) || dep == mod+boundary[pkg]
}

func goModProblem(text string) string {
	for _, bad := range []string{"testify", "k8s.io/"} {
		if strings.Contains(text, bad) {
			return bad
		}
	}
	return ""
}

func callerProblems(p pkg) (problems []string) {
	dir := strings.TrimPrefix(p.path, mod)
	for id, obj := range p.info.Uses {
		f, ok := obj.(*types.Func)
		if !ok || f.Pkg() == nil || !strings.HasPrefix(f.Pkg().Path(), mod) {
			continue
		}
		pos := p.fset.Position(id.Pos())
		file := path.Join(dir, filepath.Base(pos.Filename))
		for _, c := range callers {
			if c.name != f.Name() || c.pkg != "" && mod+c.pkg != f.Pkg().Path() {
				continue
			}
			// machinetest has to make tickets, or it could not test the guard.
			if c.pkg == "machine" && dir == "machine/machinetest" {
				continue
			}
			if !slices.Contains(c.allowed, dir) && !slices.Contains(c.allowed, file) {
				problems = append(problems, fmt.Sprintf("%s: only %v may use %s", pos, c.allowed, f.FullName()))
			}
		}
	}
	if slices.Contains(rawUsers, dir) {
		return problems
	}
	for expr, sel := range p.info.Selections {
		f, ok := sel.Obj().(*types.Func)
		// The second half finds a Raw that is embedded in another type.
		if ok && (isRaw(sel.Recv()) || isRaw(f.Signature().Recv().Type())) {
			problems = append(problems, fmt.Sprintf("%s: only %v may call %s", p.fset.Position(expr.Pos()), rawUsers, f.FullName()))
		}
	}
	return problems
}

func isRaw(t types.Type) bool {
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		t = p.Elem()
	}
	n, ok := types.Unalias(t).(*types.Named)
	if !ok || n.Obj().Pkg() == nil || n.Obj().Pkg().Path() != mod+"machine" {
		return false
	}
	return n.Obj().Name() == "Raw" || n.Obj().Name() == "RawStopper"
}

// kitSwitchProblems looks at files that carry no kit build tag, because load
// leaves the others out when it is given no tags.
func kitSwitchProblems(p pkg) (problems []string) {
	add := func(n ast.Node, what string) {
		problems = append(problems, fmt.Sprintf("%s: %s belongs in a file with //go:build kit", p.fset.Position(n.Pos()), what))
	}
	for expr, tv := range p.info.Types {
		if tv.Value == nil || tv.Value.Kind() != constant.String {
			continue
		}
		switch s := constant.StringVal(tv.Value); {
		case strings.Contains(s, "VALKEY_VM_HALT_AT"):
			add(expr, "the halt hook")
		case s == "always":
			add(expr, "restart mode always")
		}
	}
	for _, f := range p.files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.Ident:
				if n.Name == "KitDebug" {
					add(n, "KitDebug")
				}
			case *ast.FuncDecl:
				if n.Name.Name == "Now" && n.Recv != nil && !isEmptyStruct(p.info.TypeOf(n.Recv.List[0].Type)) {
					add(n, "a clock that can be set")
				}
			}
			return true
		})
	}
	return problems
}

// isEmptyStruct says whether a clock has no field, and so nothing that can be set.
func isEmptyStruct(t types.Type) bool {
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		t = p.Elem()
	}
	s, ok := t.Underlying().(*types.Struct)
	return ok && s.NumFields() == 0
}

// Loading the code.

// pkg is one type-checked package, without its test files.
type pkg struct {
	path  string
	fset  *token.FileSet
	files []*ast.File
	info  *types.Info
}

// goList asks the go command about our packages. "go test" does not see which
// files that command reads, so it would hand back an old cached pass after a
// file was added. Walking the folders from inside the test makes it look again.
func goList(t *testing.T, args ...string) []string {
	t.Helper()
	for _, dir := range []string{"../../internal", "../../cmd"} {
		if err := filepath.WalkDir(dir, func(_ string, _ os.DirEntry, err error) error { return err }); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("go", append([]string{"list"}, args...)...)
	// The tool runs on Linux, so the rules look at the files a Linux build uses.
	cmd.Env = append(os.Environ(), "GOOS=linux", "CGO_ENABLED=0")
	out, err := cmd.Output()
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			t.Fatalf("go list %v: %v\n%s", args, err, e.Stderr)
		}
		t.Fatalf("go list %v: %v", args, err)
	}
	return strings.Split(strings.TrimSpace(string(out)), "\n")
}

// ourPackages lists the packages under internal/ that exist now.
func ourPackages(t *testing.T) []string {
	t.Helper()
	pkgs := goList(t, mod+"...")
	for i := range pkgs {
		pkgs[i] = strings.TrimPrefix(pkgs[i], mod)
	}
	return pkgs
}

func imports(t *testing.T, pkg string) []string {
	t.Helper()
	return goList(t, "-f", `{{join .Imports "\n"}}`, mod+pkg)
}

// load type-checks our packages from source, in the order their imports need.
// Packages of others come from the compiler's export data.
func load(t *testing.T, tags string, patterns ...string) []pkg {
	t.Helper()
	src := newSources(t)
	var pkgs []pkg
	format := `{{.ImportPath}}|{{.Export}}|{{.Dir}}|{{join .GoFiles " "}}`
	for _, line := range goList(t, append([]string{"-deps", "-export", "-tags=" + tags, "-f", format}, patterns...)...) {
		f := strings.SplitN(line, "|", 4)
		if !strings.HasPrefix(f[0], root) {
			src.export[f[0]] = f[1]
			continue
		}
		var files []*ast.File
		for _, name := range strings.Fields(f[3]) {
			files = append(files, src.parse(filepath.Join(f[2], name), nil))
		}
		if len(files) > 0 {
			pkgs = append(pkgs, src.typeCheck(f[0], files))
		}
	}
	if len(pkgs) == 0 {
		t.Fatalf("no package found for %v", patterns)
	}
	return pkgs
}
