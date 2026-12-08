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

package shared

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	fwdiag "github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/exocompute"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
	gqlexocompute "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/exocompute"
)

// ExocomputeRunHealthCheck triggers a health check of the AWS or Azure
// Exocompute configuration with the specified ID and waits for the result.
// The configuration has already been created when this is called, so a
// failure to trigger the health check, a health check which doesn't report
// the configuration as healthy, or a timeout, is returned as a warning. An
// error would taint the resource, which would replace a working configuration
// on the next apply. For a customer managed configuration no health check is
// triggered, since RSC runs its health checks when it reconciles the attached
// cluster.
//
// The triggerHealthCheck parameter of the create mutations isn't used, since
// RSC ignores any error from it and returns no job ID, so there is no way to
// tell which health check result belongs to the configuration.
func ExocomputeRunHealthCheck(ctx context.Context, client *polaris.Client, cloudVendor core.CloudVendor, id string, customerManaged bool) fwdiag.Diagnostics {
	if customerManaged {
		return fwdiag.Diagnostics{fwdiag.NewWarningDiagnostic(
			"Exocompute health check ignored",
			"trigger_health_check is ignored for customer managed Exocompute configurations, RSC runs "+
				"their health checks when it reconciles the attached cluster.")}
	}

	configID, err := uuid.Parse(id)
	if err != nil {
		return fwdiag.Diagnostics{fwdiag.NewErrorDiagnostic("Invalid Exocompute configuration ID", err.Error())}
	}

	jobID, err := exocompute.Wrap(client).TriggerHealthCheck(ctx, cloudVendor, configID)
	if err != nil {
		return fwdiag.Diagnostics{fwdiag.NewWarningDiagnostic("Exocompute health check not started", err.Error())}
	}

	status, err := exocompute.Wrap(client).WaitForHealthCheck(ctx, cloudVendor, configID, jobID)
	if err != nil {
		return fwdiag.Diagnostics{fwdiag.NewWarningDiagnostic(
			"Exocompute health check result not available",
			fmt.Sprintf("Health check job %s did not finish: %s. Check the result in the RSC UI.", jobID, err))}
	}
	if status.Status != gqlexocompute.HealthCheckStatusHealthy {
		detail := fmt.Sprintf("Health check job %s finished with status %s.", jobID, status.Status)
		if status.FailureReason != "" {
			detail += " " + status.FailureReason
		}
		detail += " See the Exocompute events in the RSC activity log for details."
		return fwdiag.Diagnostics{fwdiag.NewWarningDiagnostic("Exocompute health check failed", detail)}
	}

	return nil
}
