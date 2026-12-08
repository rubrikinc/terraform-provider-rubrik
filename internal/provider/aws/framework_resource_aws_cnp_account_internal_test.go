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

package aws

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/aws"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
)

func TestFeaturesToRemove(t *testing.T) {
	cd := core.FeatureCloudDiscovery.WithPermissionGroups(core.PermissionGroupBasic)
	cnp := core.FeatureCloudNativeProtection.WithPermissionGroups(core.PermissionGroupBasic)
	ccr := core.FeatureCloudCostReport

	// accountWith builds a cloud account holding the specified features, as
	// returned by RSC.
	accountWith := func(features ...core.Feature) aws.CloudAccount {
		accountFeatures := make([]aws.Feature, 0, len(features))
		for _, feature := range features {
			accountFeatures = append(accountFeatures, aws.Feature{Feature: feature})
		}

		return aws.CloudAccount{Features: accountFeatures}
	}

	tt := []struct {
		name     string
		declared []core.Feature
		account  aws.CloudAccount
		want     []core.Feature
	}{{
		// Nothing declared and nothing on the account, e.g. the account was
		// already removed out of band.
		name: "NoFeatures",
	}, {
		name:     "NoCostReportOnAccount",
		declared: []core.Feature{cd, cnp},
		account:  accountWith(cd, cnp),
		want:     []core.Feature{cd, cnp},
	}, {
		// Cost reporting is appended, and the declared features keep their
		// permission groups.
		name:     "CostReportOnAccount",
		declared: []core.Feature{cd, cnp},
		account:  accountWith(cd, cnp, ccr),
		want:     []core.Feature{cd, cnp, ccr},
	}, {
		// Only cost reporting is picked up. CLOUDACCOUNTS is a deletion child
		// of CLOUD_NATIVE_PROTECTION and is left to RSC. RSC also keeps it out
		// of the account it returns, so this is defensive.
		name:     "OtherUndeclaredFeatureLeftToRSC",
		declared: []core.Feature{cnp},
		account:  accountWith(cnp, ccr, core.FeatureCloudAccounts),
		want:     []core.Feature{cnp, ccr},
	}, {
		// The declared features can be gone from state while RSC still has
		// cost reporting, in which case it is the only feature to remove.
		name:    "OnlyCostReportOnAccount",
		account: accountWith(ccr),
		want:    []core.Feature{ccr},
	}, {
		// A declared feature which RSC no longer has, e.g. removed out of
		// band, is dropped. RSC rejects the removal of a feature the account
		// does not have.
		name:     "DeclaredFeatureRemovedOutOfBand",
		declared: []core.Feature{cd, cnp},
		account:  accountWith(cd, ccr),
		want:     []core.Feature{cd, ccr},
	}, {
		// Nothing is left to remove when RSC has none of the declared
		// features and no cost reporting. Delete must not pass this on: RSC
		// removes every feature on the account when given an empty list.
		name:     "AllDeclaredFeaturesRemovedOutOfBand",
		declared: []core.Feature{cd, cnp},
		account:  accountWith(core.FeatureDSPMData),
	}}
	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			declared := slices.Clone(tc.declared)

			features := featuresToRemove(declared, tc.account)

			// Compared in order to pin where cost reporting is appended. The
			// order does not reach RSC as is, the SDK moves CLOUD_DISCOVERY
			// last before sending it.
			if !slices.EqualFunc(features, tc.want, func(a, b core.Feature) bool { return a.DeepEqual(b) }) {
				t.Errorf("features: got %v, want %v", features, tc.want)
			}
			if !slices.EqualFunc(declared, tc.declared, func(a, b core.Feature) bool { return a.DeepEqual(b) }) {
				t.Errorf("declared features were modified: got %v, want %v", declared, tc.declared)
			}
		})
	}
}

func TestDiffFeatures(t *testing.T) {
	cd := core.FeatureCloudDiscovery.WithPermissionGroups(core.PermissionGroupBasic)
	cnp := core.FeatureCloudNativeProtection.WithPermissionGroups(core.PermissionGroupBasic)
	exo := core.FeatureExocompute.WithPermissionGroups(core.PermissionGroupBasic)
	exoWithCluster := core.FeatureExocompute.WithPermissionGroups(
		core.PermissionGroupBasic, core.PermissionGroupRSCManagedCluster)

	tt := []struct {
		name           string
		old            []core.Feature
		new            []core.Feature
		removeFeatures []core.Feature
		updateFeatures []core.Feature
	}{{
		name: "BothEmpty",
	}, {
		name:           "AllAdded",
		new:            []core.Feature{cd, cnp},
		updateFeatures: []core.Feature{cd, cnp},
	}, {
		name:           "AllRemoved",
		old:            []core.Feature{cd, cnp},
		removeFeatures: []core.Feature{cd, cnp},
	}, {
		name: "Identical",
		old:  []core.Feature{cd},
		new:  []core.Feature{cd},
	}, {
		name:           "OneUnchangedOneRemoved",
		old:            []core.Feature{cd, cnp},
		new:            []core.Feature{cd},
		removeFeatures: []core.Feature{cnp},
	}, {
		name:           "OneUnchangedOneAdded",
		old:            []core.Feature{cd},
		new:            []core.Feature{cd, cnp},
		updateFeatures: []core.Feature{cnp},
	}, {
		name:           "PermissionGroupsModified",
		old:            []core.Feature{exo},
		new:            []core.Feature{exoWithCluster},
		updateFeatures: []core.Feature{exoWithCluster},
	}, {
		name:           "MixOfAddedRemovedAndModified",
		old:            []core.Feature{cd, cnp, exo},
		new:            []core.Feature{cd, exoWithCluster},
		removeFeatures: []core.Feature{cnp},
		updateFeatures: []core.Feature{exoWithCluster},
	}}
	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			remove, update := diffFeatures(tc.old, tc.new)

			if !slices.EqualFunc(remove, tc.removeFeatures, func(a, b core.Feature) bool { return a.DeepEqual(b) }) {
				t.Errorf("remove: got %v, want %v", remove, tc.removeFeatures)
			}
			if !slices.EqualFunc(update, tc.updateFeatures, func(a, b core.Feature) bool { return a.DeepEqual(b) }) {
				t.Errorf("update: got %v, want %v", update, tc.updateFeatures)
			}
		})
	}
}

func TestSplitAccountID(t *testing.T) {
	tt := []struct {
		name       string
		id         string
		accountID  uuid.UUID
		externalID string
		errPrefix  string
	}{{
		name:      "InvalidAccountID",
		id:        "a7b9eafe-e0b8-496d-814f",
		errPrefix: "invalid resource id",
	}, {
		name:      "AccountID",
		id:        "a7b9eafe-e0b8-496d-814f-f81a97af853e",
		accountID: uuid.MustParse("a7b9eafe-e0b8-496d-814f-f81a97af853e"),
	}, {
		name:       "AccountIDWithExternalIDDashSeparator",
		id:         "a7b9eafe-e0b8-496d-814f-f81a97af853e-external-id",
		accountID:  uuid.MustParse("a7b9eafe-e0b8-496d-814f-f81a97af853e"),
		externalID: "external-id",
	}, {
		name:       "AccountIDWithExternalIDColonSeparator",
		id:         "a7b9eafe-e0b8-496d-814f-f81a97af853e:external-id",
		accountID:  uuid.MustParse("a7b9eafe-e0b8-496d-814f-f81a97af853e"),
		externalID: "external-id",
	}, {
		name:       "AccountIDWithExternalIDContainingColon",
		id:         "a7b9eafe-e0b8-496d-814f-f81a97af853e:foo:bar",
		accountID:  uuid.MustParse("a7b9eafe-e0b8-496d-814f-f81a97af853e"),
		externalID: "foo:bar",
	}, {
		name:      "AccountIDWithEmptyExternalIDAfterColon",
		id:        "a7b9eafe-e0b8-496d-814f-f81a97af853e:",
		errPrefix: "invalid resource id",
	}}
	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			accountID, externalID, err := splitAccountID(tc.id)
			if err == nil {
				if accountID != tc.accountID {
					t.Errorf("invalid account id: %s", accountID)
				}
				if externalID != tc.externalID {
					t.Errorf("invalid external id: %s", externalID)
				}
			} else {
				if tc.errPrefix == "" || !strings.HasPrefix(err.Error(), tc.errPrefix) {
					t.Errorf("expected error prefix: %q, got: %s", tc.errPrefix, err)
				}
			}
		})
	}
}
