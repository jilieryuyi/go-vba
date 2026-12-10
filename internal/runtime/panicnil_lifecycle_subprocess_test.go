package runtime

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// Run panic(nil) lifecycle regressions under the legacy panicnil behavior.
// Modern Go versions otherwise convert panic(nil) to a non-nil runtime value,
// which would not exercise the recover()==nil branch these tests protect.
func TestPendingCleanupPanicNilWithGODEBUG(t *testing.T) {
	runPanicNilRegressionSubprocess(t, "TestPendingObjectReferenceCleanupRetryRestoresBatchAfterPanicNil")
}

func TestObjectReferenceClosePanicNilWithGODEBUG(t *testing.T) {
	runPanicNilRegressionSubprocess(t, "TestObjectReferenceCloseStateRestoresRetryAfterPanicNil")
}

func runPanicNilRegressionSubprocess(t *testing.T, testName string) {
	t.Helper()
	const helperEnv = "GOVBA_PANICNIL_LIFECYCLE_HELPER"
	if os.Getenv(helperEnv) == "1" {
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run=^"+testName+"$")
	env := os.Environ()
	found := false
	for i, entry := range env {
		if strings.HasPrefix(entry, "GODEBUG=") {
			env[i] = "GODEBUG=panicnil=1"
			found = true
			break
		}
	}
	if !found {
		env = append(env, "GODEBUG=panicnil=1")
	}
	cmd.Env = append(env, helperEnv+"=1")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s under GODEBUG=panicnil=1 failed: %v\n%s", testName, err, output)
	}
}
