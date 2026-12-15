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
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// cloudClusterMoveSourceCommonConfigAttributes returns the cluster_config
// attributes shared by the AWS and Azure polaris cloud cluster resources, for
// use in the source schemas of the state movers. The caller adds the cloud
// specific attributes. Source schemas hold no descriptions or validators.
func cloudClusterMoveSourceCommonConfigAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		keyClusterName:                 schema.StringAttribute{Required: true},
		keyAdminEmail:                  schema.StringAttribute{Optional: true},
		keyAdminPassword:               schema.StringAttribute{Optional: true},
		keyNumNodes:                    schema.Int64Attribute{Required: true},
		keyDNSNameServers:              schema.SetAttribute{ElementType: types.StringType, Required: true},
		keyDNSSearchDomains:            schema.SetAttribute{ElementType: types.StringType, Optional: true},
		keyNTPServers:                  schema.SetAttribute{ElementType: types.StringType, Required: true},
		keyKeepClusterOnFailure:        schema.BoolAttribute{Required: true},
		keyForceClusterDeleteOnDestroy: schema.BoolAttribute{Optional: true},
		keyTimezone:                    schema.StringAttribute{Optional: true, Computed: true},
		keyLocation:                    schema.StringAttribute{Optional: true, Computed: true},
	}
}

// cloudClusterMoveSourceSubnetAzBlock returns the subnet_az_config block of the
// polaris cloud cluster resources, for use in the source schemas of the state
// movers.
func cloudClusterMoveSourceSubnetAzBlock() schema.ListNestedBlock {
	return schema.ListNestedBlock{
		NestedObject: schema.NestedBlockObject{
			Attributes: map[string]schema.Attribute{
				keyAvailabilityZone: schema.StringAttribute{Required: true},
				keySubnet:           schema.StringAttribute{Required: true},
			},
		},
	}
}

// cloudClusterMoveSourceTimeoutsBlock returns the timeouts block of the polaris
// cloud cluster resources, for use in the source schemas of the state movers.
// The SDKv2 resources also accepted a default timeout.
func cloudClusterMoveSourceTimeoutsBlock(version int64) schema.SingleNestedBlock {
	attrs := map[string]schema.Attribute{
		"create": schema.StringAttribute{Optional: true},
		"read":   schema.StringAttribute{Optional: true},
	}
	if version == 0 {
		attrs["default"] = schema.StringAttribute{Optional: true}
		return schema.SingleNestedBlock{Attributes: attrs}
	}
	return schema.SingleNestedBlock{
		Attributes: attrs,
		CustomType: timeouts.Type{ObjectType: types.ObjectType{
			AttrTypes: map[string]attr.Type{"create": types.StringType, "read": types.StringType},
		}},
	}
}

// cloudClusterMoveTimeouts converts the timeouts block of a polaris cloud
// cluster to the timeouts block of the Framework resources. The default
// timeout is dropped.
func cloudClusterMoveTimeouts(source types.Object) timeouts.Value {
	attrTypes := map[string]attr.Type{"create": types.StringType, "read": types.StringType}
	if source.IsNull() || source.IsUnknown() {
		return timeouts.Value{Object: types.ObjectNull(attrTypes)}
	}

	attrs := map[string]attr.Value{"create": types.StringNull(), "read": types.StringNull()}
	for name := range attrs {
		if v, ok := source.Attributes()[name]; ok {
			attrs[name] = v
		}
	}

	if attrs["create"].IsNull() && attrs["read"].IsNull() {
		return timeouts.Value{Object: types.ObjectNull(attrTypes)}
	}
	return timeouts.Value{Object: types.ObjectValueMust(attrTypes, attrs)}
}
