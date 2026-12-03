package patch_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tool/tools/patch"
)

func FuzzParse(f *testing.F) {
	f.Add(`--- a/hello.txt
+++ b/hello.txt
@@ -1,3 +1,3 @@
 line one
-line two
+line TWO
 line three
`)
	f.Add(`--- a/file.go
+++ b/file.go
@@ -1,4 +1,4 @@
 package main
-// old comment
+// new comment
 
 import "fmt"
@@ -10,3 +10,4 @@
 func main() {
+	// added
 	fmt.Println("hello")
 }
`)
	f.Add(`--- /dev/null
+++ b/new.txt
@@ -0,0 +1,2 @@
+hello
+world
`)
	f.Add("")
	f.Add("not a diff")

	f.Fuzz(func(_ *testing.T, diff string) {
		if len(diff) > 8192 {
			diff = diff[:8192]
		}
		patches, err := patch.Parse(diff)
		if err != nil {
			return
		}
		src := strings.Split("line one\nline two\nline three", "\n")
		for _, fp := range patches {
			_, _, _ = patch.ApplyHunks(src, fp.Hunks, patch.DefaultFuzzFactor)
		}
	})
}
