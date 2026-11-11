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
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/config"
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

// testAzurePrincipalID returns the Azure service principal app ID from the
// Azure test configuration.
func testAzurePrincipalID(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAzureTestConfig(t)
	return conf.PrincipalID
}

// testAzurePrincipalName returns the Azure service principal app name from the
// Azure test configuration.
func testAzurePrincipalName(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAzureTestConfig(t)
	return conf.PrincipalName
}

// testAzurePrincipalSecret returns the Azure service principal app secret from
// the Azure test configuration.
func testAzurePrincipalSecret(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAzureTestConfig(t)
	return conf.PrincipalSecret
}

// testAzureSubscriptionID returns the Azure subscription ID from the Azure test
// configuration.
func testAzureSubscriptionID(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAzureTestConfig(t)
	return conf.SubscriptionID
}

// testAzureTenantID returns the Azure tenant ID from the Azure test
// configuration.
func testAzureTenantID(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAzureTestConfig(t)
	return conf.TenantID
}

// testAzureSubscriptionName returns the Azure subscription name from the Azure
// test configuration.
func testAzureSubscriptionName(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAzureTestConfig(t)
	return conf.SubscriptionName
}

// testAzureManagementGroup returns the optional management-group fixture.
func testAzureManagementGroup(t *testing.T) testAzureSubscription {
	t.Helper()
	skipUnlessAcceptanceTest(t)
	if os.Getenv(azureSubscriptionFileEnv) == "" {
		t.Skip("Azure management-group fixture not available: TEST_AZURESUBSCRIPTION_FILE is not set")
	}
	_, conf := loadAzureTestConfig(t)
	group := conf.ManagementGroup
	if group.ID == "" || len(group.SubscriptionIDs) < 2 || group.SubscriptionIDs[0] == "" || group.SubscriptionIDs[1] == "" ||
		conf.TenantDomain == "" || conf.Credentials == "" {
		t.Skip("Azure management-group fixture not available: set managementGroup.id, two managementGroup.subscriptionIds, tenantDomain, and credentials in TEST_AZURESUBSCRIPTION_FILE")
	}
	first, firstErr := uuid.Parse(group.SubscriptionIDs[0])
	second, secondErr := uuid.Parse(group.SubscriptionIDs[1])
	if firstErr != nil || secondErr != nil || first == uuid.Nil || second == uuid.Nil || first == second {
		t.Fatal("managementGroup.subscriptionIds must start with two distinct Azure subscription UUIDs")
	}
	return conf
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

// testAzureExocomputeRegion returns the first Exocompute region from the Azure
// test configuration. The test is skipped if no region is set.
func testAzureExocomputeRegion(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAzureTestConfig(t)
	if len(conf.Exocompute.Regions) == 0 {
		t.Skip("Azure Exocompute fixture not available: exocompute.regions not set")
	}

	return conf.Exocompute.Regions[0]
}

// testAzureExocomputeResourceGroupName returns the Exocompute resource group
// name from the Azure test configuration.
func testAzureExocomputeResourceGroupName(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAzureTestConfig(t)
	return conf.Exocompute.ResourceGroupName
}

// testAzureExocomputeResourceGroupRegion returns the Exocompute resource group
// region from the Azure test configuration.
func testAzureExocomputeResourceGroupRegion(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAzureTestConfig(t)
	return conf.Exocompute.ResourceGroupRegion
}

// testAzureExocomputeSubnetID returns the Exocompute subnet ID from the Azure
// test configuration. The subnet must be in the first Exocompute region. The
// test is skipped if no subnet is set.
func testAzureExocomputeSubnetID(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAzureTestConfig(t)
	if conf.Exocompute.SubnetID == "" {
		t.Skip("Azure Exocompute fixture not available: exocompute.subnetId not set")
	}

	return conf.Exocompute.SubnetID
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

// testUniqueStorageAccountNamePrefix returns a unique storage account name
// prefix which can be used by both region specific archival locations and
// source region archival locations.
func testUniqueStorageAccountNamePrefix(t *testing.T) string {
	t.Helper()

	return "tfacc" + strings.ReplaceAll(uuid.NewString(), "-", "")[:11]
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

// testAWSRCVRegion returns the RCV region from the AWS test configuration. The
// test is skipped if the value is not set.
func testAWSRCVRegion(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAWSTestConfig(t)
	if conf.RCV.Region == "" {
		t.Skip("AWS RCV fixture not available: rcv.region not set")
	}

	return conf.RCV.Region
}

// testAWSArchivalRegion returns the archival region from the AWS test
// configuration. The test is skipped if the value is not set.
func testAWSArchivalRegion(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAWSTestConfig(t)
	if conf.Archival.Region == "" {
		t.Skip("AWS archival fixture not available: archival.region not set")
	}

	return conf.Archival.Region
}

// testAWSKMSRegion returns the KMS region from the AWS test configuration. The
// test is skipped if the value is not set.
func testAWSKMSRegion(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAWSTestConfig(t)
	if conf.KMS.Region == "" {
		t.Skip("AWS KMS fixture not available: kms.region not set")
	}

	return conf.KMS.Region
}

// testAWSKMSKeyIDs returns the KMS key IDs from the AWS test configuration.
// The test is skipped if fewer than two keys are set.
func testAWSKMSKeyIDs(t *testing.T) []string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAWSTestConfig(t)
	if len(conf.KMS.KeyIDs) < 2 {
		t.Skip("AWS KMS fixture not available: kms.keyIds must hold two keys")
	}

	return conf.KMS.KeyIDs
}

// testAWSCloudApplicationTargetAccountID returns the ID of the AWS account
// used as the target of cloud applications, from the crossAccountId field of
// the AWS test configuration. The test is skipped if the value is not set.
func testAWSCloudApplicationTargetAccountID(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAWSTestConfig(t)
	if conf.CrossAccountID == "" {
		t.Skip("AWS cloud application target fixture not available: crossAccountId not set")
	}

	return conf.CrossAccountID
}

// testAWSCloudApplicationTargetAccountName returns the name of the AWS account
// used as the target of cloud applications, from the crossAccountName field of
// the AWS test configuration. The test is skipped if the value is not set.
func testAWSCloudApplicationTargetAccountName(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAWSTestConfig(t)
	if conf.CrossAccountName == "" {
		t.Skip("AWS cloud application target fixture not available: crossAccountName not set")
	}

	return conf.CrossAccountName
}

// testAWSCloudApplicationTargetRole returns the ARN of the IAM role assumed to
// manage the AWS account used as the target of cloud applications, from the
// crossAccountRole field of the AWS test configuration. The test is skipped if
// the value is not set.
func testAWSCloudApplicationTargetRole(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAWSTestConfig(t)
	if conf.CrossAccountRole == "" {
		t.Skip("AWS cloud application target fixture not available: crossAccountRole not set")
	}

	return conf.CrossAccountRole
}

// testAzureRCVRegion returns the RCV region from the Azure test configuration.
// The test is skipped if the value is not set.
func testAzureRCVRegion(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAzureTestConfig(t)
	if conf.RCV.Region == "" {
		t.Skip("Azure RCV fixture not available: rcv.region not set")
	}

	return conf.RCV.Region
}

// testAzureArchivalRegion returns the first archival region from the Azure test
// configuration. The test is skipped if no region is set.
func testAzureArchivalRegion(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAzureTestConfig(t)
	if len(conf.Archival.Regions) == 0 {
		t.Skip("Azure archival fixture not available: archival.regions not set")
	}

	return conf.Archival.Regions[0]
}

// testAzureArchivalResourceGroupName returns the archival resource group name
// from the Azure test configuration. The test is skipped if the value is not
// set.
func testAzureArchivalResourceGroupName(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAzureTestConfig(t)
	if conf.Archival.ResourceGroupName == "" {
		t.Skip("Azure archival fixture not available: archival.resourceGroupName not set")
	}

	return conf.Archival.ResourceGroupName
}

// testAzureArchivalResourceGroupRegion returns the archival resource group
// region from the Azure test configuration. The test is skipped if the value
// is not set.
func testAzureArchivalResourceGroupRegion(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAzureTestConfig(t)
	if conf.Archival.ResourceGroupRegion == "" {
		t.Skip("Azure archival fixture not available: archival.resourceGroupRegion not set")
	}

	return conf.Archival.ResourceGroupRegion
}

// testAzureKMSRegion returns the KMS region from the Azure test configuration.
// The test is skipped if the value is not set.
func testAzureKMSRegion(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAzureTestConfig(t)
	if conf.KMS.Region == "" {
		t.Skip("Azure KMS fixture not available: kms.region not set")
	}

	return conf.KMS.Region
}

// testAzureKMSVaultName returns the key vault name from the Azure test
// configuration. The test is skipped if the value is not set.
func testAzureKMSVaultName(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAzureTestConfig(t)
	if conf.KMS.VaultName == "" {
		t.Skip("Azure KMS fixture not available: kms.vaultName not set")
	}

	return conf.KMS.VaultName
}

// testAzureKMSKeys returns the key vault keys from the Azure test
// configuration. The test is skipped if fewer than two keys are set.
func testAzureKMSKeys(t *testing.T) []testKMSKey {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadAzureTestConfig(t)
	if len(conf.KMS.Keys) < 2 {
		t.Skip("Azure KMS fixture not available: kms.keys must hold two keys")
	}

	return conf.KMS.Keys
}

// testGCPRCVRegion returns the RCV region from the GCP test configuration. The
// test is skipped if the value is not set.
func testGCPRCVRegion(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadGCPTestConfig(t)
	if conf.RCV.Region == "" {
		t.Skip("GCP RCV fixture not available: rcv.region not set")
	}

	return conf.RCV.Region
}

// testGCPArchivalRegion returns the archival region from the GCP test
// configuration. The test is skipped if the value is not set.
func testGCPArchivalRegion(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadGCPTestConfig(t)
	if conf.Archival.Region == "" {
		t.Skip("GCP archival fixture not available: archival.region not set")
	}

	return conf.Archival.Region
}

// testGCPKMSRegion returns the KMS region from the GCP test configuration. The
// test is skipped if the value is not set.
func testGCPKMSRegion(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadGCPTestConfig(t)
	if conf.KMS.Region == "" {
		t.Skip("GCP KMS fixture not available: kms.region not set")
	}

	return conf.KMS.Region
}

// testGCPKMSKeyRing returns the key ring from the GCP test configuration. The
// test is skipped if the value is not set.
func testGCPKMSKeyRing(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadGCPTestConfig(t)
	if conf.KMS.KeyRing == "" {
		t.Skip("GCP KMS fixture not available: kms.keyRing not set")
	}

	return conf.KMS.KeyRing
}

// testGCPKMSKeys returns the Cloud KMS keys from the GCP test configuration.
// The test is skipped if fewer than two keys are set.
func testGCPKMSKeys(t *testing.T) []testKMSKey {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadGCPTestConfig(t)
	if len(conf.KMS.Keys) < 2 {
		t.Skip("GCP KMS fixture not available: kms.keys must hold two keys")
	}

	return conf.KMS.Keys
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

// awsCloudClusterFileEnv is the environment variable holding the path of the
// JSON file with the network inputs of the AWS cloud cluster acceptance tests.
const awsCloudClusterFileEnv = "TEST_AWSCLOUDCLUSTER_FILE"

// testAWSCloudCluster holds the inputs of the AWS cloud cluster acceptance
// tests. The account must be onboarded to RSC with the Server and Apps feature,
// and the cluster is created in the subnet, with the VPC, security groups,
// instance profile and bucket given here.
type testAWSCloudCluster struct {
	CloudAccountID      string   `json:"cloudAccountId"`
	Region              string   `json:"region"`
	CDMVersion          string   `json:"cdmVersion"`
	InstanceType        string   `json:"instanceType"`
	InstanceProfileName string   `json:"instanceProfileName"`
	VPCID               string   `json:"vpcId"`
	SubnetID            string   `json:"subnetId"`
	SecurityGroupIDs    []string `json:"securityGroupIds"`
	BucketName          string   `json:"bucketName"`
	AdminEmail          string   `json:"adminEmail"`
	DNSNameServers      []string `json:"dnsNameServers"`
	NTPServers          []string `json:"ntpServers"`
}

// testAWSCloudClusterConfig returns the AWS cloud cluster test configuration.
// The test is skipped if TEST_AWSCLOUDCLUSTER_FILE is not set.
func testAWSCloudClusterConfig(t *testing.T) testAWSCloudCluster {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	path := os.Getenv(awsCloudClusterFileEnv)
	if path == "" {
		t.Skipf("AWS cloud cluster fixture not available: env '%s' not set", awsCloudClusterFileEnv)
	}
	buf, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read file %s: %s", awsCloudClusterFileEnv, err)
	}
	var conf testAWSCloudCluster
	if err := json.Unmarshal(buf, &conf); err != nil {
		t.Fatalf("failed to unmarshal JSON from %s: %s", awsCloudClusterFileEnv, err)
	}

	return conf
}

// azureCloudClusterFileEnv is the environment variable holding the path of the
// JSON file with the network inputs of the Azure cloud cluster acceptance
// tests.
const azureCloudClusterFileEnv = "TEST_AZURECLOUDCLUSTER_FILE"

// testAzureCloudCluster holds the inputs of the Azure cloud cluster acceptance
// tests. The subscription must be onboarded to RSC with the Server and Apps
// feature, and the cluster is created with the resource groups, storage
// account, container, managed identity, VNet, subnet and network security
// group given here.
type testAzureCloudCluster struct {
	CloudAccountID               string   `json:"cloudAccountId"`
	Region                       string   `json:"region"`
	CDMVersion                   string   `json:"cdmVersion"`
	InstanceType                 string   `json:"instanceType"`
	ResourceGroupName            string   `json:"resourceGroupName"`
	StorageAccountName           string   `json:"storageAccountName"`
	ContainerName                string   `json:"containerName"`
	UserAssignedManagedIdentity  string   `json:"userAssignedManagedIdentityName"`
	NetworkResourceGroup         string   `json:"networkResourceGroup"`
	VnetResourceGroup            string   `json:"vnetResourceGroup"`
	Vnet                         string   `json:"vnet"`
	Subnet                       string   `json:"subnet"`
	NetworkSecurityGroup         string   `json:"networkSecurityGroup"`
	NetworkSecurityResourceGroup string   `json:"networkSecurityResourceGroup"`
	AdminEmail                   string   `json:"adminEmail"`
	DNSNameServers               []string `json:"dnsNameServers"`
	NTPServers                   []string `json:"ntpServers"`
}

// testAzureCloudClusterConfig returns the Azure cloud cluster test
// configuration. The test is skipped if TEST_AZURECLOUDCLUSTER_FILE is not set.
func testAzureCloudClusterConfig(t *testing.T) testAzureCloudCluster {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	path := os.Getenv(azureCloudClusterFileEnv)
	if path == "" {
		t.Skipf("Azure cloud cluster fixture not available: env '%s' not set", azureCloudClusterFileEnv)
	}
	buf, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read file %s: %s", azureCloudClusterFileEnv, err)
	}
	var conf testAzureCloudCluster
	if err := json.Unmarshal(buf, &conf); err != nil {
		t.Fatalf("failed to unmarshal JSON from %s: %s", azureCloudClusterFileEnv, err)
	}

	return conf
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

// skipUnlessAWSRCVDefined skips the test if fixtures required for
// AWS RCV tests, the rcv section of TEST_AWSACCOUNT_FILE, are not set.
func skipUnlessAWSRCVDefined(t *testing.T) {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	testAWSRCVRegion(t)
}

// skipUnlessAWSArchivalDefined skips the test if fixtures required for
// AWS Archival tests, the archival section of TEST_AWSACCOUNT_FILE, are not set.
func skipUnlessAWSArchivalDefined(t *testing.T) {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	testAWSArchivalRegion(t)
}

// skipUnlessAWSKMSDefined skips the test if fixtures required for
// AWS KMS tests, the kms section of TEST_AWSACCOUNT_FILE, are not set.
func skipUnlessAWSKMSDefined(t *testing.T) {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	testAWSKMSRegion(t)
	testAWSKMSKeyIDs(t)
}

// skipUnlessAzureRCVDefined skips the test if fixtures required for
// Azure RCV tests, the rcv section of TEST_AZURESUBSCRIPTION_FILE, are not set.
func skipUnlessAzureRCVDefined(t *testing.T) {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	testAzureRCVRegion(t)
}

// skipUnlessAzureArchivalDefined skips the test if fixtures required for
// Azure Archival tests, the archival section of TEST_AZURESUBSCRIPTION_FILE, are not set.
func skipUnlessAzureArchivalDefined(t *testing.T) {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	testAzureArchivalRegion(t)
	testAzureArchivalResourceGroupName(t)
	testAzureArchivalResourceGroupRegion(t)
}

// skipUnlessAzureKMSDefined skips the test if fixtures required for
// Azure KMS tests, the kms section of TEST_AZURESUBSCRIPTION_FILE, are not set.
func skipUnlessAzureKMSDefined(t *testing.T) {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	testAzureKMSRegion(t)
	testAzureKMSVaultName(t)
	testAzureKMSKeys(t)
}

// skipUnlessGCPRCVDefined skips the test if fixtures required for
// GCP RCV tests, the rcv section of TEST_GCPPROJECT_FILE, are not set.
func skipUnlessGCPRCVDefined(t *testing.T) {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	testGCPRCVRegion(t)
}

// skipUnlessGCPArchivalDefined skips the test if fixtures required for
// GCP Archival tests, the archival section of TEST_GCPPROJECT_FILE, are not set.
func skipUnlessGCPArchivalDefined(t *testing.T) {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	testGCPArchivalRegion(t)
}

// skipUnlessGCPKMSDefined skips the test if fixtures required for
// GCP KMS tests, the kms section of TEST_GCPPROJECT_FILE, are not set.
func skipUnlessGCPKMSDefined(t *testing.T) {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	testGCPKMSRegion(t)
	testGCPKMSKeyRing(t)
	testGCPKMSKeys(t)
}

// skipUnlessFeatureEnabled skips the test if the specified feature is not
// enabled.
func skipUnlessFeatureEnabled(t *testing.T, featureFlag core.FeatureFlagName) {
	t.Helper()

	if !featureFlagEnabled(t, featureFlag) {
		t.Skipf("Feature flag %q not enabled", featureFlag)
	}
}

// testVariables returns a copy of base with the variables of each
// override added, replacing variables with the same name. Later overrides
// take precedence.
func testVariables(t *testing.T, base config.Variables, overrides ...config.Variables) config.Variables {
	t.Helper()

	vars := maps.Clone(base)
	for _, override := range overrides {
		maps.Copy(vars, override)
	}
	return vars
}

// testGCPExocomputeRegion returns the Exocompute region from the GCP test
// configuration. The test is skipped if the value is not set.
func testGCPExocomputeRegion(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadGCPTestConfig(t)
	if conf.Exocompute.Region == "" {
		t.Skip("GCP Exocompute fixture not available: exocompute.region not set")
	}

	return conf.Exocompute.Region
}

// testGCPExocomputeSubnetName returns the Exocompute subnet name from the GCP
// test configuration. The test is skipped if the value is not set.
func testGCPExocomputeSubnetName(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadGCPTestConfig(t)
	if conf.Exocompute.SubnetName == "" {
		t.Skip("GCP Exocompute fixture not available: exocompute.subnetName not set")
	}

	return conf.Exocompute.SubnetName
}

// testGCPExocomputeVPCName returns the Exocompute VPC network name from the
// GCP test configuration. The test is skipped if the value is not set.
func testGCPExocomputeVPCName(t *testing.T) string {
	t.Helper()
	skipUnlessAcceptanceTest(t)

	_, conf := loadGCPTestConfig(t)
	if conf.Exocompute.VPCName == "" {
		t.Skip("GCP Exocompute fixture not available: exocompute.vpcNetworkName not set")
	}

	return conf.Exocompute.VPCName
}
