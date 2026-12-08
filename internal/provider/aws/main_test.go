// Copyright 2026 Rubrik, Inc.
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to
// deal in the Software without restriction, including without limitation the
// rights to use, copy, modify, merge, publish, distribute, sublicense, and/or
// sell copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in
// all copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
// FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER
// DEALINGS IN THE SOFTWARE.

package aws_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/hashicorp/terraform-exec/tfexec"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/acctest"
)

// The AWS acceptance tests come in two groups:
//
//   - The onboarding tests onboard the AWS account themselves. They run first,
//     one at a time, since there is only one AWS account. They must not call
//     t.Parallel.
//
//   - The other tests use the shared AWS account. They call
//     sharedAWSAccountID, which calls t.Parallel, so they wait until all
//     onboarding tests have finished and then run in parallel with each other.
//     The first of them to run onboards the shared account, using the
//     Terraform configuration in sharedAccountDir, and TestMain removes it
//     after all tests have finished.

// sharedAccountDir is the directory holding the Terraform configuration and
// the state of the shared AWS account.
const sharedAccountDir = "testdata/shared_account"

// sharedAccountOnboarded is set when the onboarding of the shared AWS account
// starts. It's set before the onboarding, so a partial onboarding is also
// removed.
var sharedAccountOnboarded atomic.Bool

// sharedAWSAccount onboards the shared AWS account and returns its RSC cloud
// account ID. The onboarding runs once; later calls return the same ID and
// error.
var sharedAWSAccount = sync.OnceValues(func() (string, error) {
	sharedAccountOnboarded.Store(true)

	ctx := context.Background()
	tf, err := sharedAccountTerraform(ctx)
	if err != nil {
		return "", err
	}
	if err := tf.Apply(ctx, tfexec.Var("account_file="+os.Getenv(acctest.AWSAccountFileEnv))); err != nil {
		return "", fmt.Errorf("failed to apply %s: %s", sharedAccountDir, err)
	}

	outputs, err := tf.Output(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to read outputs of %s: %s", sharedAccountDir, err)
	}
	var cloudAccountID string
	if err := json.Unmarshal(outputs["cloud_account_id"].Value, &cloudAccountID); err != nil {
		return "", fmt.Errorf("failed to unmarshal cloud_account_id output: %s", err)
	}

	return cloudAccountID, nil
})

// sharedAWSAccountID returns the RSC cloud account ID of the shared AWS
// account, onboarding it the first time it's called. It marks the test as
// parallel, so the test runs after the onboarding tests. A test calling it
// must use resource.Test, since resource.ParallelTest would call t.Parallel a
// second time, which panics.
func sharedAWSAccountID(t *testing.T) string {
	t.Helper()
	acctest.SkipUnlessAcceptanceTest(t)

	t.Parallel()
	cloudAccountID, err := sharedAWSAccount()
	if err != nil {
		t.Fatalf("failed to onboard the shared AWS account: %s", err)
	}

	return cloudAccountID
}

// sharedAccountTerraform returns a Terraform instance for the shared AWS
// account configuration, initialized and ready to use. The Terraform binary
// is the one in TF_ACC_TERRAFORM_PATH, or the one in PATH.
func sharedAccountTerraform(ctx context.Context) (*tfexec.Terraform, error) {
	execPath := os.Getenv("TF_ACC_TERRAFORM_PATH")
	if execPath == "" {
		var err error
		if execPath, err = exec.LookPath("terraform"); err != nil {
			return nil, fmt.Errorf("failed to find terraform: %s", err)
		}
	}

	tf, err := tfexec.NewTerraform(sharedAccountDir, execPath)
	if err != nil {
		return nil, fmt.Errorf("failed to create terraform for %s: %s", sharedAccountDir, err)
	}
	if err := tf.Init(ctx); err != nil {
		return nil, fmt.Errorf("failed to init %s: %s", sharedAccountDir, err)
	}

	return tf, nil
}

// TestMain removes the shared AWS account after all tests have finished, if
// it was onboarded. Before running the tests, it removes a shared AWS account
// left behind by an earlier run that crashed or was killed, since the
// onboarding tests require the account to not be onboarded.
func TestMain(m *testing.M) {
	ctx := context.Background()

	var state struct {
		Resources []json.RawMessage `json:"resources"`
	}
	buf, err := os.ReadFile(filepath.Join(sharedAccountDir, "terraform.tfstate"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Fatalf("failed to read the shared AWS account state: %s", err)
	}
	if err == nil {
		if err := json.Unmarshal(buf, &state); err != nil {
			log.Fatalf("failed to unmarshal the shared AWS account state: %s", err)
		}
	}
	if os.Getenv(resource.EnvTfAcc) != "" && len(state.Resources) > 0 {
		log.Print("removing the shared AWS account left behind by an earlier run")
		tf, err := sharedAccountTerraform(ctx)
		if err != nil {
			log.Fatal(err)
		}
		if err := tf.Destroy(ctx, tfexec.Var("account_file="+os.Getenv(acctest.AWSAccountFileEnv))); err != nil {
			log.Fatalf("failed to destroy %s: %s", sharedAccountDir, err)
		}
	}

	code := m.Run()

	if sharedAccountOnboarded.Load() {
		tf, err := sharedAccountTerraform(ctx)
		if err == nil {
			err = tf.Destroy(ctx, tfexec.Var("account_file="+os.Getenv(acctest.AWSAccountFileEnv)))
		}
		if err != nil {
			log.Printf("failed to destroy %s: %s", sharedAccountDir, err)
			code = 1
		}
	}

	os.Exit(code)
}
