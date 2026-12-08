// Copyright 2024 Rubrik, Inc.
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

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	gqlsla "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/sla"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/sla"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

const dataSourceSLADomainDescription = `
The ´rubrik_sla_domain´ data source is used to access information about RSC SLA
domains. A SLA domain is looked up using either the ID or the name.
`

// This data source uses a template for its documentation due to a bug in the TF
// docs generator. Remember to update the template if the documentation for any
// fields are changed.
// ltrConfigDataSourceSchema returns the read-only (computed) schema for an Azure
// SQL long-term retention (LTR) configuration block, used by the data source.
func ltrConfigDataSourceSchema() *schema.Schema {
	retentionElem := func() *schema.Resource {
		return &schema.Resource{
			Schema: map[string]*schema.Schema{
				shared.KeyRetention: {
					Type:        schema.TypeInt,
					Computed:    true,
					Description: "Retention value in the configured retention unit.",
				},
				shared.KeyRetentionUnit: {
					Type:        schema.TypeString,
					Computed:    true,
					Description: "Unit for the retention value. One of DAYS, WEEKS, MONTHS or YEARS.",
				},
			},
		}
	}
	return &schema.Schema{
		Type:        schema.TypeList,
		Computed:    true,
		Description: "Long-term retention (LTR) configuration for a V1 (Azure-managed) Azure SQL SLA.",
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				shared.KeyWeeklyRetention: {
					Type:        schema.TypeList,
					Computed:    true,
					Elem:        retentionElem(),
					Description: "The weekly Azure SQL long-term retention.",
				},
				shared.KeyMonthlyRetention: {
					Type:        schema.TypeList,
					Computed:    true,
					Elem:        retentionElem(),
					Description: "The monthly Azure SQL long-term retention.",
				},
				shared.KeyYearlyRetention: {
					Type:        schema.TypeList,
					Computed:    true,
					Description: "The yearly Azure SQL long-term retention.",
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							shared.KeyRetention: {
								Type:        schema.TypeInt,
								Computed:    true,
								Description: "Retention value in the configured retention unit.",
							},
							shared.KeyRetentionUnit: {
								Type:        schema.TypeString,
								Computed:    true,
								Description: "Unit for the retention value. One of DAYS, WEEKS, MONTHS or YEARS.",
							},
							shared.KeyWeekOfYear: {
								Type:        schema.TypeInt,
								Computed:    true,
								Description: "The week of the year (1-52) retained as the yearly backup.",
							},
						},
					},
				},
			},
		},
	}
}

func dataSourceSLADomain() *schema.Resource {
	return &schema.Resource{
		ReadContext: slaDomainRead,

		Description: shared.Description(dataSourceSLADomainDescription),
		Schema: map[string]*schema.Schema{
			shared.KeyID: {
				Type:         schema.TypeString,
				Optional:     true,
				ExactlyOneOf: []string{shared.KeyName},
				Description:  "SLA domain ID (UUID).",
				ValidateFunc: validation.IsUUID,
			},
			shared.KeyDescription: {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "SLA domain description.",
			},
			shared.KeyName: {
				Type:         schema.TypeString,
				Optional:     true,
				ExactlyOneOf: []string{shared.KeyID},
				Description:  "SLA domain name.",
				ValidateFunc: validation.StringIsNotWhiteSpace,
			},
			shared.KeyObjectTypes: {
				Type: schema.TypeSet,
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
				Computed:    true,
				Description: "Object types which can be protected by the SLA domain.",
			},
			shared.KeyArchival: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyArchivalLocationID: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Archival location ID (UUID).",
						},
						shared.KeyThreshold: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Threshold specifies the time before archiving the snapshots at the managing location.",
						},
						shared.KeyThresholdUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Threshold unit specifies the unit of threshold.",
						},
						shared.KeyArchivalLocationToClusterMapping: {
							Type: schema.TypeList,
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									shared.KeyClusterID: {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "Cluster ID (UUID).",
									},
									shared.KeyClusterName: {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "Cluster name.",
									},
									shared.KeyArchivalLocationID: {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "Archival location ID (UUID).",
									},
									shared.KeyName: {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "Archival location name.",
									},
								},
							},
							Computed:    true,
							Description: "Mapping between archival location and Rubrik cluster.",
						},
						shared.KeyArchivalTiering: {
							Type: schema.TypeList,
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									shared.KeyInstantTiering: {
										Type:        schema.TypeBool,
										Computed:    true,
										Description: "Enable instant tiering to cold storage.",
									},
									shared.KeyMinAccessibleDurationInSeconds: {
										Type:        schema.TypeInt,
										Computed:    true,
										Description: "Minimum duration in seconds that data must remain accessible before tiering.",
									},
									shared.KeyColdStorageClass: {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "Cold storage class for tiering.",
									},
									shared.KeyTierExistingSnapshots: {
										Type:        schema.TypeBool,
										Computed:    true,
										Description: "Whether to tier existing snapshots to cold storage.",
									},
								},
							},
							Computed:    true,
							Description: "Archival tiering specification for cold storage.",
						},
						shared.KeyFrequency: {
							Type: schema.TypeSet,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							Computed:    true,
							Description: "Effective snapshot frequencies being archived.",
						},
					},
				},
				Computed:    true,
				Description: "Archive snapshots to the specified archival location.",
			},
			shared.KeyAWSDynamoDBConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyKMSAlias: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "KMS alias for primary backup.",
						},
					},
				},
				Computed:    true,
				Description: "AWS DynamoDB configuration.",
			},
			shared.KeyAWSRDSConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyLogRetention: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Log retention specifies for how long the backups are kept.",
						},
						shared.KeyLogRetentionUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Log retention unit specifies the unit of the log_retention field.",
						},
					},
				},
				Computed:    true,
				Description: "AWS RDS continuous backups for point-in-time recovery.",
			},
			shared.KeyAzureBlobConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyArchivalLocationID: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Archival location ID (UUID).",
						},
					},
				},
				Computed:    true,
				Description: "Azure Blob Storage backup location for scheduled snapshots.",
			},
			shared.KeyAzurePostgresFlexibleServerConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyBackupRetentionInDays: {
							Type:     schema.TypeInt,
							Computed: true,
							Description: "Point-in-time restore retention, in days, enforced on the source " +
								"flexible server.",
						},
					},
				},
				Computed:    true,
				Description: "Azure Postgres Flexible Server configuration.",
			},
			shared.KeyAzureSQLDatabaseConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyLogRetention: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Log retention specifies for how long, in days, the continuous backups are kept.",
						},
						shared.KeyLTRConfig: ltrConfigDataSourceSchema(),
					},
				},
				Computed:    true,
				Description: "Azure SQL Database continuous backups for point-in-time recovery.",
			},
			shared.KeyAzureSQLManagedInstanceConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyLogRetention: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Log retention specifies for how long, in days, the log backups are kept.",
						},
						shared.KeyLTRConfig: ltrConfigDataSourceSchema(),
					},
				},
				Computed:    true,
				Description: "Azure SQL MI log backups.",
			},
			shared.KeyBackupType: {
				Type:     schema.TypeString,
				Computed: true,
				Description: "Identifies which system manages the SLA's Azure SQL backups: `NATIVE` for a V1 " +
					"(Azure-managed / long-term retention) SLA, or the Rubrik-managed value for a V2 SLA.",
			},
			shared.KeyVMwareVMConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyLogRetention: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Log retention specifies for how long, in seconds, the log backups are kept.",
						},
					},
				},
				Computed:    true,
				Description: "VMware vSphere VM log backups.",
			},
			shared.KeySapHanaConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyIncrementalFrequency: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Incremental backup frequency.",
						},
						shared.KeyIncrementalFrequencyUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Incremental frequency unit.",
						},
						shared.KeyLogRetention: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Log retention duration.",
						},
						shared.KeyLogRetentionUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Log retention unit.",
						},
						shared.KeyDifferentialFrequency: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Differential backup frequency.",
						},
						shared.KeyDifferentialFrequencyUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Differential frequency unit.",
						},
						shared.KeyStorageSnapshotConfig: {
							Type: schema.TypeList,
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									shared.KeyFrequency: {
										Type:        schema.TypeInt,
										Computed:    true,
										Description: "Storage snapshot frequency.",
									},
									shared.KeyFrequencyUnit: {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "Frequency unit.",
									},
									shared.KeyRetention: {
										Type:        schema.TypeInt,
										Computed:    true,
										Description: "Storage snapshot retention.",
									},
									shared.KeyRetentionUnit: {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "Retention unit.",
									},
								},
							},
							Computed:    true,
							Description: "SAP HANA storage snapshot configuration.",
						},
					},
				},
				Computed:    true,
				Description: "SAP HANA database configuration.",
			},
			shared.KeyDB2Config: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyIncrementalFrequency: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Incremental backup frequency.",
						},
						shared.KeyIncrementalFrequencyUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Incremental frequency unit.",
						},
						shared.KeyLogRetention: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Log retention duration.",
						},
						shared.KeyLogRetentionUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Log retention unit.",
						},
						shared.KeyDifferentialFrequency: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Differential backup frequency.",
						},
						shared.KeyDifferentialFrequencyUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Differential frequency unit.",
						},
						shared.KeyLogArchivalMethod: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Log archival method.",
						},
					},
				},
				Computed:    true,
				Description: "Db2 database configuration.",
			},
			shared.KeyMSSQLConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyFrequency: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Log backup frequency.",
						},
						shared.KeyFrequencyUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Frequency unit.",
						},
						shared.KeyLogRetention: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Log retention duration.",
						},
						shared.KeyLogRetentionUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Log retention unit.",
						},
					},
				},
				Computed:    true,
				Description: "SQL Server database configuration.",
			},
			shared.KeyOracleConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyFrequency: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Log backup frequency.",
						},
						shared.KeyFrequencyUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Frequency unit.",
						},
						shared.KeyLogRetention: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Log retention duration.",
						},
						shared.KeyLogRetentionUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Log retention unit.",
						},
						shared.KeyHostLogRetention: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Host log retention duration for archived redo logs.",
						},
						shared.KeyHostLogRetentionUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Host log retention unit.",
						},
					},
				},
				Computed:    true,
				Description: "Oracle database configuration.",
			},
			shared.KeyMongoConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyFrequency: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Log backup frequency.",
						},
						shared.KeyFrequencyUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Frequency unit.",
						},
						shared.KeyRetention: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Log retention duration.",
						},
						shared.KeyRetentionUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Retention unit.",
						},
					},
				},
				Computed:    true,
				Description: "MongoDB database configuration.",
			},
			shared.KeyManagedVolumeConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyLogRetention: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Log retention duration.",
						},
						shared.KeyLogRetentionUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Log retention unit.",
						},
					},
				},
				Computed:    true,
				Description: "Managed Volume configuration.",
			},
			shared.KeyPostgresDBClusterConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyLogRetention: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Log retention duration for Write-Ahead Logging (WAL) logs.",
						},
						shared.KeyLogRetentionUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Log retention unit.",
						},
					},
				},
				Computed:    true,
				Description: "Postgres DB Cluster configuration.",
			},
			shared.KeyMySQLDBConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyFrequency: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Log backup frequency.",
						},
						shared.KeyFrequencyUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Frequency unit.",
						},
						shared.KeyRetention: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Log retention duration.",
						},
						shared.KeyRetentionUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Retention unit.",
						},
					},
				},
				Computed:    true,
				Description: "MySQL database configuration.",
			},
			shared.KeyInformixConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyIncrementalFrequency: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Incremental backup frequency.",
						},
						shared.KeyIncrementalFrequencyUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Incremental frequency unit.",
						},
						shared.KeyIncrementalRetention: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Incremental backup retention duration.",
						},
						shared.KeyIncrementalRetentionUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Incremental retention unit.",
						},
						shared.KeyFrequency: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Log backup frequency.",
						},
						shared.KeyFrequencyUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Frequency unit.",
						},
						shared.KeyRetention: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Log retention duration.",
						},
						shared.KeyRetentionUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Retention unit.",
						},
					},
				},
				Computed:    true,
				Description: "Informix database configuration.",
			},
			shared.KeyGCPCloudSQLConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyLogRetention: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Log retention duration.",
						},
						shared.KeyLogRetentionUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Log retention unit.",
						},
					},
				},
				Computed:    true,
				Description: "GCP Cloud SQL configuration.",
			},
			shared.KeyNCDConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyMinutelyBackupLocations: {
							Type: schema.TypeList,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							Computed:    true,
							Description: "Target location UUIDs for per-minute schedule backups.",
						},
						shared.KeyHourlyBackupLocations: {
							Type: schema.TypeList,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							Computed:    true,
							Description: "Target location UUIDs for hourly schedule backups.",
						},
						shared.KeyDailyBackupLocations: {
							Type: schema.TypeList,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							Computed:    true,
							Description: "Target location UUIDs for daily schedule backups.",
						},
						shared.KeyWeeklyBackupLocations: {
							Type: schema.TypeList,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							Computed:    true,
							Description: "Target location UUIDs for weekly schedule backups.",
						},
						shared.KeyMonthlyBackupLocations: {
							Type: schema.TypeList,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							Computed:    true,
							Description: "Target location UUIDs for monthly schedule backups.",
						},
						shared.KeyQuarterlyBackupLocations: {
							Type: schema.TypeList,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							Computed:    true,
							Description: "Target location UUIDs for quarterly schedule backups.",
						},
						shared.KeyYearlyBackupLocations: {
							Type: schema.TypeList,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							Computed:    true,
							Description: "Target location UUIDs for yearly schedule backups.",
						},
					},
				},
				Computed:    true,
				Description: "NAS Cloud Direct configuration.",
			},
			shared.KeyBackupLocation: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyArchivalGroupID: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Archival group ID (UUID).",
						},
					},
				},
				Computed:    true,
				Description: "Backup locations for AWS S3 object type.",
			},
			shared.KeyDailySchedule: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyFrequency: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Frequency of snapshots (days).",
						},
						shared.KeyRetention: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Retention of snapshots.",
						},
						shared.KeyRetentionUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Retention unit.",
						},
					},
				},
				Computed:    true,
				Description: "Daily schedule of the SLA Domain.",
			},
			shared.KeyHourlySchedule: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyFrequency: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Frequency of snapshots (hours).",
						},
						shared.KeyRetention: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Retention.",
						},
						shared.KeyRetentionUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Retention unit.",
						},
					},
				},
				Computed:    true,
				Description: "Hourly schedule.",
			},
			shared.KeyMinuteSchedule: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyFrequency: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Frequency (minutes).",
						},
						shared.KeyRetention: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Retention.",
						},
						shared.KeyRetentionUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Retention unit.",
						},
					},
				},
				Computed:    true,
				Description: "Minute schedule.",
			},
			shared.KeyMonthlySchedule: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyFrequency: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Frequency (months).",
						},
						shared.KeyRetention: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Retention.",
						},
						shared.KeyRetentionUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Retention unit.",
						},
						shared.KeyDayOfMonth: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Day of month.",
						},
					},
				},
				Computed:    true,
				Description: "Monthly schedule.",
			},
			shared.KeyQuarterlySchedule: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyFrequency: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Frequency (quarters).",
						},
						shared.KeyRetention: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Retention.",
						},
						shared.KeyRetentionUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Retention unit.",
						},
						shared.KeyDayOfQuarter: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Day of quarter.",
						},
						shared.KeyQuarterStartMonth: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Quarter start month.",
						},
					},
				},
				Computed:    true,
				Description: "Quarterly schedule.",
			},
			shared.KeyWeeklySchedule: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyFrequency: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Frequency (weeks).",
						},
						shared.KeyRetention: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Retention.",
						},
						shared.KeyRetentionUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Retention unit.",
						},
						shared.KeyDayOfWeek: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Day of week.",
						},
					},
				},
				Computed:    true,
				Description: "Weekly schedule.",
			},
			shared.KeyYearlySchedule: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyFrequency: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Frequency (years).",
						},
						shared.KeyRetention: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Retention.",
						},
						shared.KeyRetentionUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Retention unit.",
						},
						shared.KeyDayOfYear: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Day of year.",
						},
						shared.KeyYearStartMonth: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Year start month.",
						},
					},
				},
				Computed:    true,
				Description: "Yearly schedule.",
			},
			shared.KeyFirstFullSnapshot: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyDuration: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Duration of the first full snapshot window in hours.",
						},
						shared.KeyStartAt: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Start time of the first full snapshot window.",
						},
					},
				},
				Computed:    true,
				Description: "First full snapshot window.",
			},
			shared.KeyLocalRetention: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyRetention: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Retention specifies for how long the snapshots are kept.",
						},
						shared.KeyRetentionUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Retention unit specifies the unit of retention.",
						},
					},
				},
				Computed:    true,
				Description: "Local retention.",
			},
			shared.KeyReplicationSpec: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyAWSRegion: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "AWS region to replicate to.",
						},
						shared.KeyAWSCrossAccount: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Replication target (RSC cloud account ID) for cross account replication.",
						},
						shared.KeyAzureRegion: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Azure region to replicate to.",
						},
						shared.KeyReplicationPair: {
							Type: schema.TypeList,
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									shared.KeySourceCluster: {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "Source cluster ID (UUID).",
									},
									shared.KeyTargetCluster: {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "Target cluster ID (UUID).",
									},
								},
							},
							Computed:    true,
							Description: "Replication pairs specifying source and target clusters.",
						},
						shared.KeyRetention: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Retention specifies for how long the snapshots are kept.",
						},
						shared.KeyRetentionUnit: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Retention unit specifies the unit of retention.",
						},
						shared.KeyLocalRetention: {
							Type: schema.TypeList,
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									shared.KeyRetention: {
										Type:        schema.TypeInt,
										Computed:    true,
										Description: "Local retention on replication target specifies for how long the snapshots are kept on the replication target before being archived.",
									},
									shared.KeyRetentionUnit: {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "Local retention unit.",
									},
								},
							},
							Computed:    true,
							Description: "Local retention on replication target.",
						},
						shared.KeyCascadingArchival: {
							Type: schema.TypeList,
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									shared.KeyArchivalLocationID: {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "Archival location ID (UUID) for cascading archival.",
									},
									shared.KeyArchivalThreshold: {
										Type:        schema.TypeInt,
										Computed:    true,
										Description: "Archival threshold specifies when to archive replicated snapshots.",
									},
									shared.KeyArchivalThresholdUnit: {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "Archival threshold unit.",
									},
									shared.KeyArchivalTiering: {
										Type: schema.TypeList,
										Elem: &schema.Resource{
											Schema: map[string]*schema.Schema{
												shared.KeyInstantTiering: {
													Type:        schema.TypeBool,
													Computed:    true,
													Description: "Enable instant tiering to cold storage.",
												},
												shared.KeyMinAccessibleDurationInSeconds: {
													Type:        schema.TypeInt,
													Computed:    true,
													Description: "Minimum duration in seconds that data must remain accessible before tiering.",
												},
												shared.KeyColdStorageClass: {
													Type:        schema.TypeString,
													Computed:    true,
													Description: "Cold storage class for tiering.",
												},
												shared.KeyTierExistingSnapshots: {
													Type:        schema.TypeBool,
													Computed:    true,
													Description: "Whether to tier existing snapshots to cold storage.",
												},
											},
										},
										Computed:    true,
										Description: "Archival tiering specification for cold storage.",
									},
									shared.KeyFrequency: {
										Type: schema.TypeSet,
										Elem: &schema.Schema{
											Type: schema.TypeString,
										},
										Computed:    true,
										Description: "Frequencies for cascading archival.",
									},
								},
							},
							Computed:    true,
							Description: "Cascading archival specifications for replication.",
						},
					},
				},
				Computed:    true,
				Description: "Replicate snapshots to the specified region.",
			},
			shared.KeyRetentionLock: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyMode: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Retention lock mode.",
						},
					},
				},
				Computed:    true,
				Description: "Retention lock.",
			},
			shared.KeySnapshotWindow: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyDuration: {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Duration of the snapshot window in hours.",
						},
						shared.KeyStartAt: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Start time of the snapshot window.",
						},
					},
				},
				Computed:    true,
				Description: "Snapshot window.",
			},
		},
	}
}

func slaDomainRead(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	tflog.Trace(ctx, "slaDomainRead")

	client, err := m.(*shared.Client).Polaris()
	if err != nil {
		return diag.FromErr(err)
	}

	var slaDomain gqlsla.Domain
	if id := d.Get(shared.KeyID).(string); id != "" {
		id, err := uuid.Parse(id)
		if err != nil {
			return diag.FromErr(err)
		}
		slaDomain, err = sla.Wrap(client).DomainByID(ctx, id)
		if err != nil {
			return diag.FromErr(err)
		}
	} else {
		slaDomain, err = sla.Wrap(client).DomainByName(ctx, d.Get(shared.KeyName).(string))
		if err != nil {
			return diag.FromErr(err)
		}
	}

	if err := d.Set(shared.KeyName, slaDomain.Name); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyDescription, slaDomain.Description); err != nil {
		return diag.FromErr(err)
	}

	objectTypes := &schema.Set{F: schema.HashString}
	for _, objectType := range slaDomain.ObjectTypes {
		objectTypes.Add(string(objectType))
	}
	if err := d.Set(shared.KeyObjectTypes, objectTypes); err != nil {
		return diag.FromErr(err)
	}

	// Set snapshot schedules
	if err := d.Set(shared.KeyDailySchedule, toDailySchedule(slaDomain)); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyHourlySchedule, toHourlySchedule(slaDomain)); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyMinuteSchedule, toMinuteSchedule(slaDomain)); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyMonthlySchedule, toMonthlySchedule(slaDomain)); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyQuarterlySchedule, toQuarterlySchedule(slaDomain)); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyWeeklySchedule, toWeeklySchedule(slaDomain)); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyYearlySchedule, toYearlySchedule(slaDomain)); err != nil {
		return diag.FromErr(err)
	}

	// Set archival configuration
	archival, err := toArchival(slaDomain, d.Get(shared.KeyArchival).([]any))
	if err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyArchival, archival); err != nil {
		return diag.FromErr(err)
	}

	// Set cloud-specific configurations
	if err := d.Set(shared.KeyAWSDynamoDBConfig, toAWSDynamoDBConfig(slaDomain.ObjectSpecificConfigs.AWSDynamoDBConfig)); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyAWSRDSConfig, toAWSRDSConfig(slaDomain.ObjectSpecificConfigs.AWSRDSConfig)); err != nil {
		return diag.FromErr(err)
	}

	// Set Azure Blob config
	var azureBlobConfig []any
	if slaDomain.ObjectSpecificConfigs.AzureBlobConfig != nil {
		azureBlobConfig = []any{map[string]any{
			shared.KeyArchivalLocationID: slaDomain.ObjectSpecificConfigs.AzureBlobConfig.BackupLocationID.String(),
		}}
	}
	if err := d.Set(shared.KeyAzureBlobConfig, azureBlobConfig); err != nil {
		return diag.FromErr(err)
	}

	if err := d.Set(shared.KeyAzurePostgresFlexibleServerConfig,
		toAzurePostgresFlexibleServerConfig(slaDomain.ObjectSpecificConfigs.AzurePostgresFlexibleServerConfig)); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyAzureSQLDatabaseConfig, toAzureSQLConfig(slaDomain.ObjectSpecificConfigs.AzureSQLDatabaseDBConfig)); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyBackupType, string(slaDomain.BackupType)); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyAzureSQLManagedInstanceConfig, toAzureSQLConfig(slaDomain.ObjectSpecificConfigs.AzureSQLManagedInstanceDBConfig)); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyVMwareVMConfig, toVMwareVMConfig(slaDomain.ObjectSpecificConfigs.VMwareVMConfig)); err != nil {
		return diag.FromErr(err)
	}

	// Set backup locations
	backupLocations, err := toBackupLocations(slaDomain, d.Get(shared.KeyBackupLocation).([]any))
	if err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyBackupLocation, backupLocations); err != nil {
		return diag.FromErr(err)
	}

	// Set snapshot window
	snapshotWindow, err := toSnapshotWindow(slaDomain.BackupWindows)
	if err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeySnapshotWindow, snapshotWindow); err != nil {
		return diag.FromErr(err)
	}

	// Set first full snapshot
	firstFullSnapshot, err := toSnapshotWindow(slaDomain.FirstFullBackupWindows)
	if err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyFirstFullSnapshot, firstFullSnapshot); err != nil {
		return diag.FromErr(err)
	}

	// Set replication spec - transform the replication specs
	var replicationSpecs []gqlsla.ReplicationSpec
	for _, spec := range slaDomain.ReplicationSpecs {
		var replicationPairs []gqlsla.ReplicationPair
		for _, pair := range spec.ReplicationPairs {
			replicationPairs = append(replicationPairs, gqlsla.ReplicationPair{
				SourceClusterID: pair.SourceCluster.ID,
				TargetClusterID: pair.TargetCluster.ID,
			})
		}

		replicationSpecs = append(replicationSpecs, gqlsla.ReplicationSpec{
			AWSRegion:   spec.AWSRegion,
			AWSAccount:  spec.AWS.AccountID,
			AzureRegion: spec.AzureRegion,
			RetentionDuration: &gqlsla.RetentionDuration{
				Duration: spec.RetentionDuration.Duration,
				Unit:     spec.RetentionDuration.Unit,
			},
			ReplicationPairs: replicationPairs,
		})
	}
	if err := d.Set(shared.KeyReplicationSpec, toReplicationSpec(replicationSpecs)); err != nil {
		return diag.FromErr(err)
	}

	// Set local retention
	if slaDomain.LocalRetentionLimit != nil {
		if err := d.Set(shared.KeyLocalRetention, toLocalRetention(&gqlsla.RetentionDuration{
			Duration: slaDomain.LocalRetentionLimit.Duration,
			Unit:     slaDomain.LocalRetentionLimit.Unit,
		})); err != nil {
			return diag.FromErr(err)
		}
	}

	d.SetId(slaDomain.ID.String())
	return nil
}
