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
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-mux/tf5to6server"
	"github.com/hashicorp/terraform-plugin-mux/tf6muxserver"
)

const (
	rscConfigFileEnv         = "TEST_RSCCONFIG_FILE"
	rscCredentialsEnv        = "RUBRIK_SERVICEACCOUNT_FILE"
	awsAccountFileEnv        = "TEST_AWSACCOUNT_FILE"
	azureSubscriptionFileEnv = "TEST_AZURESUBSCRIPTION_FILE"
	azureCredentialsEnv      = "AZURE_SERVICEPRINCIPAL_LOCATION"
	gcpProjectFileEnv        = "TEST_GCPPROJECT_FILE"
	gcpCredentialsEnv        = "GOOGLE_APPLICATION_CREDENTIALS"
)

var protoV6ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"polaris": newMuxedProviderServer,
	"rubrik":  newMuxedProviderServer,
}

func newMuxedProviderServer() (tfprotov6.ProviderServer, error) {
	ctx := context.Background()

	sdkProviderV6, err := tf5to6server.UpgradeServer(ctx, sdkProvider.GRPCProvider)
	if err != nil {
		return nil, err
	}

	providers := []func() tfprotov6.ProviderServer{
		providerserver.NewProtocol6(&FrameworkProvider{Version: "test"}),
		func() tfprotov6.ProviderServer {
			return sdkProviderV6
		},
	}
	muxServer, err := tf6muxserver.NewMuxServer(ctx, providers...)
	if err != nil {
		return nil, err
	}

	return muxServer.ProviderServer(), nil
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

func TestPossibleValues(t *testing.T) {
	tests := []struct {
		name   string
		values []string
		want   string
	}{
		{
			name:   "Empty",
			values: nil,
			want:   "Possible values are none",
		},
		{
			name:   "One",
			values: []string{"A"},
			want:   "Possible value is `A`",
		},
		{
			name:   "Two",
			values: []string{"A", "B"},
			want:   "Possible values are `A` and `B`",
		},
		{
			name:   "Three",
			values: []string{"A", "B", "C"},
			want:   "Possible values are `A`, `B` and `C`",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := possibleValues(tc.values); got != tc.want {
				t.Errorf("possibleValues(%q) = %q, want %q", tc.values, got, tc.want)
			}
		})
	}
}

// TestPossibleValuesNamedStringType exercises the ~string constraint with a
// defined string type, which is how the helper is used with SDK values such as
// permission group and feature names.
func TestPossibleValuesNamedStringType(t *testing.T) {
	type group string

	got := possibleValues([]group{"A", "B"})
	if want := "Possible values are `A` and `B`"; got != want {
		t.Errorf("possibleValues = %q, want %q", got, want)
	}
}
