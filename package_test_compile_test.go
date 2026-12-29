package gotests

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"sync"
	"testing"
)

// TestPackageTestOutputCompiles checks that tests generated for an external
// _test package build against the package under test, which golden files
// alone cannot show.
func TestPackageTestOutputCompiles(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the go command")
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go command not found")
	}
	const src = "testdata/packagetest/shapes/shapes.go"
	gts, err := GenerateTests(src, &Options{PackageTest: true, Subtests: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(gts) != 1 {
		t.Fatalf("GenerateTests(%s) returned %d tests, want 1", src, len(gts))
	}

	// Recreate the package at the import path the generated test expects:
	// github.com/cweill/gotests/testdata/packagetest/shapes.
	mod := t.TempDir()
	pkg := filepath.Join(mod, "shapes")
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{
		filepath.Join(mod, "go.mod"):         []byte("module github.com/cweill/gotests/testdata/packagetest\n\ngo 1.24\n"),
		filepath.Join(pkg, "shapes.go"):      b,
		filepath.Join(pkg, "shapes_test.go"): gts[0].Output,
	}
	if err := os.Mkdir(pkg, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, data := range files {
		if err := os.WriteFile(name, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	cmd := exec.Command(goBin, "test", "-count=1", "-run", "^$", "./shapes")
	cmd.Dir = mod
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod", "GOPROXY=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated _test package does not compile: %v\n%s\n--- shapes_test.go:\n%s", err, out, gts[0].Output)
	}
}

// TestTypeParamConstraintOutputCompiles checks the types of generated tests
// when the constraint of a type parameter refers to another type parameter.
func TestTypeParamConstraintOutputCompiles(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the go command")
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go command not found")
	}
	const src = `package list

type List[S ~[]E, E any] struct{ s S }

func (l *List[S, E]) Set(s S, e E) bool { return true }

func First[S ~[]E, E any](s S) E { return s[0] }

func Keys[M ~map[K]V, K comparable, V any](m M) []K { return nil }

func Ptr[T any, P interface{ *T }](p P) T { return *p }
`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module list\n\ngo 1.24\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "list.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	gts, err := GenerateTests(filepath.Join(dir, "list.go"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(gts) != 1 {
		t.Fatalf("GenerateTests() returned %d results, want 1", len(gts))
	}
	if err := os.WriteFile(filepath.Join(dir, "list_test.go"), gts[0].Output, 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(goBin, "test", "-count=1", "-run", "^$", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod", "GOPROXY=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated test does not compile: %v\n%s\n--- list_test.go:\n%s", err, out, gts[0].Output)
	}
}

func TestMethodConstraintReportsSkipped(t *testing.T) {
	const src = `package less

import "fmt"

type Lesser[T any] interface{ Less(T) bool }

type Sorted[T Lesser[T]] struct{ s []T }

func (s *Sorted[T]) Add(v T) {}

func Self[T interface{ Less(T) bool }](a, b T) bool { return a.Less(b) }

func Join[K comparable, V fmt.Stringer](m map[K]V) string { return "" }

func Max[T int | float64](a, b T) T { return a }
`
	path := filepath.Join(t.TempDir(), "less.go")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var skipped []SkippedFunction
	gts, err := GenerateTests(path, &Options{OnSkip: func(s SkippedFunction) { skipped = append(skipped, s) }})
	if err != nil {
		t.Fatal(err)
	}
	if len(gts) != 1 || len(gts[0].Functions) != 1 || gts[0].Functions[0].Name != "Max" {
		t.Errorf("GenerateTests() = %+v, want a test for Max only", gts)
	}
	const reason = "no built-in type has the methods that type parameter "
	want := []SkippedFunction{
		{Path: path, Name: "Sorted[T].Add", Reason: reason + "T Lesser[T] requires"},
		{Path: path, Name: "Self", Reason: reason + "T interface{Less(T) bool} requires"},
		{Path: path, Name: "Join", Reason: reason + "V fmt.Stringer requires"},
	}
	if !reflect.DeepEqual(skipped, want) {
		t.Errorf("skipped = %+v, want %+v", skipped, want)
	}
}

func TestRenamedReceiverTypeParamOutputCompiles(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the go command")
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go command not found")
	}

	dir := t.TempDir()
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", []byte("module genericreceiver\n\ngo 1.24\n"))
	for _, name := range []string{"types.go", "methods.go"} {
		b, err := os.ReadFile(filepath.Join("testdata/genericreceiver", name))
		if err != nil {
			t.Fatal(err)
		}
		write(name, b)
	}

	for _, packageTest := range []bool{false, true} {
		t.Run(fmt.Sprintf("PackageTest=%v", packageTest), func(t *testing.T) {
			_ = os.Remove(filepath.Join(dir, "methods_test.go"))
			gts, err := GenerateTests(filepath.Join(dir, "methods.go"), &Options{PackageTest: packageTest})
			if err != nil {
				t.Fatal(err)
			}
			if len(gts) != 1 {
				t.Fatalf("GenerateTests() returned %d results, want 1", len(gts))
			}
			write("methods_test.go", gts[0].Output)

			cmd := exec.Command(goBin, "test", "-count=1", "-run", "^$", ".")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod", "GOPROXY=off")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("generated test does not compile: %v\n%s\n--- methods_test.go:\n%s", err, out, gts[0].Output)
			}
		})
	}
}

func TestPackageTestReportsSkipped(t *testing.T) {
	const src = "testdata/packagetest/shapes/shapes.go"
	var mu sync.Mutex
	var skipped []SkippedFunction
	onSkip := func(s SkippedFunction) {
		mu.Lock()
		defer mu.Unlock()
		skipped = append(skipped, s)
	}

	gts, err := GenerateTests(src, &Options{PackageTest: true, OnSkip: onSkip})
	if err != nil {
		t.Fatal(err)
	}
	if len(gts) != 1 {
		t.Fatalf("GenerateTests() returned %d tests, want 1", len(gts))
	}
	abs, err := filepath.Abs(src)
	if err != nil {
		t.Fatal(err)
	}
	want := []SkippedFunction{
		{Path: abs, Name: "Configure", Reason: "uses unexported type config"},
		{Path: abs, Name: "server.Start", Reason: "receiver type server is unexported"},
	}
	if !reflect.DeepEqual(skipped, want) {
		t.Errorf("skipped = %+v, want %+v", skipped, want)
	}

	// When every selected function is skipped, no result is returned, so
	// callers that write each result's Output never empty a test file.
	skipped = nil
	gts, err = GenerateTests(src, &Options{PackageTest: true, Only: regexp.MustCompile(`^Configure$`), OnSkip: onSkip})
	if err != nil {
		t.Fatal(err)
	}
	if len(gts) != 0 {
		t.Errorf("all functions skipped: GenerateTests() returned %d results, want 0", len(gts))
	}
	if len(skipped) != 1 {
		t.Errorf("all functions skipped: OnSkip called %d times, want 1", len(skipped))
	}
}
