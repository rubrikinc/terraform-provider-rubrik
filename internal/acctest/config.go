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

// Package acctest holds the helpers shared by the provider's acceptance tests.
package acctest

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"text/template"

	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
)

// Environment variables holding the paths to the test configuration and
// credentials files.
const (
	RSCConfigFileEnv         = "TEST_RSCCONFIG_FILE"
	RSCCredentialsEnv        = "RUBRIK_SERVICEACCOUNT_FILE"
	AWSAccountFileEnv        = "TEST_AWSACCOUNT_FILE"
	AzureSubscriptionFileEnv = "TEST_AZURESUBSCRIPTION_FILE"
	AzureCredentialsEnv      = "AZURE_SERVICEPRINCIPAL_LOCATION"
	GCPProjectFileEnv        = "TEST_GCPPROJECT_FILE"
	GCPCredentialsEnv        = "GOOGLE_APPLICATION_CREDENTIALS"
)

// FeatureFlagEnabled reports whether an RSC feature flag is enabled for an
// acceptance test.
func FeatureFlagEnabled(t *testing.T, featureFlag core.FeatureFlagName) bool {
	t.Helper()

	c := Client(t)
	flag, err := core.Wrap(c.GQL).FeatureFlag(t.Context(), featureFlag)
	if err != nil {
		t.Fatalf("failed to read feature flag %q: %v", featureFlag, err)
	}
	return flag.Enabled
}

// LoadCredentials returns the content of the file pointed to by the
// credentialsEnv parameter.
func LoadCredentials(credentialsEnv string) (string, error) {
	credentials := os.Getenv(credentialsEnv)
	if credentials == "" {
		return "", fmt.Errorf("%s is empty", credentialsEnv)
	}

	buf, err := os.ReadFile(credentials)
	if err != nil {
		return "", fmt.Errorf("failed to read file pointed to by %s: %v", credentialsEnv, err)
	}

	return string(buf), nil
}

// Config holds the configuration for a test, i.e. the actual values to
// give to a Terraform template.
type Config struct {
	Provider struct {
		Credentials string
	}
	Resource            any
	Timestamp           string
	DiscoveryOnboarding bool
}

// LoadConfig returns a new Config initialized from the file pointed
// to by the environmental variable in resourceFileEnv. Note that it must be
// possible to unmarshal the file to the resource type and that resource must
// be of pointer type.
func LoadConfig(t *testing.T, credentialsEnv, resourceFileEnv string, resource any) Config {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	credentials := os.Getenv(credentialsEnv)
	if credentials == "" {
		t.Fatalf("%s is empty", credentialsEnv)
	}

	buf, err := os.ReadFile(os.Getenv(resourceFileEnv))
	if err != nil {
		t.Fatalf("failed to read file %s: %s", resourceFileEnv, err)
	}

	if err := json.Unmarshal(buf, resource); err != nil {
		t.Fatalf("failed to unmarshal JSON from %s: %s", resourceFileEnv, err)
	}

	config := Config{
		Provider: struct{ Credentials string }{
			Credentials: credentials,
		},
		Resource: resource,
	}

	return config
}

// MakeTerraformConfig returns a Terraform configuration given a test
// configuration and a Terraform template.
func MakeTerraformConfig(config Config, terraformTemplate string) (string, error) {
	tmpl, err := template.New("resource").Parse(terraformTemplate)
	if err != nil {
		return "", err
	}

	out := &strings.Builder{}
	if err := tmpl.Execute(out, config); err != nil {
		return "", err
	}

	return out.String(), nil
}

// AWSAccount holds information about an AWS account used in one or more
// acceptance tests.
type AWSAccount struct {
	Profile          string `json:"profile"`
	AccountID        string `json:"accountId"`
	AccountName      string `json:"accountName"`
	CrossAccountID   string `json:"crossAccountId"`
	CrossAccountName string `json:"crossAccountName"`
	CrossAccountRole string `json:"crossAccountRole"`

	Exocompute struct {
		VPCID   string `json:"vpcId"`
		Subnets []struct {
			ID               string `json:"id"`
			AvailabilityZone string `json:"availabilityZone"`
		} `json:"subnets"`
	} `json:"exocompute"`

	// RCV is optional. Region is the AWS region for RCV archival locations,
	// e.g. us-east-2. RCV must be entitled for the RSC account.
	RCV struct {
		Region string `json:"region"`
	} `json:"rcv"`

	// Archival is optional. Region is the AWS region for cloud native archival
	// locations.
	Archival struct {
		Region string `json:"region"`
	} `json:"archival"`

	// KMS is optional. KeyIDs are the IDs of two pre-existing KMS keys in
	// Region. The keys must use the default key policy.
	KMS struct {
		Region string   `json:"region"`
		KeyIDs []string `json:"keyIds"`
	} `json:"kms"`
}

// LoadAWSConfig loads an AWS test configuration using the default
// environment variables.
func LoadAWSConfig(t *testing.T) (Config, AWSAccount) {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	account := AWSAccount{}
	config := LoadConfig(t, RSCCredentialsEnv, AWSAccountFileEnv, &account)

	// Note that this will update both project and config.
	if account.Profile == "" {
		account.Profile = "default"
	}

	return config, account
}

// KMSKey holds a pre-existing key, and its version, in an Azure key vault
// or a GCP key ring.
type KMSKey struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// AzureSubscription holds information about an Azure subscription used in
// one or more acceptance tests.
type AzureSubscription struct {
	Credentials      string `json:"credentials"`
	SubscriptionID   string `json:"subscriptionId"`
	SubscriptionName string `json:"subscriptionName"`
	TenantID         string `json:"tenantId"`
	TenantDomain     string `json:"tenantDomain"`
	PrincipalID      string `json:"principalId"`
	PrincipalName    string `json:"principalName"`
	PrincipalSecret  string `json:"principalSecret"`

	CloudNativeProtection struct {
		Regions             []string `json:"regions"`
		ResourceGroupName   string   `json:"resourceGroupName"`
		ResourceGroupRegion string   `json:"resourceGroupRegion"`
	} `json:"cloudNativeProtection"`

	Exocompute struct {
		Regions             []string `json:"regions"`
		ResourceGroupName   string   `json:"resourceGroupName"`
		ResourceGroupRegion string   `json:"resourceGroupRegion"`
		SubnetID            string   `json:"subnetId"`
	} `json:"exocompute"`

	// PostgresFlexibleServer is optional. ManagedIdentityName and
	// ManagedIdentityPrincipalID identify a pre-existing user-assigned managed
	// identity in the resource group, located in ManagedIdentityRegion.
	PostgresFlexibleServer struct {
		Regions                    []string `json:"regions"`
		ResourceGroupName          string   `json:"resourceGroupName"`
		ResourceGroupRegion        string   `json:"resourceGroupRegion"`
		ManagedIdentityName        string   `json:"managedIdentityName"`
		ManagedIdentityPrincipalID string   `json:"managedIdentityPrincipalId"`
		ManagedIdentityRegion      string   `json:"managedIdentityRegion"`
	} `json:"postgresFlexibleServer"`

	// RCV is optional. Region is the Azure region for RCV archival locations,
	// e.g. eastus2. RCV must be entitled for the RSC account.
	RCV struct {
		Region string `json:"region"`
	} `json:"rcv"`

	// Archival is optional. Regions are the Azure regions for the Cloud Native
	// Archival feature. ResourceGroupName and ResourceGroupRegion are the
	// resource group for the feature. The section uses the same format as the
	// Go SDK test configuration.
	Archival struct {
		Regions             []string `json:"regions"`
		ResourceGroupName   string   `json:"resourceGroupName"`
		ResourceGroupRegion string   `json:"resourceGroupRegion"`
	} `json:"archival"`

	// KMS is optional. Keys are two pre-existing keys, or two versions of one
	// key, in the pre-existing key vault VaultName in Region. The key vault
	// must use Azure RBAC, and the service principal must be assigned the Key
	// Vault Crypto User role on it.
	KMS struct {
		Region    string   `json:"region"`
		VaultName string   `json:"vaultName"`
		Keys      []KMSKey `json:"keys"`
	} `json:"kms"`

	// ManagementGroup is optional. The configured app must have Contributor
	// and User Access Administrator at the group scope. Use two disposable
	// subscriptions that are eligible for management-group onboarding.
	ManagementGroup struct {
		ID              string   `json:"id"`
		SubscriptionIDs []string `json:"subscriptionIds"`
	} `json:"managementGroup"`

	VMName string `json:"vmName"`
}

// LoadAzureConfig loads an Azure test configuration using the default
// environment variables.
func LoadAzureConfig(t *testing.T) (Config, AzureSubscription) {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	subscription := AzureSubscription{}
	config := LoadConfig(t, RSCCredentialsEnv, AzureSubscriptionFileEnv, &subscription)

	if subscription.Credentials == "" {
		subscription.Credentials = os.Getenv(AzureCredentialsEnv)
	}

	return config, subscription
}

// GCPProject holds information about a GCP project used in one or more
// acceptance tests.
type GCPProject struct {
	Credentials      string `json:"credentials"`
	ProjectID        string `json:"projectId"`
	ProjectName      string `json:"projectName"`
	ProjectNumber    int64  `json:"projectNumber"`
	OrganizationName string `json:"organizationName"`
	Exocompute       struct {
		Region     string `json:"region"`
		SubnetName string `json:"subnetName"`
		VPCName    string `json:"vpcNetworkName"`
	} `json:"exocompute"`

	// Optional for acceptance tests, if omitted the private container registry
	// tests are skipped.
	PCR struct {
		RegistryURL string `json:"registryUrl"`
	} `json:"pcr"`

	// RCV is optional. Region is the GCP region for RCV archival locations,
	// e.g. us-west1. RCV must be entitled for the RSC account.
	RCV struct {
		Region string `json:"region"`
	} `json:"rcv"`

	// Archival is optional. Region is the GCP region for cloud native archival
	// locations.
	Archival struct {
		Region string `json:"region"`
	} `json:"archival"`

	// KMS is optional. Keys are two pre-existing keys, or two versions of one
	// key, in the key ring KeyRing in Region. The key ring must be pre-existing,
	// since key rings can't be deleted in GCP.
	KMS struct {
		Region  string   `json:"region"`
		KeyRing string   `json:"keyRing"`
		Keys    []KMSKey `json:"keys"`
	} `json:"kms"`
}

// LoadGCPConfig loads a GCP test configuration using the default
// environment variables.
func LoadGCPConfig(t *testing.T) (Config, GCPProject) {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	project := GCPProject{}
	config := LoadConfig(t, RSCCredentialsEnv, GCPProjectFileEnv, &project)

	// Note that this will update both project and config.
	if project.Credentials == "" {
		project.Credentials = os.Getenv(GCPCredentialsEnv)
	}

	return config, project
}

// RSCConfig holds RSC configuration information used in one or more
// acceptance tests.
type RSCConfig struct {
	NewUserEmail string `json:"newUserEmail"`

	// Optional for acceptance tests, if omitted the tests are skipped.
	AuthDomainID    string `json:"authDomainId"`
	NewSSOGroupName string `json:"newSsoGroupName"`

	// Name of a pre-existing data center AWS account in the RSC deployment.
	AWSDataCenterAccountName string `json:"awsDataCenterAccountName"`
}

// LoadRSCConfig loads an RSC test configuration using the default
// environment variables.
func LoadRSCConfig(t *testing.T) (Config, RSCConfig) {
	t.Helper()
	SkipUnlessAcceptanceTest(t)

	rsc := RSCConfig{}
	conf := LoadConfig(t, RSCCredentialsEnv, RSCConfigFileEnv, &rsc)

	return conf, rsc
}
