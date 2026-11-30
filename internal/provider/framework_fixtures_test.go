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

package provider

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/access"
	gqlaccess "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/access"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/hierarchy"
)

// testAWSAccountID returns the AWS account ID from the AWS test configuration.
func testAWSAccountID(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAWSTestConfig(t)
	return conf.AccountID
}

// testAWSAccountName returns the AWS account name from the AWS test
// configuration.
func testAWSAccountName(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAWSTestConfig(t)
	return conf.AccountName
}

// testAWSProfile returns the AWS profile from the AWS test configuration.
func testAWSProfile(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAWSTestConfig(t)
	return conf.Profile
}

// testAzureCredentials returns the Azure service principal credentials from the
// Azure test configuration.
func testAzureCredentials(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAzureTestConfig(t)
	return conf.Credentials
}

// testAzureTenantDomain returns the Azure tenant domain from the Azure test
// configuration.
func testAzureTenantDomain(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAzureTestConfig(t)
	return conf.TenantDomain
}

// testAzureSubscriptionID returns the Azure subscription ID from the Azure test
// configuration.
func testAzureSubscriptionID(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAzureTestConfig(t)
	return conf.SubscriptionID
}

// testAzureSubscriptionName returns the Azure subscription name from the Azure
// test configuration.
func testAzureSubscriptionName(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAzureTestConfig(t)
	return conf.SubscriptionName
}

// testAzureResourceGroupName returns the cloud native protection resource group
// name from the Azure test configuration.
func testAzureResourceGroupName(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAzureTestConfig(t)
	return conf.CloudNativeProtection.ResourceGroupName
}

// testAzureResourceGroupRegion returns the cloud native protection resource
// group region from the Azure test configuration.
func testAzureResourceGroupRegion(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAzureTestConfig(t)
	return conf.CloudNativeProtection.ResourceGroupRegion
}

// testGCPCredentials returns the GCP service account credentials from the GCP
// test configuration.
func testGCPCredentials(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadGCPTestConfig(t)
	return conf.Credentials
}

// testGCPProjectID returns the GCP project ID from the GCP test configuration.
func testGCPProjectID(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadGCPTestConfig(t)
	return conf.ProjectID
}

// testGCPProjectName returns the GCP project name from the GCP test
// configuration.
func testGCPProjectName(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadGCPTestConfig(t)
	return conf.ProjectName
}

// testGCPProjectNumber returns the GCP project number from the GCP test
// configuration. The project number is a string in the schema, guarded by a
// numeric validator.
func testGCPProjectNumber(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadGCPTestConfig(t)
	return strconv.FormatInt(conf.ProjectNumber, 10)
}

// testGCPOrganizationName returns the GCP organization name from the GCP test
// configuration.
func testGCPOrganizationName(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadGCPTestConfig(t)
	return conf.OrganizationName
}

// testUniqueName returns a unique name for a test resource, suffixed with a
// random UUID so repeated or concurrent runs do not collide.
func testUniqueName(t *testing.T) string {
	t.Helper()

	id, err := uuid.NewRandom()
	if err != nil {
		t.Fatal(err)
	}

	return fmt.Sprintf("Test Name %s", id)
}

// testUniqueTagKey returns a unique custom tag or custom label key, suffixed
// with a random UUID so repeated or concurrent runs do not collide.
func testUniqueTagKey(t *testing.T) string {
	t.Helper()

	id, err := uuid.NewRandom()
	if err != nil {
		t.Fatal(err)
	}

	return fmt.Sprintf("terraform-acc-%s", id)
}

// testClient returns an RSC client for testing outside the Terraform provider.
// E.g. checking if resources have been destroyed in a check destroy function.
func testClient(t *testing.T) *polaris.Client {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	c, err := newClient(context.Background(), testCredentials(t), polaris.CacheParams{})
	if err != nil {
		t.Fatalf("failed to create test client: %s", err)
	}

	pc, err := c.polaris()
	if err != nil {
		t.Fatalf("failed to create test client: %s", err)
	}

	return pc
}

// testCredentials returns the RSC credentials from the environment.
//
// Note, this function returns the actual credentials and not just the path to
// the credentials file.
func testCredentials(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	credentials, err := loadTestCredentials(rscCredentialsEnv)
	if err != nil {
		t.Fatal(err)
	}

	return credentials
}

// testUserEmail returns the new user email from the RSC test configuration.
func testUserEmail(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadRSCTestConfig(t)
	return conf.NewUserEmail
}

// testSSOGroupName returns the new SSO group name from the RSC test
// configuration. Used by tests that exercise the SSO group resource lifecycle.
// The test is skipped if the value is not set in the RSC test configuration.
func testSSOGroupName(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadRSCTestConfig(t)
	if conf.NewSSOGroupName == "" {
		t.Skip("SSO group fixture not available: newSsoGroupName not set")
	}

	return conf.NewSSOGroupName
}

// testAuthDomainID returns the RSC-side auth domain ID from the RSC test
// configuration. The test is skipped if the value is not set.
func testAuthDomainID(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadRSCTestConfig(t)
	if conf.AuthDomainID == "" {
		t.Skip("SSO group fixture not available: authDomainId not set")
	}

	return conf.AuthDomainID
}

// testAWSArchivalLocationID returns the ID of a pre-existing AWS archival
// location without bucket tags.
func testAWSArchivalLocationID(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadRSCTestConfig(t)
	if conf.AWSArchivalLocationID == "" {
		t.Skip("AWS archival location fixture not available: awsArchivalLocationId not set")
	}

	return conf.AWSArchivalLocationID
}

// testAWSArchivalLocationName returns the name of the AWS archival location
// returned by testAWSArchivalLocationID.
func testAWSArchivalLocationName(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadRSCTestConfig(t)
	if conf.AWSArchivalLocationName == "" {
		t.Skip("AWS archival location fixture not available: awsArchivalLocationName not set")
	}

	return conf.AWSArchivalLocationName
}

// testAWSKeyManagerID
func testAWSKeyManagerID(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadRSCTestConfig(t)
	if conf.AWSKeyManagerID == "" {
		t.Skip("AWS key manager fixture not available: awsKeyManagerID not set")
	}

	return conf.AWSKeyManagerID
}

// testAWSKeyManagerName
func testAWSKeyManagerName(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadRSCTestConfig(t)
	if conf.AWSKeyManagerName == "" {
		t.Skip("AWS key manager fixture not available: awsKeyManagerName not set")
	}

	return conf.AWSKeyManagerName
}

// testAWSKeyManagerRegion
func testAWSKeyManagerRegion(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadRSCTestConfig(t)
	if conf.AWSKeyManagerRegion == "" {
		t.Skip("AWS key manager fixture not available: awsKeyManagerRegion not set")
	}

	return conf.AWSKeyManagerRegion
}

// testAzureKeyManagerID
func testAzureKeyManagerID(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadRSCTestConfig(t)
	if conf.AzureKeyManagerID == "" {
		t.Skip("Azure key manager fixture not available: azureKeyManagerID not set")
	}

	return conf.AzureKeyManagerID
}

// testAzureKeyManagerName
func testAzureKeyManagerName(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadRSCTestConfig(t)
	if conf.AzureKeyManagerName == "" {
		t.Skip("Azure key manager fixture not available: azureKeyManagerName not set")
	}

	return conf.AzureKeyManagerName
}

// testAzureKeyManagerRegion
func testAzureKeyManagerRegion(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadRSCTestConfig(t)
	if conf.AzureKeyManagerRegion == "" {
		t.Skip("Azure key manager fixture not available: azureKeyManagerRegion not set")
	}

	return conf.AzureKeyManagerRegion
}

// testGCPKeyManagerID
func testGCPKeyManagerID(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadRSCTestConfig(t)
	if conf.GCPKeyManagerID == "" {
		t.Skip("GCP key manager fixture not available: gcpKeyManagerID not set")
	}

	return conf.GCPKeyManagerID
}

// testGCPKeyManagerName
func testGCPKeyManagerName(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadRSCTestConfig(t)
	if conf.GCPKeyManagerName == "" {
		t.Skip("GCP key manager fixture not available: gcpKeyManagerName not set")
	}

	return conf.GCPKeyManagerName
}

// testGCPKeyManagerRegion
func testGCPKeyManagerRegion(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadRSCTestConfig(t)
	if conf.GCPKeyManagerRegion == "" {
		t.Skip("GCP key manager fixture not available: gcpKeyManagerRegion not set")
	}

	return conf.GCPKeyManagerRegion
}

// createTestRole creates a custom role via the SDK and registers a cleanup
// function to delete it. The role will have the VIEW_CLUSTER and
// VIEW_CLUSTER_REFERENCE permissions on the CLUSTER_ROOT. Returns the role ID.
func createTestRole(t *testing.T, name string) uuid.UUID {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	polarisClient := testClient(t)

	desc := "Test Role: Delete Me!"
	roleID, err := access.Wrap(polarisClient).CreateRole(t.Context(), name, desc, []gqlaccess.Permission{{
		Operation: string(gqlaccess.OperationViewCluster),
		ObjectsForHierarchyTypes: []gqlaccess.ObjectsForHierarchyType{{
			SnappableType: "AllSubHierarchyType",
			ObjectIDs:     []string{hierarchy.ClusterRoot},
		}},
	}, {
		// RSC adds VIEW_CLUSTER_REFERENCE automatically with VIEW_CLUSTER, so
		// grant it explicitly to keep the role free of drift.
		Operation: string(gqlaccess.OperationViewClusterReference),
		ObjectsForHierarchyTypes: []gqlaccess.ObjectsForHierarchyType{{
			SnappableType: "AllSubHierarchyType",
			ObjectIDs:     []string{hierarchy.ClusterRoot},
		}},
	}})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := access.Wrap(polarisClient).DeleteRole(context.Background(), roleID); err != nil {
			t.Fatalf("failed to delete test role %q: %s", roleID, err)
		}
	})

	return roleID
}

// createTestRoleWithUniqueName creates a custom role with a unqiue name via
// the SDK and registers a cleanup function to delete it. The role will have
// the VIEW_CLUSTER and VIEW_CLUSTER_REFERENCE permissions on the CLUSTER_ROOT.
// Returns the role ID.
func createTestRoleWithUniqueName(t *testing.T) uuid.UUID {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	id, err := uuid.NewRandom()
	if err != nil {
		t.Fatal(err)
	}

	return createTestRole(t, fmt.Sprintf("Test Role %s", id.String()))
}

// createTestUser creates a user with the specified email and role via the SDK.
// Registers a cleanup function to delete the user. Returns the user ID.
func createTestUser(t *testing.T, email string, roleID uuid.UUID) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	polarisClient := testClient(t)

	userID, err := access.Wrap(polarisClient).CreateUser(t.Context(), email, []uuid.UUID{roleID})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := access.Wrap(polarisClient).DeleteUser(context.Background(), userID); err != nil {
			t.Fatalf("failed to delete test user %q: %s", userID, err)
		}
	})

	return userID
}

// customTagsImportID returns the import ID of a custom tags resource scoped to
// a cloud account, which is the cloud account ID.
func customTagsImportID(resourceName string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("resource not found: %s", resourceName)
		}

		return rs.Primary.Attributes[keyCloudAccountID], nil
	}
}

// skipUnlessAcceptanceTest skips the test if the TF_ACC environment variable is
// not set.
func skipUnlessAcceptanceTest(t *testing.T) {
	t.Helper()

	if os.Getenv("TF_ACC") == "" {
		t.Skip("Acceptance tests skipped unless env 'TF_ACC' set")
	}
}

// skipUnlessSSOGroupDefined skips the test if fixtures required for SSO group
// tests are not set.
func skipUnlessSSOGroupDefined(t *testing.T) {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	testAuthDomainID(t)
	testSSOGroupName(t)
}

// skipUnlessFeatureEnabled skips the test if the specified feature is not
// enabled.
func skipUnlessFeatureEnabled(t *testing.T, featureFlag core.FeatureFlagName) {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	ctx := context.Background()
	c, err := newClient(ctx, testCredentials(t), polaris.CacheParams{})
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	if !c.flag(ctx, featureFlag) {
		t.Skipf("Feature flag %q not enabled", featureFlag)
	}
}
