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

package acctest

import (
	"context"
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
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

// AWSAccountID returns the AWS account ID from the AWS test configuration.
func AWSAccountID(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAWSConfig(t)
	return conf.AccountID
}

// AWSAccountName returns the AWS account name from the AWS test
// configuration.
func AWSAccountName(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAWSConfig(t)
	return conf.AccountName
}

// AWSProfile returns the AWS profile from the AWS test configuration.
func AWSProfile(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAWSConfig(t)
	return conf.Profile
}

// AzureCredentials returns the Azure service principal credentials from the
// Azure test configuration.
func AzureCredentials(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAzureConfig(t)
	return conf.Credentials
}

// AzureTenantDomain returns the Azure tenant domain from the Azure test
// configuration.
func AzureTenantDomain(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAzureConfig(t)
	return conf.TenantDomain
}

// AzurePrincipalID returns the Azure service principal app ID from the
// Azure test configuration.
func AzurePrincipalID(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAzureConfig(t)
	return conf.PrincipalID
}

// AzurePrincipalName returns the Azure service principal app name from the
// Azure test configuration.
func AzurePrincipalName(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAzureConfig(t)
	return conf.PrincipalName
}

// AzurePrincipalSecret returns the Azure service principal app secret from
// the Azure test configuration.
func AzurePrincipalSecret(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAzureConfig(t)
	return conf.PrincipalSecret
}

// AzureSubscriptionID returns the Azure subscription ID from the Azure test
// configuration.
func AzureSubscriptionID(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAzureConfig(t)
	return conf.SubscriptionID
}

// AzureTenantID returns the Azure tenant ID from the Azure test
// configuration.
func AzureTenantID(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAzureConfig(t)
	return conf.TenantID
}

// AzureSubscriptionName returns the Azure subscription name from the Azure
// test configuration.
func AzureSubscriptionName(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAzureConfig(t)
	return conf.SubscriptionName
}

// AzureManagementGroup returns the optional management-group fixture.
func AzureManagementGroup(t *testing.T) AzureSubscription {
	t.Helper()
	SkipUnlessAcceptanceTest(t)
	if os.Getenv(AzureSubscriptionFileEnv) == "" {
		t.Skip("Azure management-group fixture not available: TEST_AZURESUBSCRIPTION_FILE is not set")
	}
	_, conf := LoadAzureConfig(t)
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

// AzureResourceGroupName returns the cloud native protection resource group
// name from the Azure test configuration.
func AzureResourceGroupName(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAzureConfig(t)
	return conf.CloudNativeProtection.ResourceGroupName
}

// AzureResourceGroupRegion returns the cloud native protection resource
// group region from the Azure test configuration.
func AzureResourceGroupRegion(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAzureConfig(t)
	return conf.CloudNativeProtection.ResourceGroupRegion
}

// AzureExocomputeRegion returns the first Exocompute region from the Azure
// test configuration. The test is skipped if no region is set.
func AzureExocomputeRegion(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAzureConfig(t)
	if len(conf.Exocompute.Regions) == 0 {
		t.Skip("Azure Exocompute fixture not available: exocompute.regions not set")
	}

	return conf.Exocompute.Regions[0]
}

// AzureExocomputeResourceGroupName returns the Exocompute resource group
// name from the Azure test configuration.
func AzureExocomputeResourceGroupName(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAzureConfig(t)
	return conf.Exocompute.ResourceGroupName
}

// AzureExocomputeResourceGroupRegion returns the Exocompute resource group
// region from the Azure test configuration.
func AzureExocomputeResourceGroupRegion(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAzureConfig(t)
	return conf.Exocompute.ResourceGroupRegion
}

// AzureExocomputeSubnetID returns the Exocompute subnet ID from the Azure
// test configuration. The subnet must be in the first Exocompute region. The
// test is skipped if no subnet is set.
func AzureExocomputeSubnetID(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAzureConfig(t)
	if conf.Exocompute.SubnetID == "" {
		t.Skip("Azure Exocompute fixture not available: exocompute.subnetId not set")
	}

	return conf.Exocompute.SubnetID
}

// GCPCredentials returns the GCP service account credentials from the GCP
// test configuration.
func GCPCredentials(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadGCPConfig(t)
	return conf.Credentials
}

// GCPProjectID returns the GCP project ID from the GCP test configuration.
func GCPProjectID(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadGCPConfig(t)
	return conf.ProjectID
}

// GCPProjectName returns the GCP project name from the GCP test
// configuration.
func GCPProjectName(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadGCPConfig(t)
	return conf.ProjectName
}

// GCPProjectNumber returns the GCP project number from the GCP test
// configuration. The project number is a string in the schema, guarded by a
// numeric validator.
func GCPProjectNumber(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadGCPConfig(t)
	return strconv.FormatInt(conf.ProjectNumber, 10)
}

// GCPOrganizationName returns the GCP organization name from the GCP test
// configuration.
func GCPOrganizationName(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadGCPConfig(t)
	return conf.OrganizationName
}

// UniqueName returns a unique name for a test resource, suffixed with a
// random UUID so repeated or concurrent runs do not collide.
func UniqueName(t *testing.T) string {
	t.Helper()

	id, err := uuid.NewRandom()
	if err != nil {
		t.Fatal(err)
	}

	return fmt.Sprintf("Test Name %s", id)
}

// UniqueTagKey returns a unique custom tag or custom label key, suffixed
// with a random UUID so repeated or concurrent runs do not collide.
func UniqueTagKey(t *testing.T) string {
	t.Helper()

	id, err := uuid.NewRandom()
	if err != nil {
		t.Fatal(err)
	}

	return fmt.Sprintf("terraform-acc-%s", id)
}

// UniqueStorageAccountNamePrefix returns a unique storage account name
// prefix which can be used by both region specific archival locations and
// source region archival locations.
func UniqueStorageAccountNamePrefix(t *testing.T) string {
	t.Helper()

	return "tfacc" + strings.ReplaceAll(uuid.NewString(), "-", "")[:11]
}

// Client returns an RSC client for testing outside the Terraform provider.
// E.g. checking if resources have been destroyed in a check destroy function.
func Client(t *testing.T) *polaris.Client {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	c, err := shared.NewClient(context.Background(), Credentials(t), polaris.CacheParams{})
	if err != nil {
		t.Fatalf("failed to create test client: %s", err)
	}

	pc, err := c.Polaris()
	if err != nil {
		t.Fatalf("failed to create test client: %s", err)
	}

	return pc
}

// Credentials returns the RSC credentials from the environment.
//
// Note, this function returns the actual credentials and not just the path to
// the credentials file.
func Credentials(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	credentials, err := LoadCredentials(RSCCredentialsEnv)
	if err != nil {
		t.Fatal(err)
	}

	return credentials
}

// UserEmail returns the new user email from the RSC test configuration.
func UserEmail(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadRSCConfig(t)
	return conf.NewUserEmail
}

// SSOGroupName returns the new SSO group name from the RSC test
// configuration. Used by tests that exercise the SSO group resource lifecycle.
// The test is skipped if the value is not set in the RSC test configuration.
func SSOGroupName(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadRSCConfig(t)
	if conf.NewSSOGroupName == "" {
		t.Skip("SSO group fixture not available: newSsoGroupName not set")
	}

	return conf.NewSSOGroupName
}

// AuthDomainID returns the RSC-side auth domain ID from the RSC test
// configuration. The test is skipped if the value is not set.
func AuthDomainID(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadRSCConfig(t)
	if conf.AuthDomainID == "" {
		t.Skip("SSO group fixture not available: authDomainId not set")
	}

	return conf.AuthDomainID
}

// AWSRCVRegion returns the RCV region from the AWS test configuration. The
// test is skipped if the value is not set.
func AWSRCVRegion(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAWSConfig(t)
	if conf.RCV.Region == "" {
		t.Skip("AWS RCV fixture not available: rcv.region not set")
	}

	return conf.RCV.Region
}

// AWSArchivalRegion returns the archival region from the AWS test
// configuration. The test is skipped if the value is not set.
func AWSArchivalRegion(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAWSConfig(t)
	if conf.Archival.Region == "" {
		t.Skip("AWS archival fixture not available: archival.region not set")
	}

	return conf.Archival.Region
}

// AWSKMSRegion returns the KMS region from the AWS test configuration. The
// test is skipped if the value is not set.
func AWSKMSRegion(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAWSConfig(t)
	if conf.KMS.Region == "" {
		t.Skip("AWS KMS fixture not available: kms.region not set")
	}

	return conf.KMS.Region
}

// AWSKMSKeyIDs returns the KMS key IDs from the AWS test configuration.
// The test is skipped if fewer than two keys are set.
func AWSKMSKeyIDs(t *testing.T) []string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAWSConfig(t)
	if len(conf.KMS.KeyIDs) < 2 {
		t.Skip("AWS KMS fixture not available: kms.keyIds must hold two keys")
	}

	return conf.KMS.KeyIDs
}

// AWSCloudApplicationTargetAccountID returns the ID of the AWS account
// used as the target of cloud applications, from the crossAccountId field of
// the AWS test configuration. The test is skipped if the value is not set.
func AWSCloudApplicationTargetAccountID(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAWSConfig(t)
	if conf.CrossAccountID == "" {
		t.Skip("AWS cloud application target fixture not available: crossAccountId not set")
	}

	return conf.CrossAccountID
}

// AWSCloudApplicationTargetAccountName returns the name of the AWS account
// used as the target of cloud applications, from the crossAccountName field of
// the AWS test configuration. The test is skipped if the value is not set.
func AWSCloudApplicationTargetAccountName(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAWSConfig(t)
	if conf.CrossAccountName == "" {
		t.Skip("AWS cloud application target fixture not available: crossAccountName not set")
	}

	return conf.CrossAccountName
}

// AWSCloudApplicationTargetRole returns the ARN of the IAM role assumed to
// manage the AWS account used as the target of cloud applications, from the
// crossAccountRole field of the AWS test configuration. The test is skipped if
// the value is not set.
func AWSCloudApplicationTargetRole(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAWSConfig(t)
	if conf.CrossAccountRole == "" {
		t.Skip("AWS cloud application target fixture not available: crossAccountRole not set")
	}

	return conf.CrossAccountRole
}

// AzureRCVRegion returns the RCV region from the Azure test configuration.
// The test is skipped if the value is not set.
func AzureRCVRegion(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAzureConfig(t)
	if conf.RCV.Region == "" {
		t.Skip("Azure RCV fixture not available: rcv.region not set")
	}

	return conf.RCV.Region
}

// AzureArchivalRegion returns the first archival region from the Azure test
// configuration. The test is skipped if no region is set.
func AzureArchivalRegion(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAzureConfig(t)
	if len(conf.Archival.Regions) == 0 {
		t.Skip("Azure archival fixture not available: archival.regions not set")
	}

	return conf.Archival.Regions[0]
}

// AzureArchivalResourceGroupName returns the archival resource group name
// from the Azure test configuration. The test is skipped if the value is not
// set.
func AzureArchivalResourceGroupName(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAzureConfig(t)
	if conf.Archival.ResourceGroupName == "" {
		t.Skip("Azure archival fixture not available: archival.resourceGroupName not set")
	}

	return conf.Archival.ResourceGroupName
}

// AzureArchivalResourceGroupRegion returns the archival resource group
// region from the Azure test configuration. The test is skipped if the value
// is not set.
func AzureArchivalResourceGroupRegion(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAzureConfig(t)
	if conf.Archival.ResourceGroupRegion == "" {
		t.Skip("Azure archival fixture not available: archival.resourceGroupRegion not set")
	}

	return conf.Archival.ResourceGroupRegion
}

// AzureKMSRegion returns the KMS region from the Azure test configuration.
// The test is skipped if the value is not set.
func AzureKMSRegion(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAzureConfig(t)
	if conf.KMS.Region == "" {
		t.Skip("Azure KMS fixture not available: kms.region not set")
	}

	return conf.KMS.Region
}

// AzureKMSVaultName returns the key vault name from the Azure test
// configuration. The test is skipped if the value is not set.
func AzureKMSVaultName(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAzureConfig(t)
	if conf.KMS.VaultName == "" {
		t.Skip("Azure KMS fixture not available: kms.vaultName not set")
	}

	return conf.KMS.VaultName
}

// AzureKMSKeys returns the key vault keys from the Azure test
// configuration. The test is skipped if fewer than two keys are set.
func AzureKMSKeys(t *testing.T) []KMSKey {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadAzureConfig(t)
	if len(conf.KMS.Keys) < 2 {
		t.Skip("Azure KMS fixture not available: kms.keys must hold two keys")
	}

	return conf.KMS.Keys
}

// GCPRCVRegion returns the RCV region from the GCP test configuration. The
// test is skipped if the value is not set.
func GCPRCVRegion(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadGCPConfig(t)
	if conf.RCV.Region == "" {
		t.Skip("GCP RCV fixture not available: rcv.region not set")
	}

	return conf.RCV.Region
}

// GCPArchivalRegion returns the archival region from the GCP test
// configuration. The test is skipped if the value is not set.
func GCPArchivalRegion(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadGCPConfig(t)
	if conf.Archival.Region == "" {
		t.Skip("GCP archival fixture not available: archival.region not set")
	}

	return conf.Archival.Region
}

// GCPKMSRegion returns the KMS region from the GCP test configuration. The
// test is skipped if the value is not set.
func GCPKMSRegion(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadGCPConfig(t)
	if conf.KMS.Region == "" {
		t.Skip("GCP KMS fixture not available: kms.region not set")
	}

	return conf.KMS.Region
}

// GCPKMSKeyRing returns the key ring from the GCP test configuration. The
// test is skipped if the value is not set.
func GCPKMSKeyRing(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadGCPConfig(t)
	if conf.KMS.KeyRing == "" {
		t.Skip("GCP KMS fixture not available: kms.keyRing not set")
	}

	return conf.KMS.KeyRing
}

// GCPKMSKeys returns the Cloud KMS keys from the GCP test configuration.
// The test is skipped if fewer than two keys are set.
func GCPKMSKeys(t *testing.T) []KMSKey {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadGCPConfig(t)
	if len(conf.KMS.Keys) < 2 {
		t.Skip("GCP KMS fixture not available: kms.keys must hold two keys")
	}

	return conf.KMS.Keys
}

// CreateRole creates a custom role via the SDK and registers a cleanup
// function to delete it. The role will have the VIEW_CLUSTER and
// VIEW_CLUSTER_REFERENCE permissions on the CLUSTER_ROOT. Returns the role ID.
func CreateRole(t *testing.T, name string) uuid.UUID {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	polarisClient := Client(t)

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

// CreateRoleWithUniqueName creates a custom role with a unqiue name via
// the SDK and registers a cleanup function to delete it. The role will have
// the VIEW_CLUSTER and VIEW_CLUSTER_REFERENCE permissions on the CLUSTER_ROOT.
// Returns the role ID.
func CreateRoleWithUniqueName(t *testing.T) uuid.UUID {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	id, err := uuid.NewRandom()
	if err != nil {
		t.Fatal(err)
	}

	return CreateRole(t, fmt.Sprintf("Test Role %s", id.String()))
}

// CreateUser creates a user with the specified email and role via the SDK.
// Registers a cleanup function to delete the user. Returns the user ID.
func CreateUser(t *testing.T, email string, roleID uuid.UUID) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	polarisClient := Client(t)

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

// CustomTagsImportID returns the import ID of a custom tags resource scoped to
// a cloud account, which is the cloud account ID.
func CustomTagsImportID(resourceName string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("resource not found: %s", resourceName)
		}

		return rs.Primary.Attributes[shared.KeyCloudAccountID], nil
	}
}

// SkipUnlessAcceptanceTest skips the test if the TF_ACC environment variable is
// not set.
func SkipUnlessAcceptanceTest(t *testing.T) {
	t.Helper()

	if os.Getenv("TF_ACC") == "" {
		t.Skip("Acceptance tests skipped unless env 'TF_ACC' set")
	}
}

// SkipUnlessSSOGroupDefined skips the test if fixtures required for SSO group
// tests are not set.
func SkipUnlessSSOGroupDefined(t *testing.T) {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	AuthDomainID(t)
	SSOGroupName(t)
}

// SkipUnlessAWSRCVDefined skips the test if fixtures required for
// AWS RCV tests, the rcv section of TEST_AWSACCOUNT_FILE, are not set.
func SkipUnlessAWSRCVDefined(t *testing.T) {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	AWSRCVRegion(t)
}

// SkipUnlessAWSArchivalDefined skips the test if fixtures required for
// AWS Archival tests, the archival section of TEST_AWSACCOUNT_FILE, are not set.
func SkipUnlessAWSArchivalDefined(t *testing.T) {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	AWSArchivalRegion(t)
}

// SkipUnlessAWSKMSDefined skips the test if fixtures required for
// AWS KMS tests, the kms section of TEST_AWSACCOUNT_FILE, are not set.
func SkipUnlessAWSKMSDefined(t *testing.T) {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	AWSKMSRegion(t)
	AWSKMSKeyIDs(t)
}

// SkipUnlessAzureRCVDefined skips the test if fixtures required for
// Azure RCV tests, the rcv section of TEST_AZURESUBSCRIPTION_FILE, are not set.
func SkipUnlessAzureRCVDefined(t *testing.T) {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	AzureRCVRegion(t)
}

// SkipUnlessAzureArchivalDefined skips the test if fixtures required for
// Azure Archival tests, the archival section of TEST_AZURESUBSCRIPTION_FILE, are not set.
func SkipUnlessAzureArchivalDefined(t *testing.T) {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	AzureArchivalRegion(t)
	AzureArchivalResourceGroupName(t)
	AzureArchivalResourceGroupRegion(t)
}

// SkipUnlessAzureKMSDefined skips the test if fixtures required for
// Azure KMS tests, the kms section of TEST_AZURESUBSCRIPTION_FILE, are not set.
func SkipUnlessAzureKMSDefined(t *testing.T) {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	AzureKMSRegion(t)
	AzureKMSVaultName(t)
	AzureKMSKeys(t)
}

// SkipUnlessGCPRCVDefined skips the test if fixtures required for
// GCP RCV tests, the rcv section of TEST_GCPPROJECT_FILE, are not set.
func SkipUnlessGCPRCVDefined(t *testing.T) {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	GCPRCVRegion(t)
}

// SkipUnlessGCPArchivalDefined skips the test if fixtures required for
// GCP Archival tests, the archival section of TEST_GCPPROJECT_FILE, are not set.
func SkipUnlessGCPArchivalDefined(t *testing.T) {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	GCPArchivalRegion(t)
}

// SkipUnlessGCPKMSDefined skips the test if fixtures required for
// GCP KMS tests, the kms section of TEST_GCPPROJECT_FILE, are not set.
func SkipUnlessGCPKMSDefined(t *testing.T) {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	GCPKMSRegion(t)
	GCPKMSKeyRing(t)
	GCPKMSKeys(t)
}

// SkipUnlessFeatureEnabled skips the test if the specified feature is not
// enabled.
func SkipUnlessFeatureEnabled(t *testing.T, featureFlag core.FeatureFlagName) {
	t.Helper()

	if !FeatureFlagEnabled(t, featureFlag) {
		t.Skipf("Feature flag %q not enabled", featureFlag)
	}
}

// Variables returns a copy of base with the variables of each
// override added, replacing variables with the same name. Later overrides
// take precedence.
func Variables(t *testing.T, base config.Variables, overrides ...config.Variables) config.Variables {
	t.Helper()

	vars := maps.Clone(base)
	for _, override := range overrides {
		maps.Copy(vars, override)
	}
	return vars
}

// GCPExocomputeRegion returns the Exocompute region from the GCP test
// configuration. The test is skipped if the value is not set.
func GCPExocomputeRegion(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadGCPConfig(t)
	if conf.Exocompute.Region == "" {
		t.Skip("GCP Exocompute fixture not available: exocompute.region not set")
	}

	return conf.Exocompute.Region
}

// GCPExocomputeSubnetName returns the Exocompute subnet name from the GCP
// test configuration. The test is skipped if the value is not set.
func GCPExocomputeSubnetName(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadGCPConfig(t)
	if conf.Exocompute.SubnetName == "" {
		t.Skip("GCP Exocompute fixture not available: exocompute.subnetName not set")
	}

	return conf.Exocompute.SubnetName
}

// GCPExocomputeVPCName returns the Exocompute VPC network name from the
// GCP test configuration. The test is skipped if the value is not set.
func GCPExocomputeVPCName(t *testing.T) string {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	_, conf := LoadGCPConfig(t)
	if conf.Exocompute.VPCName == "" {
		t.Skip("GCP Exocompute fixture not available: exocompute.vpcNetworkName not set")
	}

	return conf.Exocompute.VPCName
}
