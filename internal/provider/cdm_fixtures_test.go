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

//go:build cdm

package provider

import (
	"testing"

	"github.com/google/uuid"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/acctest"
)

// testDataCenter holds the CDM cluster and archival location
// configuration loaded from TEST_DATACENTER_FILE.
type testDataCenter struct {
	ClusterUUID       uuid.UUID              `json:"clusterUuid"`
	ClusterIP         string                 `json:"clusterIp"`
	ClusterName       string                 `json:"clusterName"`
	ClusterVersion    string                 `json:"clusterVersion"`
	ArchivalLocations []testArchivalLocation `json:"archivalLocations"`
}

// testArchivalLocation represents a single archival location on the
// CDM cluster.
type testArchivalLocation struct {
	LocationID   string `json:"locationId"`
	LocationName string `json:"locationName"`
	LocationType string `json:"locationType"`
	Bucket       string `json:"bucket"`
}

// loadDataCenterTestConfig loads a Data Center (CDM) test configuration
// using the default environment variables.
func loadDataCenterTestConfig(t *testing.T) (acctest.Config, testDataCenter) {
	t.Helper()
	acctest.SkipUnlessAcceptanceTest(t)

	dc := testDataCenter{}
	config := acctest.LoadConfig(t, acctest.RSCCredentialsEnv, "TEST_DATACENTER_FILE", &dc)

	return config, dc
}

// testClusterID returns the CDM cluster UUID from the Data Center test
// configuration (TEST_DATACENTER_FILE) as a string, for use in test config
// variables and attribute checks.
func testClusterID(t *testing.T) string {
	t.Helper()
	acctest.SkipUnlessAcceptanceTest(t)

	_, dc := loadDataCenterTestConfig(t)
	return dc.ClusterUUID.String()
}

// testDataCenterArchivalLocations returns the archival locations of the CDM
// cluster from the Data Center test configuration (TEST_DATACENTER_FILE). The
// test fails if the configuration has none, since the tests which use them
// can't run without.
func testDataCenterArchivalLocations(t *testing.T) []testArchivalLocation {
	t.Helper()
	acctest.SkipUnlessAcceptanceTest(t)

	_, dc := loadDataCenterTestConfig(t)
	if len(dc.ArchivalLocations) == 0 {
		t.Fatal("Data center archival locations fixture not available: archivalLocations not set")
	}

	return dc.ArchivalLocations
}

// testClusterIdentity returns the CDM cluster UUID, name and installed version
// from the Data Center test configuration (TEST_DATACENTER_FILE), for use in
// test config variables and attribute checks. The name and version are required
// to exercise the cluster_settings list resource filters.
func testClusterIdentity(t *testing.T) (id, name, version string) {
	t.Helper()
	acctest.SkipUnlessAcceptanceTest(t)

	_, dc := loadDataCenterTestConfig(t)
	if dc.ClusterName == "" {
		t.Fatal("clusterName must be set in TEST_DATACENTER_FILE")
	}
	if dc.ClusterVersion == "" {
		t.Fatal("clusterVersion must be set in TEST_DATACENTER_FILE")
	}

	return dc.ClusterUUID.String(), dc.ClusterName, dc.ClusterVersion
}
