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
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/access"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/archival"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/aws"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/azure"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/cloudapp"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/cluster"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/dspm"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/exocompute"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/gcp"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql"
	gqlarchival "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/archival"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
	gqltags "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/tags"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/kms"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/pcr"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/sla"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/tags"
)

// awsAccountCheckDestroy verifies that all aws_account resources have been
// deleted.
func awsAccountCheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	polarisClient := testClient(t)

	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "polaris_aws_account" && rs.Type != "rubrik_aws_account" {
				continue
			}

			id, err := uuid.Parse(rs.Primary.ID)
			if err != nil {
				return err
			}

			_, err = aws.Wrap(polarisClient).AccountByID(t.Context(), id)
			if err == nil {
				return fmt.Errorf("aws account %s still exists", id)
			}
			if !errors.Is(err, graphql.ErrNotFound) {
				return err
			}
		}

		return nil
	}
}

// awsCnpAccountCheckDestroy verifies that all aws_cnp_account resources have
// been deleted.
func awsCnpAccountCheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	polarisClient := testClient(t)

	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "polaris_aws_cnp_account" && rs.Type != "rubrik_aws_cnp_account" {
				continue
			}

			id, err := uuid.Parse(rs.Primary.ID)
			if err != nil {
				return err
			}

			_, err = aws.Wrap(polarisClient).AccountByID(t.Context(), id)
			if err == nil {
				return fmt.Errorf("aws_cnp_account %s still exists", id)
			}
			if !errors.Is(err, graphql.ErrNotFound) {
				return err
			}
		}

		return nil
	}
}

// awsCloudClusterCheckDestroy verifies that all aws_cloud_cluster resources
// have been deleted.
func awsCloudClusterCheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	polarisClient := testClient(t)

	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "polaris_aws_cloud_cluster" && rs.Type != "rubrik_aws_cloud_cluster" {
				continue
			}

			id, err := uuid.Parse(rs.Primary.ID)
			if err != nil {
				return err
			}

			// RSC removes a cloud cluster asynchronously. The cluster keeps
			// being returned, with the removal state WAITING_FOR_DATA_DELETION,
			// until RSC has deleted the data of the cluster, which can take
			// hours, so a cluster which still exists after the destroy is not a
			// failure. The SDK doesn't expose the removal state, which means a
			// cluster being removed can't be told from a running one. The
			// destroy itself is verified by the test framework, which fails the
			// test if it returns an error.
			if _, err := cluster.Wrap(polarisClient).Cluster(t.Context(), id); err != nil && !errors.Is(err, graphql.ErrNotFound) {
				return err
			}
		}

		return nil
	}
}

// awsCloudApplicationCheckDestroy verifies that all
// aws_cloud_application resources have been deleted.
func awsCloudApplicationCheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	polarisClient := testClient(t)

	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "polaris_aws_cloud_application" && rs.Type != "rubrik_aws_cloud_application" {
				continue
			}

			id, err := uuid.Parse(rs.Primary.ID)
			if err != nil {
				return err
			}

			// RSC deletes an application by archiving it, which ApplicationByID
			// reports as not found.
			_, err = cloudapp.Wrap(polarisClient).ApplicationByID(t.Context(), id)
			if err == nil {
				return fmt.Errorf("aws_cloud_application %s still exists", id)
			}
			if !errors.Is(err, graphql.ErrNotFound) {
				return err
			}
		}

		return nil
	}
}

// awsCnpAccountAttachmentsCheckDestroy verifies that all
// aws_cnp_account_attachments resources have been deleted. Since attachments
// share their lifecycle with the parent aws_cnp_account, the parent account
// being gone implies the attachments are gone too.
func awsCnpAccountAttachmentsCheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	polarisClient := testClient(t)

	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "polaris_aws_cnp_account_attachments" && rs.Type != "rubrik_aws_cnp_account_attachments" {
				continue
			}

			id, err := uuid.Parse(rs.Primary.ID)
			if err != nil {
				return err
			}

			_, err = aws.Wrap(polarisClient).AccountByID(t.Context(), id)
			if err == nil {
				return fmt.Errorf("aws_cnp_account_attachments %s still exists", id)
			}
			if !errors.Is(err, graphql.ErrNotFound) {
				return err
			}
		}

		return nil
	}
}

// awsRCVArchivalLocationCheckDestroy verifies that all aws_rcv_archival_location
// resources have been deleted.
func awsRCVArchivalLocationCheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	polarisClient := testClient(t)

	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "polaris_aws_rcv_archival_location" && rs.Type != "rubrik_aws_rcv_archival_location" {
				continue
			}

			id, err := uuid.Parse(rs.Primary.ID)
			if err != nil {
				return err
			}

			_, err = archival.Wrap(polarisClient).RCVAWSTargetMappingByID(t.Context(), id)
			if err == nil {
				return fmt.Errorf("aws_rcv_archival_location %s still exists", id)
			}
			if !errors.Is(err, graphql.ErrNotFound) {
				return err
			}
		}

		return nil
	}
}

// azureCloudClusterCheckDestroy verifies that all azure_cloud_cluster resources
// have been deleted.
func azureCloudClusterCheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	polarisClient := testClient(t)

	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "polaris_azure_cloud_cluster" && rs.Type != "rubrik_azure_cloud_cluster" {
				continue
			}

			id, err := uuid.Parse(rs.Primary.ID)
			if err != nil {
				return err
			}

			// RSC removes a cloud cluster asynchronously. The cluster keeps
			// being returned, with the removal state WAITING_FOR_DATA_DELETION,
			// until RSC has deleted the data of the cluster, which can take
			// hours, so a cluster which still exists after the destroy is not a
			// failure. The SDK doesn't expose the removal state, which means a
			// cluster being removed can't be told from a running one. The
			// destroy itself is verified by the test framework, which fails the
			// test if it returns an error.
			if _, err := cluster.Wrap(polarisClient).Cluster(t.Context(), id); err != nil && !errors.Is(err, graphql.ErrNotFound) {
				return err
			}
		}

		return nil
	}
}

// azureRCVArchivalLocationCheckDestroy verifies that all
// azure_rcv_archival_location resources have been deleted.
func azureRCVArchivalLocationCheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	polarisClient := testClient(t)

	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "polaris_azure_rcv_archival_location" && rs.Type != "rubrik_azure_rcv_archival_location" {
				continue
			}

			id, err := uuid.Parse(rs.Primary.ID)
			if err != nil {
				return err
			}

			_, err = archival.Wrap(polarisClient).RCVAzureTargetMappingByID(t.Context(), id)
			if err == nil {
				return fmt.Errorf("azure_rcv_archival_location %s still exists", id)
			}
			if !errors.Is(err, graphql.ErrNotFound) {
				return err
			}
		}

		return nil
	}
}

// gcpRCVArchivalLocationCheckDestroy verifies that all gcp_rcv_archival_location
// resources have been deleted.
func gcpRCVArchivalLocationCheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	polarisClient := testClient(t)

	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "polaris_gcp_rcv_archival_location" && rs.Type != "rubrik_gcp_rcv_archival_location" {
				continue
			}

			id, err := uuid.Parse(rs.Primary.ID)
			if err != nil {
				return err
			}

			_, err = archival.Wrap(polarisClient).RCVGCPTargetMappingByID(t.Context(), id)
			if err == nil {
				return fmt.Errorf("gcp_rcv_archival_location %s still exists", id)
			}
			if !errors.Is(err, graphql.ErrNotFound) {
				return err
			}
		}

		return nil
	}
}

// awsArchivalLocationCheckDestroy verifies that all aws_archival_location
// resources have been deleted.
func awsArchivalLocationCheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	polarisClient := testClient(t)

	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "polaris_aws_archival_location" && rs.Type != "rubrik_aws_archival_location" {
				continue
			}

			id, err := uuid.Parse(rs.Primary.ID)
			if err != nil {
				return err
			}

			_, err = archival.Wrap(polarisClient).AWSTargetMappingByID(t.Context(), id)
			if err == nil {
				return fmt.Errorf("aws_archival_location %s still exists", id)
			}
			if !errors.Is(err, graphql.ErrNotFound) {
				return err
			}
		}

		return nil
	}
}

// azureArchivalLocationCheckDestroy verifies that all azure_archival_location
// resources have been deleted.
func azureArchivalLocationCheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	polarisClient := testClient(t)

	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "polaris_azure_archival_location" && rs.Type != "rubrik_azure_archival_location" {
				continue
			}

			id, err := uuid.Parse(rs.Primary.ID)
			if err != nil {
				return err
			}

			_, err = archival.Wrap(polarisClient).AzureTargetMappingByID(t.Context(), id)
			if err == nil {
				return fmt.Errorf("azure_archival_location %s still exists", id)
			}
			if !errors.Is(err, graphql.ErrNotFound) {
				return err
			}
		}

		return nil
	}
}

// gcpArchivalLocationCheckDestroy verifies that all gcp_archival_location
// resources have been deleted.
func gcpArchivalLocationCheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	polarisClient := testClient(t)

	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "polaris_gcp_archival_location" && rs.Type != "rubrik_gcp_archival_location" {
				continue
			}

			id, err := uuid.Parse(rs.Primary.ID)
			if err != nil {
				return err
			}

			_, err = archival.Wrap(polarisClient).GCPTargetMappingByID(t.Context(), id)
			if err == nil {
				return fmt.Errorf("gcp_archival_location %s still exists", id)
			}
			if !errors.Is(err, graphql.ErrNotFound) {
				return err
			}
		}

		return nil
	}
}

// awsKeyManagerCheckDestroy verifies that all aws_key_manager resources
// have been deleted.
func awsKeyManagerCheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	polarisClient := testClient(t)

	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "polaris_aws_key_manager" && rs.Type != "rubrik_aws_key_manager" {
				continue
			}

			id, err := uuid.Parse(rs.Primary.ID)
			if err != nil {
				return err
			}

			_, err = kms.Wrap(polarisClient).AWSKeyManagerByID(t.Context(), id)
			if err == nil {
				return fmt.Errorf("aws_key_manager %s still exists", id)
			}
			if !errors.Is(err, graphql.ErrNotFound) {
				return err
			}
		}

		return nil
	}
}

// azureKeyManagerCheckDestroy verifies that all azure_key_manager
// resources have been deleted.
func azureKeyManagerCheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	polarisClient := testClient(t)

	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "polaris_azure_key_manager" && rs.Type != "rubrik_azure_key_manager" {
				continue
			}

			id, err := uuid.Parse(rs.Primary.ID)
			if err != nil {
				return err
			}

			_, err = kms.Wrap(polarisClient).AzureKeyManagerByID(t.Context(), id)
			if err == nil {
				return fmt.Errorf("azure_key_manager %s still exists", id)
			}
			if !errors.Is(err, graphql.ErrNotFound) {
				return err
			}
		}

		return nil
	}
}

// gcpKeyManagerCheckDestroy verifies that all gcp_key_manager resources
// have been deleted.
func gcpKeyManagerCheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	polarisClient := testClient(t)

	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "polaris_gcp_key_manager" && rs.Type != "rubrik_gcp_key_manager" {
				continue
			}

			id, err := uuid.Parse(rs.Primary.ID)
			if err != nil {
				return err
			}

			_, err = kms.Wrap(polarisClient).GCPKeyManagerByID(t.Context(), id)
			if err == nil {
				return fmt.Errorf("gcp_key_manager %s still exists", id)
			}
			if !errors.Is(err, graphql.ErrNotFound) {
				return err
			}
		}

		return nil
	}
}

// gcpProjectCheckDestroy verifies that the GCP projects managed by each
// gcp_project resource have been removed from RSC.
func gcpProjectCheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	polarisClient := testClient(t)

	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "polaris_gcp_project" && rs.Type != "rubrik_gcp_project" {
				continue
			}

			id, err := uuid.Parse(rs.Primary.ID)
			if err != nil {
				return err
			}

			_, err = gcp.Wrap(polarisClient).ProjectByID(t.Context(), id)
			if err == nil {
				return fmt.Errorf("gcp_project %s still exists", id)
			}
			if !errors.Is(err, graphql.ErrNotFound) {
				return err
			}
		}

		return nil
	}
}

// gcpPrivateContainerRegistryCheckDestroy verifies that all
// gcp_private_container_registry resources have been deleted. RSC returns an
// empty registry URL, and no error, when there is no registry registered for the
// cloud account.
func gcpPrivateContainerRegistryCheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	polarisClient := testClient(t)

	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "polaris_gcp_private_container_registry" && rs.Type != "rubrik_gcp_private_container_registry" {
				continue
			}

			id, err := uuid.Parse(rs.Primary.ID)
			if err != nil {
				return err
			}

			registry, err := pcr.Wrap(polarisClient).GCPRegistry(t.Context(), id)
			if err != nil {
				return err
			}
			if registry.PCRDetails.RegistryURL != "" {
				return fmt.Errorf("gcp_private_container_registry %s still exists", id)
			}
		}

		return nil
	}
}

// azureExocomputeCheckDestroy verifies that all azure_exocompute resources have
// been deleted. An application configuration is checked through its cloud
// account mapping.
func azureExocomputeCheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	polarisClient := testClient(t)

	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "polaris_azure_exocompute" && rs.Type != "rubrik_azure_exocompute" {
				continue
			}

			if appID, ok := strings.CutPrefix(rs.Primary.ID, "app-"); ok {
				id, err := uuid.Parse(appID)
				if err != nil {
					return err
				}

				_, err = exocompute.Wrap(polarisClient).AzureHostCloudAccount(t.Context(), id)
				if err == nil {
					return fmt.Errorf("azure_exocompute application configuration %s still exists", id)
				}
				if !errors.Is(err, graphql.ErrNotFound) {
					return err
				}
				continue
			}

			id, err := uuid.Parse(rs.Primary.ID)
			if err != nil {
				return err
			}

			_, err = exocompute.Wrap(polarisClient).AzureConfigurationByID(t.Context(), id)
			if err == nil {
				return fmt.Errorf("azure_exocompute %s still exists", id)
			}
			if !errors.Is(err, graphql.ErrNotFound) {
				return err
			}
		}

		return nil
	}
}

// azurePrivateContainerRegistryCheckDestroy verifies that all
// azure_private_container_registry resources have been deleted. RSC returns an
// empty registry URL, and no error, when there is no registry registered for
// the cloud account.
func azurePrivateContainerRegistryCheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	polarisClient := testClient(t)

	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "polaris_azure_private_container_registry" &&
				rs.Type != "rubrik_azure_private_container_registry" {
				continue
			}

			id, err := uuid.Parse(rs.Primary.ID)
			if err != nil {
				return err
			}

			registry, err := pcr.Wrap(polarisClient).AzureRegistry(t.Context(), id)
			if err != nil {
				return err
			}
			if registry.PCRDetails.RegistryURL != "" {
				return fmt.Errorf("azure_private_container_registry %s still exists", id)
			}
		}

		return nil
	}
}

// azureManagementGroupCheckDestroy verifies that the test group has no managed
// Azure subscription features left in RSC.
func azureManagementGroupCheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	api := azure.Wrap(testClient(t))
	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			switch rs.Type {
			case keyRubrik + "_" + keyAzureManagementGroup, keyPolaris + "_" + keyAzureManagementGroup:
			default:
				continue
			}
			tenant, group, ok := strings.Cut(rs.Primary.ID, "/")
			if !ok {
				return fmt.Errorf("invalid management group ID %q", rs.Primary.ID)
			}
			_, err := readAzureManagementGroup(t.Context(), api, tenant, group)
			if err == nil {
				return fmt.Errorf("management group %s still has subscriptions in RSC", rs.Primary.ID)
			}
			if !errors.Is(err, graphql.ErrNotFound) {
				return err
			}
		}
		return nil
	}
}

// azureSubscriptionCheckDestroy verifies that all azure_subscription resources
// have been deleted.
func azureSubscriptionCheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	polarisClient := testClient(t)

	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "polaris_azure_subscription" && rs.Type != "rubrik_azure_subscription" {
				continue
			}

			id, err := uuid.Parse(rs.Primary.ID)
			if err != nil {
				return err
			}

			_, err = azure.Wrap(polarisClient).SubscriptionByID(t.Context(), id)
			if err == nil {
				return fmt.Errorf("azure subscription %s still exists", id)
			}
			if !errors.Is(err, graphql.ErrNotFound) {
				return err
			}
		}

		return nil
	}
}

// dataCenterArchivalLocationAmazonS3CheckDestroy verifies that all test S3
// archival locations have reached deletion or are no longer listed.
func dataCenterArchivalLocationAmazonS3CheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	api := archival.Wrap(testClient(t))

	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "rubrik_data_center_archival_location_amazon_s3" && rs.Type != "polaris_data_center_archival_location_amazon_s3" {
				continue
			}
			id, err := uuid.Parse(rs.Primary.ID)
			if err != nil {
				return err
			}
			target, err := api.AWSTargetByID(t.Context(), id)
			if errors.Is(err, graphql.ErrNotFound) {
				continue
			}
			if err != nil {
				return err
			}
			if target.Status != gqlarchival.TargetDeleted {
				return fmt.Errorf("data center S3 archival location %s still exists with status %q", id, target.Status)
			}
		}
		return nil
	}
}

// dataCenterAzureSubscriptionCheckDestroy verifies that all
// data_center_azure_subscription resources have been deleted.
func dataCenterAzureSubscriptionCheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	polarisClient := testClient(t)

	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "polaris_data_center_azure_subscription" && rs.Type != "rubrik_data_center_azure_subscription" {
				continue
			}

			id, err := uuid.Parse(rs.Primary.ID)
			if err != nil {
				return err
			}

			_, err = archival.Wrap(polarisClient).AzureCloudAccountByID(t.Context(), id)
			if err == nil {
				return fmt.Errorf("data center azure subscription %s still exists", id)
			}
			if !errors.Is(err, graphql.ErrNotFound) {
				return err
			}
		}

		return nil
	}
}

// customRoleCheckDestroy verifies that all custom_role resources have been
// deleted.
func customRoleCheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	polarisClient := testClient(t)

	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "polaris_custom_role" && rs.Type != "rubrik_custom_role" {
				continue
			}

			id, err := uuid.Parse(rs.Primary.ID)
			if err != nil {
				return err
			}

			_, err = access.Wrap(polarisClient).RoleByID(t.Context(), id)
			if err == nil {
				return fmt.Errorf("custom role %s still exists", id)
			}
			if !errors.Is(err, graphql.ErrNotFound) {
				return err
			}
		}

		return nil
	}
}

// customTagsCheckDestroy verifies that the custom tags and the excluded tags
// managed by all custom tags resources of the specified cloud vendor have been
// removed from RSC.
//
// Note, only the custom tags and excluded tags managed by the resources are
// checked. The custom tags of a scope is RSC state shared with other resources
// and other users, so the scope's set of custom tags is not expected to be
// empty.
//
// Each resource is checked against the scope it is managing, read from the
// cloud account ID in the resource state.
func customTagsCheckDestroy(t *testing.T, vendor core.CloudVendor) func(*terraform.State) error {
	t.Helper()
	polarisClient := testClient(t)

	conf := newCustomTagsConfig(vendor)
	return func(s *terraform.State) error {
		cache := make(map[string]gqltags.CustomerTags)

		for _, rs := range s.RootModule().Resources {
			if !slices.Contains([]string{keyRubrik + "_" + conf.typeName, keyPolaris + "_" + conf.typeName}, rs.Type) {
				continue
			}

			cloudAccountID := rs.Primary.Attributes[keyCloudAccountID]
			customerTags, ok := cache[cloudAccountID]
			if !ok {
				var err error
				customerTags, err = tags.Wrap(polarisClient).CustomerTagsByFilter(t.Context(), gqltags.CustomerTagsFilter{
					CloudVendor:    vendor,
					CloudAccountID: cloudAccountID,
				})
				if err != nil {
					return err
				}
				cache[cloudAccountID] = customerTags
			}

			for attr, value := range rs.Primary.Attributes {
				if tagKey, ok := strings.CutPrefix(attr, conf.customTagsKey+"."); ok && tagKey != "%" {
					if slices.ContainsFunc(customerTags.Tags, func(tag core.Tag) bool {
						return tag.Key == tagKey
					}) {
						return fmt.Errorf("custom tag %q still exists", tagKey)
					}
				}

				// Excluded tags are stored as a set, where the attribute name
				// is an index and the attribute value is the excluded tag.
				if index, ok := strings.CutPrefix(attr, conf.excludedTagsKey+"."); ok && index != "#" {
					if slices.Contains(customerTags.ExcludedTags, value) {
						return fmt.Errorf("excluded tag %q still exists", value)
					}
				}
			}
		}

		return nil
	}
}

// roleAssignmentCheckDestroy verifies that the specific roles managed by each
// role_assignment resource have been unassigned. Roles outside the resource's
// management are ignored. Users or SSO groups not found are ignored.
func roleAssignmentCheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	polarisClient := testClient(t)

	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "polaris_role_assignment" && rs.Type != "rubrik_role_assignment" {
				continue
			}

			// Collect the managed role IDs from the state.
			managedRoleIDs := make(map[uuid.UUID]struct{})
			if v, ok := rs.Primary.Attributes[keyRoleID]; ok && v != "" {
				id, err := uuid.Parse(v)
				if err != nil {
					return err
				}
				managedRoleIDs[id] = struct{}{}
			}
			if countStr, ok := rs.Primary.Attributes[keyRoleIDs+".#"]; ok {
				count, err := strconv.Atoi(countStr)
				if err != nil {
					return err
				}
				for i := 0; i < count; i++ {
					v := rs.Primary.Attributes[fmt.Sprintf("%s.%d", keyRoleIDs, i)]
					id, err := uuid.Parse(v)
					if err != nil {
						return err
					}
					managedRoleIDs[id] = struct{}{}
				}
			}

			// Try as user.
			user, err := access.Wrap(polarisClient).UserByID(t.Context(), rs.Primary.ID)
			if err == nil {
				for _, role := range user.Roles {
					if _, ok := managedRoleIDs[role.ID]; ok {
						return fmt.Errorf("role %q still assigned to user %q", role.ID, rs.Primary.ID)
					}
				}
				continue
			}
			if !errors.Is(err, graphql.ErrNotFound) {
				return err
			}

			// Try as SSO group.
			group, err := access.Wrap(polarisClient).SSOGroupByID(t.Context(), rs.Primary.ID)
			if err == nil {
				for _, role := range group.Roles {
					if _, ok := managedRoleIDs[role.ID]; ok {
						return fmt.Errorf("role %q still assigned to SSO group %q", role.ID, rs.Primary.ID)
					}
				}
				continue
			}
			if !errors.Is(err, graphql.ErrNotFound) {
				return err
			}
		}

		return nil
	}
}

// dataSecurityPolicyCheckDestroy verifies that all data_security_policy
// resources have been deleted.
func dataSecurityPolicyCheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	polarisClient := testClient(t)

	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "rubrik_data_security_policy" {
				continue
			}

			id, err := uuid.Parse(rs.Primary.ID)
			if err != nil {
				return err
			}

			_, err = dspm.Wrap(polarisClient).PolicyByID(t.Context(), id)
			if err == nil {
				return fmt.Errorf("data security policy %s still exists", id)
			}
			if !errors.Is(err, graphql.ErrNotFound) {
				return err
			}
		}

		return nil
	}
}

// tagRuleCheckDestroy verifies that all tag_rule resources have been deleted.
func tagRuleCheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	polarisClient := testClient(t)

	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "polaris_tag_rule" && rs.Type != "rubrik_tag_rule" {
				continue
			}

			id, err := uuid.Parse(rs.Primary.ID)
			if err != nil {
				return err
			}

			_, err = sla.Wrap(polarisClient).TagRuleByID(t.Context(), id)
			if err == nil {
				return fmt.Errorf("tag rule %s still exists", id)
			}
			if !errors.Is(err, graphql.ErrNotFound) {
				return err
			}
		}

		return nil
	}
}

// ssoGroupCheckDestroy verifies that all sso_group resources have been
// deleted.
func ssoGroupCheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	polarisClient := testClient(t)

	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "polaris_sso_group" && rs.Type != "rubrik_sso_group" {
				continue
			}

			_, err := access.Wrap(polarisClient).SSOGroupByID(t.Context(), rs.Primary.ID)
			if err == nil {
				return fmt.Errorf("SSO group %s still exists", rs.Primary.ID)
			}
			if !errors.Is(err, graphql.ErrNotFound) {
				return err
			}
		}

		return nil
	}
}

// userCheckDestroy verifies that all user resources have been deleted.
func userCheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	polarisClient := testClient(t)

	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "polaris_user" && rs.Type != "rubrik_user" {
				continue
			}

			_, err := access.Wrap(polarisClient).UserByID(t.Context(), rs.Primary.ID)
			if err == nil {
				return fmt.Errorf("user %s still exists", rs.Primary.ID)
			}
			if !errors.Is(err, graphql.ErrNotFound) {
				return err
			}
		}

		return nil
	}
}

// gcpExocomputeCheckDestroy verifies that the GCP Exocompute configurations
// have been removed from RSC.
func gcpExocomputeCheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	polarisClient := testClient(t)

	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "polaris_gcp_exocompute" && rs.Type != "rubrik_gcp_exocompute" {
				continue
			}

			id, err := uuid.Parse(rs.Primary.ID)
			if err != nil {
				return err
			}

			_, err = exocompute.Wrap(polarisClient).GCPConfigurationsByCloudAccountID(t.Context(), id, false)
			if err == nil {
				return fmt.Errorf("gcp_exocompute %s still exists", id)
			}
			if !errors.Is(err, graphql.ErrNotFound) {
				return err
			}
		}

		return nil
	}
}
