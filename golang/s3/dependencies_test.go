package s3_test

import (
	"os/exec"
	"strings"
	"sync"
	"testing"
)

// These pin the adapter's dependency footprint on this module's own build rather than trusting a
// comment, the way the Java module pins its HTTP client exclusions. A future SDK bump or an innocent
// import that pulls in the SDK's ambient credential chain, or the core package's dependency on S3,
// fails THIS build rather than a consumer's.

var (
	dependenciesMu    sync.Mutex
	dependenciesCache = map[string]string{}
)

// dependencies lists the import paths pkg depends on. `go list` takes seconds, so each package is asked once.
func dependencies(t *testing.T, pkg string) string {
	t.Helper()
	dependenciesMu.Lock()
	defer dependenciesMu.Unlock()
	if cached, ok := dependenciesCache[pkg]; ok {
		return cached
	}
	out, err := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}}", pkg).CombinedOutput()
	if err != nil {
		t.Fatalf("go list -deps %s: %v\n%s", pkg, err, out)
	}
	dependenciesCache[pkg] = "\n" + string(out)
	return dependenciesCache[pkg]
}

func TestTheAdapterNeverReachesTheSDKsAmbientCredentialChain(t *testing.T) {
	// Credentials come from the Config and nowhere else: no environment, no shared config file, no
	// instance metadata. A deployment with no credentials must be the unconfigured case, not an
	// accident of whichever machine it runs on.
	deps := dependencies(t, ".")
	for _, forbidden := range []string{
		"github.com/aws/aws-sdk-go-v2/config",
		"github.com/aws/aws-sdk-go-v2/feature/ec2/imds",
		"github.com/aws/aws-sdk-go-v2/service/sso",
		"github.com/aws/aws-sdk-go-v2/service/sts",
	} {
		if strings.Contains(deps, "\n"+forbidden+"\n") {
			t.Errorf("the adapter depends on %s", forbidden)
		}
	}
}

func TestNetHTTPIsThePresentHTTPClient(t *testing.T) {
	if !strings.Contains(dependencies(t, "."), "\nnet/http\n") {
		t.Error("the adapter does not use net/http")
	}
}

func TestTheCorePackageDoesNotDependOnTheAWSSDK(t *testing.T) {
	// A consumer who only wants the port, the key rule and an in-memory implementation for its own
	// suite should not inherit an S3 client or its CVE feed.
	if deps := dependencies(t, "github.com/blagojsk/storage/golang"); strings.Contains(deps, "github.com/aws/") {
		t.Errorf("the core package depends on the AWS SDK:\n%s", deps)
	}
}
