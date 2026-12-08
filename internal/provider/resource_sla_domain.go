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
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
	gqlaws "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/regions/aws"
	gqlazure "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/regions/azure"
	gqlsla "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/sla"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/sla"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

const resourceSLADomainDescription = `
The ´rubrik_sla_domain´ resource is used to manage RSC global SLA Domains. SLA
Domain defines how you want to take snapshots of objects like virtual machines,
databases, SaaS apps and cloud objects. An SLA Domain can define frequency,
retention, archival and replication.

-> Enabling Instant Archive can increase bandwidth usage and archival storage
   requirements.

-> The hourly retention for snapshots of cloud-native workloads must be a
   multiple of 24.

-> For workloads backed up on a Rubrik cluster, snapshots are scheduled using
   the time zone of that Rubrik cluster. For workloads backed up in the cloud,
   snapshots are scheduled using the UTC time zone.

---

### Frequency

This defines when and how often snapshots are taken. This could be interval-based (days, hours, minutes) or calendar-based (a day of each month).

### Retention

This defines how long the snapshot is kept on the Rubrik cluster.

### Archival
Before You Start: To archive snapshots, make sure you’ve added archival locations.

To avoid early deletion fees, retain snapshots in cool tier archival locations for at least 30 days.

---
# Object types

## Active Directory
Active Directory protection supports a minimum of 4 hours SLA.

## Azure SQL Databases
Archival is mandatory and the backups will be instantly archived. Frequency and Retention apply to archived snapshots of the Azure SQL database.
Continuous backups for point-in-time recovery retentions is configured in ´azure_sql_database_config´.

## Azure SQL Managed Instance
Archival and Replication are not supported by Azure SQL Managed Instance.
Log backup for Azure SQL MI is configured in ´azure_sql_managed_instance_config´.

## Azure Blob Storage
Archival and Replication are not supported by Azure Blob Storage.
Backup location for scheduled snapshots is configured in ´azure_blob_config´.

## AWS RDS
Archival is only supported for PostgrSQL and Aurora PostgreSQL databases.
Continuous backups for point-in-time recovery retention is configured in ´aws_rds_config´. If you don't specify a continuous backup, AWS provides 1 day of continuous backup by default for Aurora databases, which you can change but you can’t disable.

## AWS S3
Archival and Replication are not supported by AWS S3. SLA Domains protecting AWS S3 cannot protect other object types.
Backup location(s) are configured in ´backup_location´.

## AWS DynamoDB
Replication is not supported by AWS DynamoDB.
Primary Backup Encryption KMS Key and Continuous backups for point-in-time recovery are configured in ´aws_dynamodb_config´. Continuous backups will be automatically enabled for your DynamoDB tables.
Disabling continuous backups or changing the retention period in your AWS console may lead to higher storage and consumption costs. To avoid this, keep continuous backups enabled in your AWS console.

## GCE Instance/Disk
Replication is not supported by GCE Instance/Disk.

## Okta
Archival and Replication are not supported by Okta.

## Microsoft 365
Archival and Replication are not supported by Microsoft 365.
M365 protection supports a minimum of 8 hours SLA (12 hours or more recomended).

## OLVM
Archival is not supported by OLVM.
`

func resourceSLADomain() *schema.Resource {
	return &schema.Resource{
		CreateContext: newSLADomainMutator("create"),
		ReadContext:   readSLADomain,
		UpdateContext: newSLADomainMutator("update"),
		DeleteContext: deleteSLADomain,
		CustomizeDiff: slaDomainCustomizeDiff,

		Timeouts: &schema.ResourceTimeout{
			Delete: schema.DefaultTimeout(10 * time.Minute),
		},

		Description: shared.Description(resourceSLADomainDescription),
		Importer: &schema.ResourceImporter{
			StateContext: importSLADomain,
		},
		Schema: map[string]*schema.Schema{
			shared.KeyID: {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "SLA Domain ID (UUID).",
			},
			shared.KeyApplyChangesToExistingSnapshots: {
				Type:        schema.TypeBool,
				Optional:    true,
				Description: "Apply changes to existing snapshots when updating the SLA domain.",
			},
			shared.KeyApplyChangesToNonPolicySnapshots: {
				Type:        schema.TypeBool,
				Optional:    true,
				Description: "Apply changes to non-policy snapshots when updating the SLA domain.",
			},
			shared.KeyArchival: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyArchivalLocationID: {
							Type:         schema.TypeString,
							Optional:     true,
							Computed:     true,
							Description:  "Archival location ID (UUID).",
							ValidateFunc: validation.IsUUID,
						},
						shared.KeyThreshold: {
							Type:     schema.TypeInt,
							Optional: true,
							Default:  0,
							Description: "Threshold specifies the time before archiving the snapshots at the " +
								"managing location. The archival location retains the snapshots according to the SLA " +
								"Domain schedule.",
							ValidateFunc: validation.IntAtLeast(0),
						},
						shared.KeyThresholdUnit: {
							Type:     schema.TypeString,
							Optional: true,
							Default:  string(gqlsla.Days),
							Description: "Threshold unit specifies the unit of `threshold`. Possible values are " +
								"`DAYS`, `WEEKS`, `MONTHS` and `YEARS`. Default value is `DAYS`.",
							ValidateFunc: validation.StringInSlice(gqlsla.AllRetentionUnitsAsStrings(), false),
						},
						shared.KeyArchivalLocationToClusterMapping: {
							Type: schema.TypeList,
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									shared.KeyClusterID: {
										Type:         schema.TypeString,
										Optional:     true,
										Computed:     true,
										Description:  "Cluster ID (UUID).",
										ValidateFunc: validation.IsUUID,
									},
									shared.KeyArchivalLocationID: {
										Type:         schema.TypeString,
										Required:     true,
										Description:  "Archival location ID (UUID).",
										ValidateFunc: validation.IsUUID,
									},
									shared.KeyClusterName: {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "Cluster name.",
									},
									shared.KeyName: {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "Archival location name.",
									},
								},
							},
							Optional:    true,
							Description: "Mapping between archival location and Rubrik cluster. Each mapping specifies which cluster should be used for archiving to a specific location.",
						},
						shared.KeyArchivalTiering: {
							Type: schema.TypeList,
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									shared.KeyInstantTiering: {
										Type:        schema.TypeBool,
										Optional:    true,
										Description: "Enable instant tiering to cold storage.",
									},
									shared.KeyMinAccessibleDurationInSeconds: {
										Type:         schema.TypeInt,
										Optional:     true,
										Description:  "Minimum duration in seconds that data must remain accessible before tiering.",
										ValidateFunc: validation.IntAtLeast(0),
									},
									shared.KeyColdStorageClass: {
										Type:     schema.TypeString,
										Optional: true,
										Description: "Cold storage class for tiering. Possible values are " +
											"`AZURE_ARCHIVE`, `AWS_GLACIER`, `AWS_GLACIER_DEEP_ARCHIVE`.",
										ValidateFunc: validation.StringInSlice([]string{
											string(gqlsla.ColdStorageClassAzureArchive),
											string(gqlsla.ColdStorageClassAWSGlacier),
											string(gqlsla.ColdStorageClassAWSGlacierDeepArchive),
										}, false),
									},
									shared.KeyTierExistingSnapshots: {
										Type:        schema.TypeBool,
										Optional:    true,
										Description: "Whether to tier existing snapshots to cold storage.",
									},
								},
							},
							MaxItems:    1,
							Optional:    true,
							Description: "Archival tiering specification for cold storage.",
						},
						shared.KeyFrequency: {
							Type: schema.TypeSet,
							Elem: &schema.Schema{
								Type: schema.TypeString,
								ValidateFunc: validation.StringInSlice([]string{
									string(gqlsla.Minute),
									string(gqlsla.Hours),
									string(gqlsla.Days),
									string(gqlsla.Weeks),
									string(gqlsla.Months),
									string(gqlsla.Quarters),
									string(gqlsla.Years),
								}, false),
							},
							Optional: true,
							Description: "Override which snapshot frequencies to archive. When not specified, " +
								"frequencies are derived from the snapshot schedule and will not be visible " +
								"in state. Use the rubrik_sla_domain data source to see the effective " +
								"frequencies. Possible values are `MINUTES`, `HOURS`, `DAYS`, `WEEKS`, " +
								"`MONTHS`, `QUARTERS`, `YEARS`.",
						},
					},
				},
				Optional: true,
				Description: "Archive snapshots to the specified archival location. Note, if `instant_archive` is " +
					"enabled, `threshold` and `threshold_unit` are ignored.",
			},
			shared.KeyAWSDynamoDBConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyKMSAlias: {
							Type:         schema.TypeString,
							Optional:     true,
							Description:  "KMS alias for primary backup. Ensure the specified KMS key exists in the respective regions of the DynamoDB tables this SLA will be applied to. Avoid deleting it, as it will be used for data decryption during archival and recovery.",
							ValidateFunc: validation.StringMatch(regexp.MustCompile(`^alias\/[a-zA-Z0-9:/_-]+$`), "KMS alias must be in the format `alias/<name>`"),
						},
					},
				},
				Optional: true,
				MaxItems: 1,
			},
			shared.KeyAWSRDSConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyLogRetention: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Log retention specifies for how long the backups are kept.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyLogRetentionUnit: {
							Type:     schema.TypeString,
							Optional: true,
							Default:  string(gqlsla.Days),
							Description: "Log retention unit specifies the unit of the `log_retention` field. " +
								"Possible values are `DAYS`, `WEEKS`, `MONTHS` and `YEARS`. Default is `DAYS`.",
							ValidateFunc: validation.StringInSlice([]string{
								string(gqlsla.Days),
								string(gqlsla.Weeks),
								string(gqlsla.Months),
								string(gqlsla.Years),
							}, false),
						},
					},
				},
				Optional: true,
				MaxItems: 1,
				Description: "AWS RDS continuous backups for point-in-time recovery. If continuous backup isn't " +
					"specified, AWS provides 1 day of continuous backup by default for Aurora databases, which can " +
					"be changed but not disable.",
			},
			shared.KeyAzureBlobConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyArchivalLocationID: {
							Type:         schema.TypeString,
							Required:     true,
							Description:  "Archival location ID (UUID).",
							ValidateFunc: validation.IsUUID,
						},
					},
				},
				Optional: true,
				MaxItems: 1,
				Description: "Azure Blob Storage backup location for scheduled snapshots. To avoid early deletion " +
					"fees, retain snapshots in cool tier archival locations for at least 30 days.",
			},
			shared.KeyAzureSQLDatabaseConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyLogRetention: {
							Type:     schema.TypeInt,
							Required: true,
							Description: "Log retention specifies for how long, in days, the continuous backups are " +
								"kept.",
							ValidateFunc: validation.IntBetween(1, 35),
						},
						shared.KeyLTRConfig: ltrConfigSchema(),
					},
				},
				Optional: true,
				MaxItems: 1,
				Description: "Azure SQL Database continuous backups for point-in-time recovery. Continuous " +
					"backups are stored in the source database. A V1 (Azure-managed) SLA also specifies " +
					"`ltr_config`; a V2 (Rubrik-managed) SLA omits it and specifies a backup location and " +
					"snapshot schedule. Note, the changes will be applied during the next maintenance window.",
			},
			shared.KeyAzureSQLManagedInstanceConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyLogRetention: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Log retention specifies for how long, in days, the log backups are kept.",
							ValidateFunc: validation.IntBetween(1, 35),
						},
						shared.KeyLTRConfig: ltrConfigSchema(),
					},
				},
				Optional: true,
				MaxItems: 1,
				Description: "Azure SQL MI log backups. A V1 (Azure-managed) SLA also specifies `ltr_config`; a " +
					"V2 (Rubrik-managed) SLA omits it and specifies a backup location and snapshot schedule. " +
					"Note, the changes will be applied during the next maintenance window.",
			},
			shared.KeyBackupType: {
				Type:     schema.TypeString,
				Computed: true,
				Description: "Identifies which system manages the SLA's Azure SQL backups: `NATIVE` for a V1 " +
					"(Azure-managed / long-term retention) SLA, or the Rubrik-managed value for a V2 SLA. Read-only.",
			},
			shared.KeyVMwareVMConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyLogRetention: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Log retention specifies for how long, in seconds, the log backups are kept.",
							ValidateFunc: validation.IntAtLeast(1),
						},
					},
				},
				Optional:    true,
				MaxItems:    1,
				Description: "VMware vSphere VM log backups.",
			},
			shared.KeySapHanaConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyIncrementalFrequency: {
							Type:         schema.TypeInt,
							Optional:     true,
							Description:  "Incremental backup frequency.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyIncrementalFrequencyUnit: {
							Type:         schema.TypeString,
							Optional:     true,
							Default:      string(gqlsla.Days),
							Description:  "Incremental frequency unit. Possible values are `DAYS`, `WEEKS`, `MONTHS`, `YEARS`. Default is `DAYS`.",
							ValidateFunc: validation.StringInSlice(gqlsla.AllRetentionUnitsAsStrings(), false),
						},
						shared.KeyLogRetention: {
							Type:         schema.TypeInt,
							Optional:     true,
							Description:  "Log retention duration.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyLogRetentionUnit: {
							Type:         schema.TypeString,
							Optional:     true,
							Default:      string(gqlsla.Days),
							Description:  "Log retention unit. Possible values are `DAYS`, `WEEKS`, `MONTHS`, `YEARS`. Default is `DAYS`.",
							ValidateFunc: validation.StringInSlice(gqlsla.AllRetentionUnitsAsStrings(), false),
						},
						shared.KeyDifferentialFrequency: {
							Type:         schema.TypeInt,
							Optional:     true,
							Description:  "Differential backup frequency.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyDifferentialFrequencyUnit: {
							Type:         schema.TypeString,
							Optional:     true,
							Default:      string(gqlsla.Days),
							Description:  "Differential frequency unit. Possible values are `DAYS`, `WEEKS`, `MONTHS`, `YEARS`. Default is `DAYS`.",
							ValidateFunc: validation.StringInSlice(gqlsla.AllRetentionUnitsAsStrings(), false),
						},
						shared.KeyStorageSnapshotConfig: {
							Type: schema.TypeList,
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									shared.KeyFrequency: {
										Type:         schema.TypeInt,
										Required:     true,
										Description:  "Storage snapshot frequency.",
										ValidateFunc: validation.IntAtLeast(1),
									},
									shared.KeyFrequencyUnit: {
										Type:         schema.TypeString,
										Optional:     true,
										Default:      string(gqlsla.Days),
										Description:  "Frequency unit. Possible values are `DAYS`, `WEEKS`, `MONTHS`, `YEARS`. Default is `DAYS`.",
										ValidateFunc: validation.StringInSlice(gqlsla.AllRetentionUnitsAsStrings(), false),
									},
									shared.KeyRetention: {
										Type:         schema.TypeInt,
										Required:     true,
										Description:  "Storage snapshot retention.",
										ValidateFunc: validation.IntAtLeast(1),
									},
									shared.KeyRetentionUnit: {
										Type:         schema.TypeString,
										Optional:     true,
										Default:      string(gqlsla.Days),
										Description:  "Retention unit. Possible values are `DAYS`, `WEEKS`, `MONTHS`, `YEARS`. Default is `DAYS`.",
										ValidateFunc: validation.StringInSlice(gqlsla.AllRetentionUnitsAsStrings(), false),
									},
								},
							},
							Optional:    true,
							MaxItems:    1,
							Description: "SAP HANA storage snapshot configuration.",
						},
					},
				},
				Optional:    true,
				MaxItems:    1,
				Description: "SAP HANA database configuration.",
			},
			shared.KeyDB2Config: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyIncrementalFrequency: {
							Type:         schema.TypeInt,
							Optional:     true,
							Description:  "Incremental backup frequency.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyIncrementalFrequencyUnit: {
							Type:         schema.TypeString,
							Optional:     true,
							Default:      string(gqlsla.Days),
							Description:  "Incremental frequency unit. Possible values are `DAYS`, `WEEKS`, `MONTHS`, `YEARS`. Default is `DAYS`.",
							ValidateFunc: validation.StringInSlice(gqlsla.AllRetentionUnitsAsStrings(), false),
						},
						shared.KeyLogRetention: {
							Type:         schema.TypeInt,
							Optional:     true,
							Description:  "Log retention duration.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyLogRetentionUnit: {
							Type:         schema.TypeString,
							Optional:     true,
							Default:      string(gqlsla.Days),
							Description:  "Log retention unit. Possible values are `DAYS`, `WEEKS`, `MONTHS`, `YEARS`. Default is `DAYS`.",
							ValidateFunc: validation.StringInSlice(gqlsla.AllRetentionUnitsAsStrings(), false),
						},
						shared.KeyDifferentialFrequency: {
							Type:         schema.TypeInt,
							Optional:     true,
							Description:  "Differential backup frequency.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyDifferentialFrequencyUnit: {
							Type:         schema.TypeString,
							Optional:     true,
							Default:      string(gqlsla.Days),
							Description:  "Differential frequency unit. Possible values are `DAYS`, `WEEKS`, `MONTHS`, `YEARS`. Default is `DAYS`.",
							ValidateFunc: validation.StringInSlice(gqlsla.AllRetentionUnitsAsStrings(), false),
						},
						shared.KeyLogArchivalMethod: {
							Type:         schema.TypeString,
							Optional:     true,
							Default:      string(gqlsla.Db2LogArchivalMethod1),
							Description:  "Log archival method. Possible values are `LOGARCHMETH1`, `LOGARCHMETH2`. Default is `LOGARCHMETH1`.",
							ValidateFunc: validation.StringInSlice([]string{"LOGARCHMETH1", "LOGARCHMETH2"}, false),
						},
					},
				},
				Optional:    true,
				MaxItems:    1,
				Description: "Db2 database configuration.",
			},
			shared.KeyMSSQLConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyFrequency: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Log backup frequency.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyFrequencyUnit: {
							Type:         schema.TypeString,
							Optional:     true,
							Default:      string(gqlsla.Days),
							Description:  "Frequency unit. Possible values are `DAYS`, `WEEKS`, `MONTHS`, `YEARS`. Default is `DAYS`.",
							ValidateFunc: validation.StringInSlice(gqlsla.AllRetentionUnitsAsStrings(), false),
						},
						shared.KeyLogRetention: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Log retention duration.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyLogRetentionUnit: {
							Type:         schema.TypeString,
							Optional:     true,
							Default:      string(gqlsla.Days),
							Description:  "Log retention unit. Possible values are `DAYS`, `WEEKS`, `MONTHS`, `YEARS`. Default is `DAYS`.",
							ValidateFunc: validation.StringInSlice(gqlsla.AllRetentionUnitsAsStrings(), false),
						},
					},
				},
				Optional:    true,
				MaxItems:    1,
				Description: "SQL Server database configuration.",
			},
			shared.KeyOracleConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyFrequency: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Log backup frequency.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyFrequencyUnit: {
							Type:         schema.TypeString,
							Optional:     true,
							Default:      string(gqlsla.Days),
							Description:  "Frequency unit. Possible values are `DAYS`, `WEEKS`, `MONTHS`, `YEARS`. Default is `DAYS`.",
							ValidateFunc: validation.StringInSlice(gqlsla.AllRetentionUnitsAsStrings(), false),
						},
						shared.KeyLogRetention: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Log retention duration.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyLogRetentionUnit: {
							Type:         schema.TypeString,
							Optional:     true,
							Default:      string(gqlsla.Days),
							Description:  "Log retention unit. Possible values are `DAYS`, `WEEKS`, `MONTHS`, `YEARS`. Default is `DAYS`.",
							ValidateFunc: validation.StringInSlice(gqlsla.AllRetentionUnitsAsStrings(), false),
						},
						shared.KeyHostLogRetention: {
							Type:         schema.TypeInt,
							Optional:     true,
							Description:  "Host log retention duration for archived redo logs.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyHostLogRetentionUnit: {
							Type:         schema.TypeString,
							Optional:     true,
							Default:      string(gqlsla.Days),
							Description:  "Host log retention unit. Possible values are `MINUTES`, `HOURS`, `DAYS`, `WEEKS`, `MONTHS`, `YEARS`. Default is `DAYS`.",
							ValidateFunc: validation.StringInSlice(gqlsla.AllRetentionUnitsAsStrings(), false),
						},
						shared.KeyRetainArchiveLogsIndefinitely: {
							Type:          schema.TypeBool,
							Optional:      true,
							ConflictsWith: []string{shared.KeyOracleConfig + ".0." + shared.KeyHostLogRetention},
							Description:   "When true, Oracle archive logs are retained indefinitely on the host and never deleted. Mutually exclusive with `host_log_retention`.",
						},
					},
				},
				Optional:    true,
				MaxItems:    1,
				Description: "Oracle database configuration.",
			},
			shared.KeyMongoConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyFrequency: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Log backup frequency.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyFrequencyUnit: {
							Type:         schema.TypeString,
							Optional:     true,
							Default:      string(gqlsla.Days),
							Description:  "Frequency unit. Possible values are `DAYS`, `WEEKS`, `MONTHS`, `YEARS`. Default is `DAYS`.",
							ValidateFunc: validation.StringInSlice(gqlsla.AllRetentionUnitsAsStrings(), false),
						},
						shared.KeyRetention: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Log retention duration.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyRetentionUnit: {
							Type:         schema.TypeString,
							Optional:     true,
							Default:      string(gqlsla.Days),
							Description:  "Retention unit. Possible values are `DAYS`, `WEEKS`, `MONTHS`, `YEARS`. Default is `DAYS`.",
							ValidateFunc: validation.StringInSlice(gqlsla.AllRetentionUnitsAsStrings(), false),
						},
					},
				},
				Optional:    true,
				MaxItems:    1,
				Description: "MongoDB database configuration.",
			},
			shared.KeyManagedVolumeConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyLogRetention: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Log retention duration.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyLogRetentionUnit: {
							Type:         schema.TypeString,
							Optional:     true,
							Default:      string(gqlsla.Days),
							Description:  "Log retention unit. Possible values are `DAYS`, `WEEKS`, `MONTHS`, `YEARS`. Default is `DAYS`.",
							ValidateFunc: validation.StringInSlice(gqlsla.AllRetentionUnitsAsStrings(), false),
						},
					},
				},
				Optional:    true,
				MaxItems:    1,
				Description: "Managed Volume configuration.",
			},
			shared.KeyAzurePostgresFlexibleServerConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyBackupRetentionInDays: {
							Type:     schema.TypeInt,
							Required: true,
							Description: "Point-in-time restore retention, in days, that RSC enforces on the source " +
								"flexible server. Must be between 7 and 35. Omit the whole block to leave the " +
								"server's existing Azure-side retention untouched.",
							ValidateFunc: validation.IntBetween(7, 35),
						},
					},
				},
				Optional: true,
				MaxItems: 1,
				Description: "Azure Postgres Flexible Server configuration. Only valid when `object_types` is " +
					"exactly `AZURE_POSTGRES_FLEXIBLE_SERVER_OBJECT_TYPE`.",
			},
			shared.KeyPostgresDBClusterConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyLogRetention: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Log retention duration for Write-Ahead Logging (WAL) logs.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyLogRetentionUnit: {
							Type:         schema.TypeString,
							Optional:     true,
							Default:      string(gqlsla.Days),
							Description:  "Log retention unit. Possible values are `DAYS`, `WEEKS`, `MONTHS`, `YEARS`. Default is `DAYS`.",
							ValidateFunc: validation.StringInSlice(gqlsla.AllRetentionUnitsAsStrings(), false),
						},
					},
				},
				Optional:    true,
				MaxItems:    1,
				Description: "Postgres DB Cluster configuration.",
			},
			shared.KeyMySQLDBConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyFrequency: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Log backup frequency.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyFrequencyUnit: {
							Type:         schema.TypeString,
							Optional:     true,
							Default:      string(gqlsla.Days),
							Description:  "Frequency unit. Possible values are `DAYS`, `WEEKS`, `MONTHS`, `YEARS`. Default is `DAYS`.",
							ValidateFunc: validation.StringInSlice(gqlsla.AllRetentionUnitsAsStrings(), false),
						},
						shared.KeyRetention: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Log retention duration.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyRetentionUnit: {
							Type:         schema.TypeString,
							Optional:     true,
							Default:      string(gqlsla.Days),
							Description:  "Retention unit. Possible values are `DAYS`, `WEEKS`, `MONTHS`, `YEARS`. Default is `DAYS`.",
							ValidateFunc: validation.StringInSlice(gqlsla.AllRetentionUnitsAsStrings(), false),
						},
					},
				},
				Optional:    true,
				MaxItems:    1,
				Description: "MySQL database configuration.",
			},
			shared.KeyInformixConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyIncrementalFrequency: {
							Type:         schema.TypeInt,
							Optional:     true,
							Description:  "Incremental backup frequency.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyIncrementalFrequencyUnit: {
							Type:         schema.TypeString,
							Optional:     true,
							Default:      string(gqlsla.Days),
							Description:  "Incremental frequency unit. Possible values are `DAYS`, `WEEKS`, `MONTHS`, `YEARS`. Default is `DAYS`.",
							ValidateFunc: validation.StringInSlice(gqlsla.AllRetentionUnitsAsStrings(), false),
						},
						shared.KeyIncrementalRetention: {
							Type:         schema.TypeInt,
							Optional:     true,
							Description:  "Incremental backup retention duration.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyIncrementalRetentionUnit: {
							Type:         schema.TypeString,
							Optional:     true,
							Default:      string(gqlsla.Days),
							Description:  "Incremental retention unit. Possible values are `DAYS`, `WEEKS`, `MONTHS`, `YEARS`. Default is `DAYS`.",
							ValidateFunc: validation.StringInSlice(gqlsla.AllRetentionUnitsAsStrings(), false),
						},
						shared.KeyFrequency: {
							Type:         schema.TypeInt,
							Optional:     true,
							Description:  "Log backup frequency.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyFrequencyUnit: {
							Type:         schema.TypeString,
							Optional:     true,
							Default:      string(gqlsla.Days),
							Description:  "Frequency unit. Possible values are `DAYS`, `WEEKS`, `MONTHS`, `YEARS`. Default is `DAYS`.",
							ValidateFunc: validation.StringInSlice(gqlsla.AllRetentionUnitsAsStrings(), false),
						},
						shared.KeyRetention: {
							Type:         schema.TypeInt,
							Optional:     true,
							Description:  "Log retention duration.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyRetentionUnit: {
							Type:         schema.TypeString,
							Optional:     true,
							Default:      string(gqlsla.Days),
							Description:  "Retention unit. Possible values are `DAYS`, `WEEKS`, `MONTHS`, `YEARS`. Default is `DAYS`.",
							ValidateFunc: validation.StringInSlice(gqlsla.AllRetentionUnitsAsStrings(), false),
						},
					},
				},
				Optional:    true,
				MaxItems:    1,
				Description: "Informix database configuration.",
			},
			shared.KeyGCPCloudSQLConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyLogRetention: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Log retention duration.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyLogRetentionUnit: {
							Type:         schema.TypeString,
							Optional:     true,
							Default:      string(gqlsla.Days),
							Description:  "Log retention unit. Possible values are `DAYS`, `WEEKS`, `MONTHS`, `YEARS`. Default is `DAYS`.",
							ValidateFunc: validation.StringInSlice(gqlsla.AllRetentionUnitsAsStrings(), false),
						},
					},
				},
				Optional:    true,
				MaxItems:    1,
				Description: "GCP Cloud SQL configuration.",
			},
			shared.KeyNCDConfig: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyMinutelyBackupLocations: {
							Type: schema.TypeList,
							Elem: &schema.Schema{
								Type:         schema.TypeString,
								ValidateFunc: validation.IsUUID,
							},
							Optional:    true,
							Description: "Target location UUIDs for per-minute schedule backups.",
						},
						shared.KeyHourlyBackupLocations: {
							Type: schema.TypeList,
							Elem: &schema.Schema{
								Type:         schema.TypeString,
								ValidateFunc: validation.IsUUID,
							},
							Optional:    true,
							Description: "Target location UUIDs for hourly schedule backups.",
						},
						shared.KeyDailyBackupLocations: {
							Type: schema.TypeList,
							Elem: &schema.Schema{
								Type:         schema.TypeString,
								ValidateFunc: validation.IsUUID,
							},
							Optional:    true,
							Description: "Target location UUIDs for daily schedule backups.",
						},
						shared.KeyWeeklyBackupLocations: {
							Type: schema.TypeList,
							Elem: &schema.Schema{
								Type:         schema.TypeString,
								ValidateFunc: validation.IsUUID,
							},
							Optional:    true,
							Description: "Target location UUIDs for weekly schedule backups.",
						},
						shared.KeyMonthlyBackupLocations: {
							Type: schema.TypeList,
							Elem: &schema.Schema{
								Type:         schema.TypeString,
								ValidateFunc: validation.IsUUID,
							},
							Optional:    true,
							Description: "Target location UUIDs for monthly schedule backups.",
						},
						shared.KeyQuarterlyBackupLocations: {
							Type: schema.TypeList,
							Elem: &schema.Schema{
								Type:         schema.TypeString,
								ValidateFunc: validation.IsUUID,
							},
							Optional:    true,
							Description: "Target location UUIDs for quarterly schedule backups.",
						},
						shared.KeyYearlyBackupLocations: {
							Type: schema.TypeList,
							Elem: &schema.Schema{
								Type:         schema.TypeString,
								ValidateFunc: validation.IsUUID,
							},
							Optional:    true,
							Description: "Target location UUIDs for yearly schedule backups.",
						},
					},
				},
				Optional:    true,
				MaxItems:    1,
				Description: "NAS Cloud Direct configuration.",
			},
			shared.KeyBackupLocation: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyArchivalGroupID: {
							Type:         schema.TypeString,
							Required:     true,
							Description:  "Archival group ID (UUID).",
							ValidateFunc: validation.IsUUID,
						},
					},
				},
				Optional: true,
			},
			shared.KeyDailySchedule: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyFrequency: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Frequency in days.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyRetention: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Retention specifies for how long the snapshots are kept.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyRetentionUnit: {
							Type:     schema.TypeString,
							Optional: true,
							Default:  string(gqlsla.Days),
							Description: "Retention unit specifies the unit of the `retention` field. Possible " +
								"values are `DAYS`, `WEEKS` and `MONTHS`. Default is `DAYS`.",
							ValidateFunc: validation.StringInSlice([]string{
								string(gqlsla.Days),
								string(gqlsla.Weeks),
								string(gqlsla.Months),
							}, false),
						},
					},
				},
				Optional: true,
				AtLeastOneOf: []string{
					shared.KeyHourlySchedule,
					shared.KeyMinuteSchedule,
					shared.KeyMonthlySchedule,
					shared.KeyQuarterlySchedule,
					shared.KeyWeeklySchedule,
					shared.KeyYearlySchedule,
					shared.KeyAWSRDSConfig,                  // For AWS RDS, snapshot frequency is optional.
					shared.KeyAzureSQLDatabaseConfig,        // V1 (Azure-managed) Azure SQL DB SLAs may omit the schedule.
					shared.KeyAzureSQLManagedInstanceConfig, // V1 (Azure-managed) Azure SQL MI SLAs may omit the schedule.
				},
				MaxItems:    1,
				Description: "Take snapshots with frequency specified in days.",
			},
			shared.KeyDescription: {
				Type:         schema.TypeString,
				Optional:     true,
				Description:  "SLA Domain description.",
				ValidateFunc: validation.StringIsNotWhiteSpace,
			},
			shared.KeyFirstFullSnapshot: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyDuration: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Duration of snapshot window in hours.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyStartAt: {
							Type:     schema.TypeString,
							Required: true,
							Description: "Start of the snapshot window. Should be given as `DAY, HH:MM`, e.g: " +
								"`Mon, 15:30`.",
							ValidateFunc: validateStartAt(true),
						},
					},
				},
				Optional: true,
				Description: "Specifies the snapshot window where the first full snapshot will be taken. If not " +
					"specified it will be at first opportunity.",
			},
			shared.KeyHourlySchedule: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyFrequency: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Frequency in hours.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyRetention: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Retention specifies for how long the snapshots are kept.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyRetentionUnit: {
							Type:     schema.TypeString,
							Optional: true,
							Default:  string(gqlsla.Days),
							Description: "Retention unit specifies the unit of the `retention` field. Possible " +
								"values are `HOURS`, `DAYS`, `WEEKS` and `MONTHS`. Default value is `DAYS`.",
							ValidateFunc: validation.StringInSlice([]string{
								string(gqlsla.Hours),
								string(gqlsla.Days),
								string(gqlsla.Weeks),
								string(gqlsla.Months),
							}, false),
						},
					},
				},
				Optional: true,
				AtLeastOneOf: []string{
					shared.KeyDailySchedule,
					shared.KeyMinuteSchedule,
					shared.KeyMonthlySchedule,
					shared.KeyQuarterlySchedule,
					shared.KeyWeeklySchedule,
					shared.KeyYearlySchedule,
					shared.KeyAWSRDSConfig,                  // For AWS RDS, snapshot frequency is optional.
					shared.KeyAzureSQLDatabaseConfig,        // V1 (Azure-managed) Azure SQL DB SLAs may omit the schedule.
					shared.KeyAzureSQLManagedInstanceConfig, // V1 (Azure-managed) Azure SQL MI SLAs may omit the schedule.
				},
				MaxItems:    1,
				Description: "Take snapshots with frequency specified in hours.",
			},
			shared.KeyMinuteSchedule: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyFrequency: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Frequency in minutes.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyRetention: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Retention specifies for how long the snapshots are kept.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyRetentionUnit: {
							Type:     schema.TypeString,
							Optional: true,
							Default:  string(gqlsla.Days),
							Description: "Retention unit specifies the unit of the `retention` field. Possible " +
								"values are `HOURS`, `DAYS` and `WEEKS`. Default value is `DAYS`.",
							ValidateFunc: validation.StringInSlice([]string{
								string(gqlsla.Hours),
								string(gqlsla.Days),
								string(gqlsla.Weeks),
							}, false),
						},
					},
				},
				Optional: true,
				AtLeastOneOf: []string{
					shared.KeyDailySchedule,
					shared.KeyHourlySchedule,
					shared.KeyMonthlySchedule,
					shared.KeyQuarterlySchedule,
					shared.KeyWeeklySchedule,
					shared.KeyYearlySchedule,
					shared.KeyAWSRDSConfig,                  // For AWS RDS, snapshot frequency is optional.
					shared.KeyAzureSQLDatabaseConfig,        // V1 (Azure-managed) Azure SQL DB SLAs may omit the schedule.
					shared.KeyAzureSQLManagedInstanceConfig, // V1 (Azure-managed) Azure SQL MI SLAs may omit the schedule.
				},
				MaxItems:    1,
				Description: "Take snapshots with frequency specified in minutes.",
			},
			shared.KeyMonthlySchedule: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyDayOfMonth: {
							Type:        schema.TypeString,
							Required:    true,
							Description: "Day of month. Possible values are `FIRST_DAY`, `FIFTEENTH` and `LAST_DAY`.",
							ValidateFunc: validation.StringInSlice([]string{
								gqlsla.FirstDay,
								string(gqlsla.FifteenthDay),
								gqlsla.LastDay,
							}, false),
						},
						shared.KeyFrequency: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Frequency in months.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyRetention: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Retention specifies for how long the snapshots are kept.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyRetentionUnit: {
							Type:     schema.TypeString,
							Required: true,
							Description: "Retention unit specifies the unit of `retention`. Possible values are " +
								"`MINUTE`, `HOURS`, `DAYS`, `WEEKS`, `MONTHS`, `QUARTERS` and `YEARS`.",
							ValidateFunc: validation.StringInSlice([]string{
								string(gqlsla.Minute),
								string(gqlsla.Hours),
								string(gqlsla.Days),
								string(gqlsla.Weeks),
								string(gqlsla.Months),
								string(gqlsla.Quarters),
								string(gqlsla.Years),
							}, false),
						},
					},
				},
				Optional: true,
				AtLeastOneOf: []string{
					shared.KeyDailySchedule,
					shared.KeyHourlySchedule,
					shared.KeyMinuteSchedule,
					shared.KeyQuarterlySchedule,
					shared.KeyWeeklySchedule,
					shared.KeyYearlySchedule,
					shared.KeyAWSRDSConfig,                  // For AWS RDS, snapshot frequency is optional.
					shared.KeyAzureSQLDatabaseConfig,        // V1 (Azure-managed) Azure SQL DB SLAs may omit the schedule.
					shared.KeyAzureSQLManagedInstanceConfig, // V1 (Azure-managed) Azure SQL MI SLAs may omit the schedule.
				},
				MaxItems:    1,
				Description: "Take snapshots with frequency specified in months.",
			},
			shared.KeyName: {
				Type:         schema.TypeString,
				Required:     true,
				Description:  "SLA Domain name.",
				ValidateFunc: validation.StringIsNotWhiteSpace,
			},
			shared.KeyObjectTypes: {
				Type: schema.TypeSet,
				Elem: &schema.Schema{
					Type:         schema.TypeString,
					ValidateFunc: validation.StringInSlice(gqlsla.AllObjectTypesAsStrings(), false),
				},
				Required: true,
				Description: "Object types which can be protected by the SLA Domain. Possible values are " +
					"`ACTIVE_DIRECTORY_OBJECT_TYPE`, `ATLASSIAN_JIRA_OBJECT_TYPE`, `AWS_CONFIG_OBJECT_TYPE`, `AWS_DYNAMODB_OBJECT_TYPE`, `AWS_EC2_EBS_OBJECT_TYPE`, `AWS_RDS_OBJECT_TYPE`, `AWS_S3_OBJECT_TYPE`, " +
					"`AZURE_AD_OBJECT_TYPE`, `AZURE_BLOB_OBJECT_TYPE`, `AZURE_DEVOPS_OBJECT_TYPE`, `AZURE_OBJECT_TYPE`, `AZURE_POSTGRES_FLEXIBLE_SERVER_OBJECT_TYPE`, " +
					"`AZURE_SQL_DATABASE_OBJECT_TYPE`, `AZURE_SQL_MANAGED_INSTANCE_OBJECT_TYPE`, " +
					"`CASSANDRA_OBJECT_TYPE`, `D365_OBJECT_TYPE`, `DB2_OBJECT_TYPE`, `EXCHANGE_OBJECT_TYPE`, `FILESET_OBJECT_TYPE`, `GCP_BIGQUERY_OBJECT_TYPE`, `GCP_CLOUD_SQL_OBJECT_TYPE`, `GCP_OBJECT_TYPE`, " +
					"`GOOGLE_WORKSPACE_OBJECT_TYPE`, `HYPERV_OBJECT_TYPE`, `INFORMIX_INSTANCE_OBJECT_TYPE`, `K8S_OBJECT_TYPE`, `KUPR_OBJECT_TYPE`, " +
					"`M365_BACKUP_STORAGE_OBJECT_TYPE`, `MANAGED_VOLUME_OBJECT_TYPE`, `MONGO_OBJECT_TYPE`, `MONGODB_OBJECT_TYPE`, `MSSQL_OBJECT_TYPE`, `MYSQLDB_OBJECT_TYPE`, " +
					"`NAS_OBJECT_TYPE`, `NCD_OBJECT_TYPE`, `NUTANIX_OBJECT_TYPE`, `O365_OBJECT_TYPE`, `OKTA_OBJECT_TYPE`, `OLVM_OBJECT_TYPE`, `OPENSTACK_OBJECT_TYPE`, " +
					"`ORACLE_OBJECT_TYPE`, `POSTGRES_DB_CLUSTER_OBJECT_TYPE`, `PROXMOX_OBJECT_TYPE`, `SALESFORCE_OBJECT_TYPE`, `SAP_HANA_OBJECT_TYPE`, " +
					"`SNAPMIRROR_CLOUD_OBJECT_TYPE`, `VCD_OBJECT_TYPE`, `VOLUME_GROUP_OBJECT_TYPE`, and `VSPHERE_OBJECT_TYPE`.",
			},
			shared.KeyQuarterlySchedule: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyDayOfQuarter: {
							Type:        schema.TypeString,
							Required:    true,
							Description: "Day of quarter. Possible values are `FIRST_DAY` and `LAST_DAY`.",
							ValidateFunc: validation.StringInSlice([]string{
								gqlsla.FirstDay,
								gqlsla.LastDay,
							}, false),
						},
						shared.KeyFrequency: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Frequency in quarters.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyQuarterStartMonth: {
							Type:     schema.TypeString,
							Required: true,
							Description: "Quarter start month. Possible values are `JANUARY`, `FEBRUARY`, " +
								"`MARCH`, `APRIL`, `MAY`, `JUNE`, `JULY`, `AUGUST`, `SEPTEMBER`, `OCTOBER`, " +
								"`NOVEMBER` and `DECEMBER`.",
							ValidateFunc: validation.StringInSlice([]string{
								string(gqlsla.January),
								string(gqlsla.February),
								string(gqlsla.March),
								string(gqlsla.April),
								string(gqlsla.May),
								string(gqlsla.June),
								string(gqlsla.July),
								string(gqlsla.August),
								string(gqlsla.September),
								string(gqlsla.October),
								string(gqlsla.November),
								string(gqlsla.December),
							}, false),
						},
						shared.KeyRetention: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Retention specifies for how long the snapshots are kept.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyRetentionUnit: {
							Type:     schema.TypeString,
							Required: true,
							Description: "Retention unit specifies the unit of `retention`. Possible values are " +
								"`MINUTE`, `HOURS`, `DAYS`, `WEEKS`, `MONTHS`, `QUARTERS` and `YEARS`.",
							ValidateFunc: validation.StringInSlice([]string{
								string(gqlsla.Minute),
								string(gqlsla.Hours),
								string(gqlsla.Days),
								string(gqlsla.Weeks),
								string(gqlsla.Months),
								string(gqlsla.Quarters),
								string(gqlsla.Years),
							}, false),
						},
					},
				},
				Optional: true,
				AtLeastOneOf: []string{
					shared.KeyDailySchedule,
					shared.KeyHourlySchedule,
					shared.KeyMinuteSchedule,
					shared.KeyMonthlySchedule,
					shared.KeyWeeklySchedule,
					shared.KeyYearlySchedule,
					shared.KeyAWSRDSConfig,                  // For AWS RDS, snapshot frequency is optional.
					shared.KeyAzureSQLDatabaseConfig,        // V1 (Azure-managed) Azure SQL DB SLAs may omit the schedule.
					shared.KeyAzureSQLManagedInstanceConfig, // V1 (Azure-managed) Azure SQL MI SLAs may omit the schedule.
				},
				MaxItems:    1,
				Description: "Take snapshots with frequency specified in quarters.",
			},
			shared.KeyReplicationSpec: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyAWSRegion: {
							Type:     schema.TypeString,
							Optional: true,
							Description: "AWS region to replicate to. Should be specified in the standard AWS " +
								"style, e.g. `us-west-2`.",
							ValidateFunc: validation.StringInSlice(gqlaws.AllRegionNames(), false),
						},
						shared.KeyAWSCrossAccount: {
							Type:        schema.TypeString,
							Optional:    true,
							Description: "Replication targetRSC cloud account ID) for cross account replication. Set to empyt string for same account replication.",
						},
						shared.KeyAzureRegion: {
							Type:     schema.TypeString,
							Optional: true,
							Description: "Azure region to replicate to. Should be specified in the standard " +
								"Azure style, e.g. `eastus`.",
							ValidateFunc: validation.StringInSlice(gqlazure.AllRegionNames(), false),
						},
						shared.KeyReplicationPair: {
							Type: schema.TypeList,
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									shared.KeySourceCluster: {
										Type:         schema.TypeString,
										Required:     true,
										Description:  "Source cluster ID (UUID).",
										ValidateFunc: validation.IsUUID,
									},
									shared.KeyTargetCluster: {
										Type:         schema.TypeString,
										Required:     true,
										Description:  "Target cluster ID (UUID).",
										ValidateFunc: validation.IsUUID,
									},
								},
							},
							Optional:    true,
							Description: "Replication pairs specifying source and target clusters.",
						},
						shared.KeyRetention: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Retention specifies for how long the snapshots are kept.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyRetentionUnit: {
							Type:     schema.TypeString,
							Required: true,
							Description: "Retention unit specifies the unit of `retention`. Possible values are " +
								"`DAYS`, `WEEKS`, `MONTHS`, `QUARTERS` and `YEARS`.",
							ValidateFunc: validation.StringInSlice([]string{
								string(gqlsla.Days),
								string(gqlsla.Weeks),
								string(gqlsla.Months),
								string(gqlsla.Quarters),
								string(gqlsla.Years),
							}, false),
						},
						shared.KeyLocalRetention: {
							Type:     schema.TypeList,
							Optional: true,
							MaxItems: 1,
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									shared.KeyRetention: {
										Type:         schema.TypeInt,
										Required:     true,
										Description:  "Local retention on replication target specifies for how long the snapshots are kept on the replication target before being archived.",
										ValidateFunc: validation.IntAtLeast(1),
									},
									shared.KeyRetentionUnit: {
										Type:        schema.TypeString,
										Required:    true,
										Description: "Local retention unit. Possible values are `DAYS`, `WEEKS`, `MONTHS`, `QUARTERS` and `YEARS`.",
										ValidateFunc: validation.StringInSlice([]string{
											string(gqlsla.Days),
											string(gqlsla.Weeks),
											string(gqlsla.Months),
											string(gqlsla.Quarters),
											string(gqlsla.Years),
										}, false),
									},
								},
							},
							Description: "Local retention on replication target.",
						},
						shared.KeyCascadingArchival: {
							Type: schema.TypeList,
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									shared.KeyArchivalLocationID: {
										Type:         schema.TypeString,
										Required:     true,
										Description:  "Archival location ID (UUID) for cascading archival.",
										ValidateFunc: validation.IsUUID,
									},
									shared.KeyArchivalThreshold: {
										Type:         schema.TypeInt,
										Optional:     true,
										Description:  "Archival threshold specifies when to archive replicated snapshots.",
										ValidateFunc: validation.IntAtLeast(1),
									},
									shared.KeyArchivalThresholdUnit: {
										Type:     schema.TypeString,
										Optional: true,
										Description: "Archival threshold unit. Possible values are " +
											"`DAYS`, `WEEKS`, `MONTHS`, `QUARTERS` and `YEARS`.",
										ValidateFunc: validation.StringInSlice([]string{
											string(gqlsla.Days),
											string(gqlsla.Weeks),
											string(gqlsla.Months),
											string(gqlsla.Quarters),
											string(gqlsla.Years),
										}, false),
									},
									shared.KeyArchivalTiering: {
										Type: schema.TypeList,
										Elem: &schema.Resource{
											Schema: map[string]*schema.Schema{
												shared.KeyInstantTiering: {
													Type:        schema.TypeBool,
													Optional:    true,
													Description: "Enable instant tiering to cold storage.",
												},
												shared.KeyMinAccessibleDurationInSeconds: {
													Type:         schema.TypeInt,
													Optional:     true,
													Description:  "Minimum duration in seconds that data must remain accessible before tiering.",
													ValidateFunc: validation.IntAtLeast(0),
												},
												shared.KeyColdStorageClass: {
													Type:     schema.TypeString,
													Optional: true,
													Description: "Cold storage class for tiering. Possible values are " +
														"`AZURE_ARCHIVE`, `AWS_GLACIER`, `AWS_GLACIER_DEEP_ARCHIVE`.",
													ValidateFunc: validation.StringInSlice([]string{
														string(gqlsla.ColdStorageClassAzureArchive),
														string(gqlsla.ColdStorageClassAWSGlacier),
														string(gqlsla.ColdStorageClassAWSGlacierDeepArchive),
													}, false),
												},
												shared.KeyTierExistingSnapshots: {
													Type:        schema.TypeBool,
													Optional:    true,
													Description: "Whether to tier existing snapshots to cold storage.",
												},
											},
										},
										MaxItems:    1,
										Optional:    true,
										Description: "Archival tiering specification for cold storage.",
									},
									shared.KeyFrequency: {
										Type: schema.TypeSet,
										Elem: &schema.Schema{
											Type: schema.TypeString,
											ValidateFunc: validation.StringInSlice([]string{
												string(gqlsla.Minute),
												string(gqlsla.Hours),
												string(gqlsla.Days),
												string(gqlsla.Weeks),
												string(gqlsla.Months),
												string(gqlsla.Quarters),
												string(gqlsla.Years),
											}, false),
										},
										Optional:    true,
										Description: "Frequencies for cascading archival. Possible values are `MINUTE`, `HOURS`, `DAYS`, `WEEKS`, `MONTHS`, `QUARTERS`, `YEARS`.",
									},
								},
							},
							Optional:    true,
							Description: "Cascading archival specifications for replication.",
						},
					},
				},
				Optional:    true,
				Description: "Replication specification for the SLA Domain. ",
			},
			shared.KeyRetentionLock: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyMode: {
							Type:        schema.TypeString,
							Required:    true,
							Description: "Retention lock mode. Possible values are `COMPLIANCE` and `GOVERNANCE`.",
							ValidateFunc: validation.StringInSlice([]string{
								string(gqlsla.Compliance),
								string(gqlsla.Protection),
							}, false),
						},
						shared.KeyRetentionLockComplianceAcknowledgment: {
							Type:     schema.TypeBool,
							Optional: true,
							Description: "Acknowledgment that snapshots protected under compliance mode cannot be deleted " +
								"before the scheduled expiry date. This field must be set to `true` when using `COMPLIANCE` mode. " +
								"Compliance mode is recommended to meet regulations and governance mode is recommended to only " +
								"protect data. Default value is `false`.\n\n" +
								"!> **Warning:** Snapshots protected under compliance mode cannot be deleted before the scheduled expiry date.",
						},
					},
				},
				Optional: true,
				MaxItems: 1,
				Description: "Enable retention lock. Retention lock prevents data from being accidentally or " +
					"maliciously modified or deleted during the retention period",
			},
			shared.KeySnapshotWindow: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyDuration: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Duration of the snapshot window in hours.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyStartAt: {
							Type:     schema.TypeString,
							Required: true,
							Description: "Start of the snapshot window. Should be given as `HH:MM`, e.g: " +
								"`15:30`.",
							// Snapshot windows with day of week are accepted by the API but not used by RSC
							// causing inaccurate diffs if allowed.
							ValidateFunc: validateStartAt(false),
						},
					},
				},
				Optional:    true,
				Description: "Specifies an optional snapshot window.",
			},
			shared.KeyLocalRetention: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyRetention: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Retention specifies for how long the snapshots are kept.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyRetentionUnit: {
							Type:     schema.TypeString,
							Optional: true,
							Default:  string(gqlsla.Days),
							Description: "Retention unit specifies the unit of `retention`. Possible values are " +
								"`MINUTE`, `HOURS`, `DAYS`, `WEEKS`, `MONTHS`, `QUARTERS` and `YEARS`.",
							ValidateFunc: validation.StringInSlice([]string{
								string(gqlsla.Minute),
								string(gqlsla.Hours),
								string(gqlsla.Days),
								string(gqlsla.Weeks),
								string(gqlsla.Months),
								string(gqlsla.Quarters),
								string(gqlsla.Years),
							}, false),
						},
					},
				},
				Optional:    true,
				MaxItems:    1,
				Description: "",
			},
			shared.KeyWeeklySchedule: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyDayOfWeek: {
							Type:     schema.TypeString,
							Optional: true,
							Description: "Day of week. Possible values are `MONDAY`, `TUESDAY`, `WEDNESDAY`, " +
								"`THURSDAY`, `FRIDAY`, `SATURDAY` and `SUNDAY`. " +
								"Note: For M365 Backup Storage SLAs, this field should be omitted.",
							ValidateFunc: validation.StringInSlice([]string{
								string(gqlsla.Monday),
								string(gqlsla.Tuesday),
								string(gqlsla.Wednesday),
								string(gqlsla.Thursday),
								string(gqlsla.Friday),
								string(gqlsla.Saturday),
								string(gqlsla.Sunday),
							}, false),
						},
						shared.KeyFrequency: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Frequency in weeks.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyRetention: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Retention specifies for how long the snapshots are kept.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyRetentionUnit: {
							Type:     schema.TypeString,
							Required: true,
							Description: "Retention unit specifies the unit of `retention`. Possible values are " +
								"`MINUTE`, `HOURS`, `DAYS`, `WEEKS`, `MONTHS`, `QUARTERS` and `YEARS`.",
							ValidateFunc: validation.StringInSlice([]string{
								string(gqlsla.Minute),
								string(gqlsla.Hours),
								string(gqlsla.Days),
								string(gqlsla.Weeks),
								string(gqlsla.Months),
								string(gqlsla.Quarters),
								string(gqlsla.Years),
							}, false),
						},
					},
				},
				Optional: true,
				AtLeastOneOf: []string{
					shared.KeyDailySchedule,
					shared.KeyHourlySchedule,
					shared.KeyMinuteSchedule,
					shared.KeyMonthlySchedule,
					shared.KeyQuarterlySchedule,
					shared.KeyYearlySchedule,
					shared.KeyAWSRDSConfig,                  // For AWS RDS, snapshot frequency is optional.
					shared.KeyAzureSQLDatabaseConfig,        // V1 (Azure-managed) Azure SQL DB SLAs may omit the schedule.
					shared.KeyAzureSQLManagedInstanceConfig, // V1 (Azure-managed) Azure SQL MI SLAs may omit the schedule.
				},
				MaxItems:    1,
				Description: "Take snapshots with frequency specified in weeks.",
			},
			shared.KeyYearlySchedule: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyDayOfYear: {
							Type:         schema.TypeString,
							Required:     true,
							Description:  "Day of year. Possible values are `FIRST_DAY` and `LAST_DAY`.",
							ValidateFunc: validation.StringInSlice([]string{"FIRST_DAY", "LAST_DAY"}, false),
						},
						shared.KeyFrequency: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Frequency (years).",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyRetention: {
							Type:         schema.TypeInt,
							Required:     true,
							Description:  "Retention specifies for how long the snapshots are kept.",
							ValidateFunc: validation.IntAtLeast(1),
						},
						shared.KeyRetentionUnit: {
							Type:     schema.TypeString,
							Required: true,
							Description: "Retention unit specifies the unit of `retention`. Possible values are " +
								"`MINUTE`, `HOURS`, `DAYS`, `WEEKS`, `MONTHS`, `QUARTERS` and `YEARS`.",
							ValidateFunc: validation.StringInSlice([]string{
								string(gqlsla.Minute),
								string(gqlsla.Hours),
								string(gqlsla.Days),
								string(gqlsla.Weeks),
								string(gqlsla.Months),
								string(gqlsla.Quarters),
								string(gqlsla.Years),
							}, false),
						},
						shared.KeyYearStartMonth: {
							Type:     schema.TypeString,
							Required: true,
							Description: "Year start month. Possible values are `JANUARY`, `FEBRUARY`, " +
								"`MARCH`, `APRIL`, `MAY`, `JUNE`, `JULY`, `AUGUST`, `SEPTEMBER`, `OCTOBER`, " +
								"`NOVEMBER` and `DECEMBER`.",
							ValidateFunc: validation.StringInSlice([]string{
								"JANUARY", "FEBRUARY", "MARCH", "APRIL", "MAY", "JUNE", "JULY", "AUGUST", "SEPTEMBER",
								"OCTOBER", "NOVEMBER", "DECEMBER",
							}, false),
						},
					},
				},
				Optional: true,
				ForceNew: true,
				AtLeastOneOf: []string{
					shared.KeyDailySchedule,
					shared.KeyHourlySchedule,
					shared.KeyMinuteSchedule,
					shared.KeyMonthlySchedule,
					shared.KeyQuarterlySchedule,
					shared.KeyWeeklySchedule,
					shared.KeyAWSRDSConfig,                  // For AWS RDS, snapshot frequency is optional.
					shared.KeyAzureSQLDatabaseConfig,        // V1 (Azure-managed) Azure SQL DB SLAs may omit the schedule.
					shared.KeyAzureSQLManagedInstanceConfig, // V1 (Azure-managed) Azure SQL MI SLAs may omit the schedule.
				},
				MaxItems:    1,
				Description: "Take snapshots with frequency specified in years.",
			},
		},
	}
}

// fromArchival returns a slice of ArchivalSpec structs holding the archival
// configuration.
func fromArchival(d *schema.ResourceData, schedule gqlsla.SnapshotSchedule) ([]gqlsla.ArchivalSpec, error) {
	var archivalSpecs []gqlsla.ArchivalSpec
	for _, archival := range d.Get(shared.KeyArchival).([]any) {
		archival := archival.(map[string]any)

		var groupID uuid.UUID
		var err error
		if alID := archival[shared.KeyArchivalLocationID].(string); len(alID) > 0 {
			groupID, err = uuid.Parse(archival[shared.KeyArchivalLocationID].(string))
			if err != nil {
				return nil, fmt.Errorf("failed to parse %s: %s", shared.KeyArchivalLocationID, err)
			}
		}

		// Parse archival location to cluster mapping
		var mappings []gqlsla.ArchivalLocationToClusterMapping
		if mappingList, ok := archival[shared.KeyArchivalLocationToClusterMapping].([]any); ok {
			for _, m := range mappingList {
				mapping := m.(map[string]any)

				locationID, err := uuid.Parse(mapping[shared.KeyArchivalLocationID].(string))
				if err != nil {
					return nil, fmt.Errorf("failed to parse archival location ID in mapping: %s", err)
				}

				var clusterID uuid.UUID
				if clusterIDStr, ok := mapping[shared.KeyClusterID].(string); ok && clusterIDStr != "" {
					clusterID, err = uuid.Parse(clusterIDStr)
					if err != nil {
						return nil, fmt.Errorf("failed to parse cluster ID in mapping: %s", err)
					}
				}

				mappings = append(mappings, gqlsla.ArchivalLocationToClusterMapping{
					ClusterID:  clusterID,
					LocationID: locationID,
				})
			}
		}

		// Parse archival tiering
		var tieringSpec *gqlsla.ArchivalTieringSpec
		if tieringList, ok := archival[shared.KeyArchivalTiering].([]any); ok && len(tieringList) > 0 {
			tieringMap := tieringList[0].(map[string]any)
			tieringSpec = &gqlsla.ArchivalTieringSpec{
				InstantTiering:                 tieringMap[shared.KeyInstantTiering].(bool),
				MinAccessibleDurationInSeconds: int64(tieringMap[shared.KeyMinAccessibleDurationInSeconds].(int)),
				ColdStorageClass:               gqlsla.ColdStorageClass(tieringMap[shared.KeyColdStorageClass].(string)),
				TierExistingSnapshots:          tieringMap[shared.KeyTierExistingSnapshots].(bool),
			}
		}

		// Parse frequencies — use user-specified values if provided,
		// otherwise derive from the snapshot schedule.
		var frequencies []gqlsla.RetentionUnit
		if freqSet, ok := archival[shared.KeyFrequency].(*schema.Set); ok && freqSet.Len() > 0 {
			for _, freq := range freqSet.List() {
				frequencies = append(frequencies, gqlsla.RetentionUnit(freq.(string)))
			}
		} else {
			frequencies = frequenciesFromSchedule(schedule)
		}

		archivalSpecs = append(archivalSpecs, gqlsla.ArchivalSpec{
			GroupID:                          groupID,
			Frequencies:                      frequencies,
			Threshold:                        archival[shared.KeyThreshold].(int),
			ThresholdUnit:                    gqlsla.RetentionUnit(archival[shared.KeyThresholdUnit].(string)),
			ArchivalLocationToClusterMapping: mappings,
			ArchivalTieringSpec:              tieringSpec,
		})
	}

	return archivalSpecs, nil
}

// toArchival returns a slice holding the archival configuration.
func toArchival(domain gqlsla.Domain, existing []any) ([]any, error) {
	blocks := make(map[string]map[string]any)
	for _, spec := range domain.ArchivalSpecs {
		id := spec.StorageSetting.ID
		if blocks[id] != nil {
			return nil, fmt.Errorf("archival location %q used multiple times", id)
		}

		// Convert archival location to cluster mapping
		var mappings []any
		for _, mapping := range spec.ArchivalLocationToClusterMapping {
			mappings = append(mappings, map[string]any{
				shared.KeyClusterID:          mapping.Cluster.ID,
				shared.KeyClusterName:        mapping.Cluster.Name,
				shared.KeyArchivalLocationID: mapping.Location.ID,
				shared.KeyName:               mapping.Location.Name,
			})
		}

		block := map[string]any{
			shared.KeyArchivalLocationID:               id,
			shared.KeyThreshold:                        spec.Threshold,
			shared.KeyThresholdUnit:                    string(spec.ThresholdUnit),
			shared.KeyArchivalLocationToClusterMapping: mappings,
		}

		// Convert archival tiering spec
		if spec.ArchivalTieringSpec != nil {
			tieringMap := map[string]any{
				shared.KeyInstantTiering:                 spec.ArchivalTieringSpec.InstantTiering,
				shared.KeyMinAccessibleDurationInSeconds: spec.ArchivalTieringSpec.MinAccessibleDurationInSeconds,
				shared.KeyColdStorageClass:               spec.ArchivalTieringSpec.ColdStorageClass,
				shared.KeyTierExistingSnapshots:          spec.ArchivalTieringSpec.TierExistingSnapshots,
			}
			block[shared.KeyArchivalTiering] = []any{tieringMap}
		}

		if len(spec.Frequencies) > 0 {
			frequencies := &schema.Set{F: schema.HashString}
			for _, freq := range spec.Frequencies {
				frequencies.Add(string(freq))
			}
			block[shared.KeyFrequency] = frequencies
		} else {
			block[shared.KeyFrequency] = nil
		}

		blocks[id] = block
	}

	// Preserve order from existing, then add new ones to the end.
	var sorted []any
	for _, old := range existing {
		id := old.(map[string]any)[shared.KeyArchivalLocationID].(string)
		if block, ok := blocks[id]; ok {
			sorted = append(sorted, block)
			delete(blocks, id)
		}
	}

	// Add remaining blocks in the order they appear in archivalSpecs.
	for _, spec := range domain.ArchivalSpecs {
		id := spec.StorageSetting.ID
		if _, ok := blocks[id]; !ok {
			continue
		}
		sorted = append(sorted, blocks[id])
	}
	return sorted, nil
}

// fromReplicationSpec returns a slice of ReplicationSpec structs holding the
// replication configuration.
func fromReplicationSpec(d *schema.ResourceData) ([]gqlsla.ReplicationSpec, error) {
	var replicationSpecs []gqlsla.ReplicationSpec
	for _, spec := range d.Get(shared.KeyReplicationSpec).([]any) {
		spec := spec.(map[string]any)

		retention := &gqlsla.RetentionDuration{
			Duration: spec[shared.KeyRetention].(int),
			Unit:     gqlsla.RetentionUnit(spec[shared.KeyRetentionUnit].(string)),
		}
		var awsRegion gqlaws.Region
		var awsCrossAccount string
		if name := spec[shared.KeyAWSRegion].(string); name != "" {
			awsRegion = gqlaws.RegionFromName(name)
			if awsRegion == gqlaws.RegionUnknown {
				return nil, fmt.Errorf("unknown AWS region: %s", name)
			}
			awsCrossAccount = spec[shared.KeyAWSCrossAccount].(string)
			if awsCrossAccount == "" {
				awsCrossAccount = "SAME"
			}

		}
		var azureRegion gqlazure.Region
		var azureCrossSubscription string
		if name := spec[shared.KeyAzureRegion].(string); name != "" {
			azureRegion = gqlazure.RegionFromName(name)
			if azureRegion == gqlazure.RegionUnknown {
				return nil, fmt.Errorf("unknown Azure region: %s", name)
			}
			azureCrossSubscription = "SAME"
		}

		// Parse replication pairs
		var replicationPairs []gqlsla.ReplicationPair
		if pairs, ok := spec[shared.KeyReplicationPair].([]any); ok {
			for _, pair := range pairs {
				pairMap := pair.(map[string]any)
				replicationPairs = append(replicationPairs, gqlsla.ReplicationPair{
					SourceClusterID: pairMap[shared.KeySourceCluster].(string),
					TargetClusterID: pairMap[shared.KeyTargetCluster].(string),
				})
			}
		}

		// Parse replication local retention
		var replicationLocalRetention *gqlsla.RetentionDuration
		if localRetentionList, ok := spec[shared.KeyLocalRetention].([]any); ok && len(localRetentionList) > 0 {
			localRetentionMap := localRetentionList[0].(map[string]any)
			replicationLocalRetention = &gqlsla.RetentionDuration{
				Duration: localRetentionMap[shared.KeyRetention].(int),
				Unit:     gqlsla.RetentionUnit(localRetentionMap[shared.KeyRetentionUnit].(string)),
			}
		}

		// Parse cascading archival specs
		var cascadingArchivalSpecs []gqlsla.CascadingArchivalSpec
		if cascadingArchival, ok := spec[shared.KeyCascadingArchival].([]any); ok {
			for _, ca := range cascadingArchival {
				caMap := ca.(map[string]any)

				archivalLocationID, err := uuid.Parse(caMap[shared.KeyArchivalLocationID].(string))
				if err != nil {
					return nil, fmt.Errorf("invalid archival location ID: %w", err)
				}

				cascadingSpec := gqlsla.CascadingArchivalSpec{}

				// Build archival location to cluster mapping for each target cluster
				// This is the recommended approach instead of using the deprecated ArchivalLocationID
				for _, pair := range replicationPairs {
					targetClusterID, err := uuid.Parse(pair.TargetClusterID)
					if err != nil {
						return nil, fmt.Errorf("invalid target cluster ID: %w", err)
					}
					cascadingSpec.ArchivalLocationToClusterMappings = append(
						cascadingSpec.ArchivalLocationToClusterMappings,
						gqlsla.ArchivalLocationToClusterMapping{
							ClusterID:  targetClusterID,
							LocationID: archivalLocationID,
						},
					)
				}

				// Parse archival threshold
				if threshold, ok := caMap[shared.KeyArchivalThreshold].(int); ok && threshold > 0 {
					cascadingSpec.ArchivalThreshold = &gqlsla.RetentionDuration{
						Duration: threshold,
						Unit:     gqlsla.RetentionUnit(caMap[shared.KeyArchivalThresholdUnit].(string)),
					}
				}

				// Parse archival tiering
				if tieringList, ok := caMap[shared.KeyArchivalTiering].([]any); ok && len(tieringList) > 0 {
					tieringMap := tieringList[0].(map[string]any)
					cascadingSpec.ArchivalTieringSpec = &gqlsla.ArchivalTieringSpec{
						InstantTiering:                 tieringMap[shared.KeyInstantTiering].(bool),
						MinAccessibleDurationInSeconds: int64(tieringMap[shared.KeyMinAccessibleDurationInSeconds].(int)),
						ColdStorageClass:               gqlsla.ColdStorageClass(tieringMap[shared.KeyColdStorageClass].(string)),
						TierExistingSnapshots:          tieringMap[shared.KeyTierExistingSnapshots].(bool),
					}
				}

				// Parse frequencies
				if freqSet, ok := caMap[shared.KeyFrequency].(*schema.Set); ok {
					for _, freq := range freqSet.List() {
						cascadingSpec.Frequencies = append(cascadingSpec.Frequencies, gqlsla.RetentionUnit(freq.(string)))
					}
				}

				cascadingArchivalSpecs = append(cascadingArchivalSpecs, cascadingSpec)
			}
		}

		replicationSpecs = append(replicationSpecs, gqlsla.ReplicationSpec{
			AWSRegion:                         awsRegion.ToRegionForReplicationEnum(),
			AWSAccount:                        awsCrossAccount,
			AzureRegion:                       azureRegion.ToRegionForReplicationEnum(),
			AzureSubscription:                 azureCrossSubscription,
			RetentionDuration:                 retention,
			ReplicationPairs:                  replicationPairs,
			ReplicationLocalRetentionDuration: replicationLocalRetention,
			CascadingArchivalSpecs:            cascadingArchivalSpecs,
		})
	}

	return replicationSpecs, nil
}

// toReplicationSpec returns a slice holding the replication configuration.
func toReplicationSpec(replicationSpecs []gqlsla.ReplicationSpec) []any {
	var replicationSpec []any
	for _, spec := range replicationSpecs {
		specMap := map[string]any{
			shared.KeyAWSRegion:       spec.AWSRegion.Name(),
			shared.KeyAWSCrossAccount: spec.AWSAccount,
			shared.KeyAzureRegion:     spec.AzureRegion.Name(),
			shared.KeyRetention:       spec.RetentionDuration.Duration,
			shared.KeyRetentionUnit:   spec.RetentionDuration.Unit,
		}

		var replicationPairs []any
		for _, pair := range spec.ReplicationPairs {
			replicationPairs = append(replicationPairs, map[string]any{
				shared.KeySourceCluster: pair.SourceClusterID,
				shared.KeyTargetCluster: pair.TargetClusterID,
			})
		}
		specMap[shared.KeyReplicationPair] = replicationPairs

		// Add replication local retention (only if present)
		if spec.ReplicationLocalRetentionDuration != nil {
			localRetentionMap := map[string]any{
				shared.KeyRetention:     spec.ReplicationLocalRetentionDuration.Duration,
				shared.KeyRetentionUnit: spec.ReplicationLocalRetentionDuration.Unit,
			}
			specMap[shared.KeyLocalRetention] = []any{localRetentionMap}
		}

		// Add cascading archival specs (only if present)
		if len(spec.CascadingArchivalSpecs) > 0 {
			var cascadingArchival []any
			for _, ca := range spec.CascadingArchivalSpecs {
				caMap := map[string]any{}

				// Extract archival location ID from the mapping
				// The mapping should have the same location ID for all clusters
				if len(ca.ArchivalLocationToClusterMappings) > 0 {
					caMap[shared.KeyArchivalLocationID] = ca.ArchivalLocationToClusterMappings[0].LocationID.String()
					//lint:ignore SA1019 Fallback to deprecated field when reading in the else branch below.
				} else if alID := ca.ArchivalLocationID; alID != nil {
					// Fallback to deprecated field if mapping is not present
					caMap[shared.KeyArchivalLocationID] = alID.String()
				}

				if ca.ArchivalThreshold != nil {
					caMap[shared.KeyArchivalThreshold] = ca.ArchivalThreshold.Duration
					caMap[shared.KeyArchivalThresholdUnit] = ca.ArchivalThreshold.Unit
				}

				if ca.ArchivalTieringSpec != nil {
					tieringMap := map[string]any{
						shared.KeyInstantTiering:                 ca.ArchivalTieringSpec.InstantTiering,
						shared.KeyMinAccessibleDurationInSeconds: ca.ArchivalTieringSpec.MinAccessibleDurationInSeconds,
						shared.KeyColdStorageClass:               ca.ArchivalTieringSpec.ColdStorageClass,
						shared.KeyTierExistingSnapshots:          ca.ArchivalTieringSpec.TierExistingSnapshots,
					}
					caMap[shared.KeyArchivalTiering] = []any{tieringMap}
				}

				if len(ca.Frequencies) > 0 {
					frequencies := &schema.Set{F: schema.HashString}
					for _, freq := range ca.Frequencies {
						frequencies.Add(string(freq))
					}
					caMap[shared.KeyFrequency] = frequencies
				}

				cascadingArchival = append(cascadingArchival, caMap)
			}
			specMap[shared.KeyCascadingArchival] = cascadingArchival
		}

		replicationSpec = append(replicationSpec, specMap)
	}

	return replicationSpec
}

// fromSnapshotWindow returns a slice of BackupWindow structs holding the
// snapshot window configuration.
func fromSnapshotWindow(windows []any) ([]gqlsla.BackupWindow, error) {
	var snapshotWindows []gqlsla.BackupWindow
	for _, snapshotWindow := range windows {
		snapshotWindow := snapshotWindow.(map[string]any)

		// Parse start time, e.g. "Mon, 15:30" or "16:45".
		var day string
		var timeParts []string
		parts := strings.Split(snapshotWindow[shared.KeyStartAt].(string), ", ")
		switch len(parts) {
		case 1:
			// No day of week specified.
			timeParts = strings.Split(parts[0], ":")
		case 2:
			// Day of week specified.
			switch strings.ToUpper(parts[0]) {
			case "MON":
				day = "MONDAY"
			case "TUE":
				day = "TUESDAY"
			case "WED":
				day = "WEDNESDAY"
			case "THU":
				day = "THURSDAY"
			case "FRI":
				day = "FRIDAY"
			case "SAT":
				day = "SATURDAY"
			case "SUN":
				day = "SUNDAY"
			default:
				return nil, fmt.Errorf("invalid day of week for %s: %s", shared.KeyStartAt, snapshotWindow[shared.KeyStartAt].(string))
			}
			timeParts = strings.Split(parts[1], ":")
		default:
			return nil, fmt.Errorf("invalid format for %s: %s", shared.KeyStartAt, snapshotWindow[shared.KeyStartAt].(string))
		}

		if len(timeParts) != 2 {
			return nil, fmt.Errorf("invalid time format for %s: %s", shared.KeyStartAt, snapshotWindow[shared.KeyStartAt].(string))
		}
		h, err := strconv.Atoi(timeParts[0])
		if err != nil {
			return nil, fmt.Errorf("failed to parse hour for %s: %s", shared.KeyStartAt, err)
		}
		m, err := strconv.Atoi(timeParts[1])
		if err != nil {
			return nil, fmt.Errorf("failed to parse minute for %s: %s", shared.KeyStartAt, err)
		}

		snapshotWindows = append(snapshotWindows, gqlsla.BackupWindow{
			DurationInHours: snapshotWindow[shared.KeyDuration].(int),
			StartTime:       gqlsla.StartTime{DayOfWeek: gqlsla.DayOfWeek{Day: gqlsla.Day(day)}, Hour: h, Minute: m},
		})
	}

	return snapshotWindows, nil
}

// toSnapshotWindow returns a slice holding the snapshot window configuration.
func toSnapshotWindow(backupWindows []gqlsla.BackupWindow) ([]any, error) {
	var snapshotWindow []any
	for _, backupWindow := range backupWindows {
		startAt := fmt.Sprintf("%02d:%02d", backupWindow.StartTime.Hour, backupWindow.StartTime.Minute)
		if day := backupWindow.StartTime.DayOfWeek.Day; day != "" {
			wd, err := day.ToWeekday()
			if err != nil {
				return nil, err
			}
			startAt = wd.String()[:3] + ", " + startAt
		}
		snapshotWindow = append(snapshotWindow, map[string]any{
			shared.KeyDuration: backupWindow.DurationInHours,
			shared.KeyStartAt:  startAt,
		})
	}

	return snapshotWindow, nil
}

// fromLocalRetention returns a RetentionDuration struct holding the local
// retention configuration, or nil if local retention was not configured.
func fromLocalRetention(d *schema.ResourceData) *gqlsla.RetentionDuration {
	block, ok := d.GetOk(shared.KeyLocalRetention)
	if !ok {
		return nil
	}

	localRetention := block.([]any)[0].(map[string]any)
	return &gqlsla.RetentionDuration{
		Duration: localRetention[shared.KeyRetention].(int),
		Unit:     gqlsla.RetentionUnit(localRetention[shared.KeyRetentionUnit].(string)),
	}
}

// toLocalRetention returns a map holding the source retention configuration or
// nil if the RetentionDuration is nil.
func toLocalRetention(localRetention *gqlsla.RetentionDuration) []any {
	if localRetention == nil {
		return nil
	}
	return []any{map[string]any{
		shared.KeyRetention:     localRetention.Duration,
		shared.KeyRetentionUnit: string(localRetention.Unit),
	}}
}

// frequenciesFromSchedule returns the frequencies from the given snapshot
// schedule.
func frequenciesFromSchedule(schedule gqlsla.SnapshotSchedule) []gqlsla.RetentionUnit {
	var frequencies []gqlsla.RetentionUnit

	if schedule.Minute != nil {
		frequencies = append(frequencies, gqlsla.Minute)
	}
	if schedule.Hourly != nil {
		frequencies = append(frequencies, gqlsla.Hours)
	}
	if schedule.Daily != nil {
		frequencies = append(frequencies, gqlsla.Days)
	}
	if schedule.Weekly != nil {
		frequencies = append(frequencies, gqlsla.Weeks)
	}
	if schedule.Monthly != nil {
		frequencies = append(frequencies, gqlsla.Months)
	}
	if schedule.Quarterly != nil {
		frequencies = append(frequencies, gqlsla.Quarters)
	}
	if schedule.Yearly != nil {
		frequencies = append(frequencies, gqlsla.Years)
	}

	return frequencies
}

// newSLADomainMutator returns a function that can be used to either create
// or update SLA domain depending on the op parameter.
func newSLADomainMutator(op string) func(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	return func(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
		tflog.Trace(ctx, "newSLADomainMutator", map[string]any{"op": op})
		client, err := m.(*shared.Client).Polaris()
		if err != nil {
			return diag.FromErr(err)
		}

		// Parse snapshot schedule. Unspecified time frame schedules are nil.
		schedule := gqlsla.SnapshotSchedule{
			Daily:     fromDailySchedule(d),
			Hourly:    fromHourlySchedule(d),
			Minute:    fromMinuteSchedule(d),
			Monthly:   fromMonthlySchedule(d),
			Quarterly: fromQuarterlySchedule(d),
			Weekly:    fromWeeklySchedule(d),
			Yearly:    fromYearlySchedule(d),
		}
		archivalSpecs, err := fromArchival(d, schedule)
		if err != nil {
			return diag.FromErr(err)
		}
		awsDynamoDBConfig, err := fromAWSDynamoDBConfig(d)
		if err != nil {
			return diag.FromErr(err)
		}
		awsRDSConfig, err := fromAWSRDSConfig(d)
		if err != nil {
			return diag.FromErr(err)
		}
		azureSQLConfig, err := fromAzureSQLConfig(d, shared.KeyAzureSQLDatabaseConfig)
		if err != nil {
			return diag.FromErr(err)
		}
		azureSQLMIConfig, err := fromAzureSQLConfig(d, shared.KeyAzureSQLManagedInstanceConfig)
		if err != nil {
			return diag.FromErr(err)
		}
		blobConfig, err := fromAzureBlobConfig(d)
		if err != nil {
			return diag.FromErr(err)
		}
		azurePostgresConfig := fromAzurePostgresFlexibleServerConfig(d)
		vmwareVMConfig, err := fromVMwareVMConfig(d)
		if err != nil {
			return diag.FromErr(err)
		}
		sapHanaConfig, err := fromSapHanaConfig(d)
		if err != nil {
			return diag.FromErr(err)
		}
		db2Config, err := fromDB2Config(d)
		if err != nil {
			return diag.FromErr(err)
		}
		mssqlConfig, err := fromMssqlConfig(d)
		if err != nil {
			return diag.FromErr(err)
		}
		oracleConfig, err := fromOracleConfig(d)
		if err != nil {
			return diag.FromErr(err)
		}
		mongoConfig, err := fromMongoConfig(d)
		if err != nil {
			return diag.FromErr(err)
		}
		managedVolumeConfig, err := fromManagedVolumeConfig(d)
		if err != nil {
			return diag.FromErr(err)
		}
		postgresDbClusterConfig, err := fromPostgresDbClusterConfig(d)
		if err != nil {
			return diag.FromErr(err)
		}
		mysqldbConfig, err := fromMysqldbConfig(d)
		if err != nil {
			return diag.FromErr(err)
		}
		informixConfig, err := fromInformixConfig(d)
		if err != nil {
			return diag.FromErr(err)
		}
		gcpCloudSqlConfig, err := fromGcpCloudSqlConfig(d)
		if err != nil {
			return diag.FromErr(err)
		}
		ncdConfig, err := fromNcdConfig(d)
		if err != nil {
			return diag.FromErr(err)
		}
		firstFullSnapshotWindows, err := fromSnapshotWindow(d.Get(shared.KeyFirstFullSnapshot).([]any))
		if err != nil {
			return diag.FromErr(err)
		}
		replicationSpecs, err := fromReplicationSpec(d)
		if err != nil {
			return diag.FromErr(err)
		}
		var retentionLockMode gqlsla.RetentionLockMode
		if rl := d.Get(shared.KeyRetentionLock).([]any); len(rl) > 0 {
			rlMap := rl[0].(map[string]any)
			retentionLockMode = gqlsla.RetentionLockMode(rlMap[shared.KeyMode].(string))

			// Validate that COMPLIANCE mode requires acknowledgment
			if retentionLockMode == gqlsla.Compliance {
				// Check if the acknowledgment field is set and is true
				acknowledged, ok := rlMap[shared.KeyRetentionLockComplianceAcknowledgment].(bool)
				if !ok || !acknowledged {
					return diag.Errorf("compliance_mode_acknowledgment must be set to true when using COMPLIANCE mode. " +
						"This acknowledges that snapshots protected under compliance mode cannot be deleted before the " +
						"scheduled expiry date. Compliance mode is recommended to meet regulations and governance mode " +
						"is recommended to only protect data.")
				}
			}
		}
		snapshotWindows, err := fromSnapshotWindow(d.Get(shared.KeySnapshotWindow).([]any))
		if err != nil {
			return diag.FromErr(err)
		}

		// AWS S3 is supported in two modes. The old mode uses a single backup location
		// with object specific configuration. The new mode uses multiple backup locations.
		mbl, err := core.Wrap(client.GQL).FeatureFlag(ctx, "CNP_AWS_S3_MULTIPLE_BACKUP_LOCATIONS_ENABLED")
		if err != nil {
			return diag.FromErr(err)
		}
		// The CNP_AZURE_SQL_SLA_REVAMP feature introduces the V1/V2 Azure SQL SLA
		// model (ltr_config, and backup_location for SQL). When it is not enabled
		// for the account, the provider keeps the legacy Azure SQL behavior so
		// existing configurations are not broken. FeatureFlag returns Enabled=false
		// when the flag is off or absent.
		azureSQLRevamp, err := core.Wrap(client.GQL).FeatureFlag(ctx, "CNP_AZURE_SQL_SLA_REVAMP")
		if err != nil {
			return diag.FromErr(err)
		}

		// backup_location is routed to one of two places depending on the object
		// type. AWS Config, Azure Postgres Flexible Server, Azure SQL (V1/V2 model)
		// and GCP BigQuery store their backup location in the SLA-level backup
		// location specs. AWS S3 uses the specs when the multiple backup locations
		// feature is enabled and the legacy object specific config otherwise. No
		// other object type accepts a backup location.
		//
		// Azure SQL V1 (Azure-managed) SLAs must not carry a backup location at
		// all. They are routed to the specs together with V2 so validateAzureSQLSLA
		// sees the location and rejects it, rather than it silently being sent as
		// an AWS S3 config.
		objectTypeSet := d.Get(shared.KeyObjectTypes).(*schema.Set)
		locations := d.Get(shared.KeyBackupLocation).([]any)
		hasAWSConfig := objectTypeSet.Contains(string(gqlsla.ObjectAWSConfig))
		hasAWSS3 := objectTypeSet.Contains(string(gqlsla.ObjectAWSS3))
		hasAzurePostgres := objectTypeSet.Contains(string(gqlsla.ObjectAzurePostgresFlexibleServer))
		hasAzureSQL := objectTypeSet.Contains(string(gqlsla.ObjectAzureSQLDatabase)) ||
			objectTypeSet.Contains(string(gqlsla.ObjectAzureSQLManagedInstance))
		hasGCPBigQuery := objectTypeSet.Contains(string(gqlsla.ObjectGCPBigQuery))

		var backupLocations []gqlsla.BackupLocationSpec
		var awsS3Config *gqlsla.AWSS3Config
		switch {
		case hasAWSS3 && !mbl.Enabled:
			if awsS3Config, err = fromAWSS3Config(locations); err != nil {
				return diag.FromErr(err)
			}
		case hasAWSConfig || hasAWSS3 || hasAzurePostgres || (hasAzureSQL && azureSQLRevamp.Enabled) || hasGCPBigQuery:
			backupLocations = fromBackupLocation(locations)
		case len(locations) > 0:
			return diag.Errorf("%s is not supported by the configured object types", shared.KeyBackupLocation)
		}

		var objectTypes []gqlsla.ObjectType
		objectTypeList := objectTypeSet.List()
		for _, objectType := range objectTypeList {
			objectType := gqlsla.ObjectType(objectType.(string))

			// Per object type validation.
			switch objectType {
			case gqlsla.ObjectActiveDirectory:
				if schedule.Hourly != nil && schedule.Hourly.BasicSchedule.Frequency < 4 {
					return diag.Errorf("Active Directory object type requires minimum of 4 hours SLA")
				}
			case gqlsla.ObjectAzureSQLDatabase:
				if err := validateAzureSQLDatabaseObjectType(azureSQLRevamp.Enabled, objectTypeList, azureSQLConfig, schedule, backupLocations, archivalSpecs, replicationSpecs); err != nil {
					return diag.FromErr(err)
				}
			case gqlsla.ObjectAzureSQLManagedInstance:
				if err := validateAzureSQLManagedInstanceObjectType(azureSQLRevamp.Enabled, objectTypeList, azureSQLMIConfig, azureSQLConfig, schedule, backupLocations, archivalSpecs, replicationSpecs); err != nil {
					return diag.FromErr(err)
				}
			case gqlsla.ObjectAzurePostgresFlexibleServer:
				if err := validateAzurePostgresFlexibleServerObjectType(objectTypeList, backupLocations, archivalSpecs, replicationSpecs); err != nil {
					return diag.FromErr(err)
				}
			case gqlsla.ObjectAzureBlob:
				if blobConfig == nil {
					return diag.Errorf("Azure Blob object type requires Azure Blob configuration")
				}
			case gqlsla.ObjectAWSS3:
				if len(objectTypeList) > 1 {
					return diag.Errorf("AWS S3 object type cannot be combined with other object types")
				}
				if mbl.Enabled && len(backupLocations) == 0 {
					return diag.Errorf("AWS S3 object type requires at least one backup location")
				}
				if !mbl.Enabled && awsS3Config == nil {
					return diag.Errorf("AWS S3 object type requires AWS S3 configuration")
				}
			case gqlsla.ObjectMicrosoft365:
				if len(snapshotWindows) > 0 {
					return diag.Errorf("Microsoft 365 object type does not support snapshot windows")
				}
				if len(firstFullSnapshotWindows) > 0 {
					return diag.Errorf("Microsoft 365 object type does not support first full snapshot windows")
				}
				if schedule.Hourly != nil && schedule.Hourly.BasicSchedule.Frequency < 8 {
					return diag.Errorf("Microsoft 365 object type requires minimum of 8 hours SLA")
				}
			case gqlsla.ObjectOLVM:
				if len(archivalSpecs) > 0 {
					return diag.Errorf("OLVM object type does not support archival locations")
				}
			case gqlsla.ObjectCassandra:
				if len(archivalSpecs) > 0 {
					return diag.Errorf("Cassandra object type does not support archival locations")
				}
				if len(replicationSpecs) > 0 {
					return diag.Errorf("Cassandra object type does not support replication")
				}
			case gqlsla.ObjectMongoDB:
				if len(replicationSpecs) > 0 {
					return diag.Errorf("MongoDB object type does not support replication")
				}
			}
			objectTypes = append(objectTypes, objectType)
		}

		createParams := gqlsla.CreateDomainParams{
			ArchivalSpecs:          archivalSpecs,
			BackupLocationSpecs:    backupLocations,
			BackupWindows:          snapshotWindows,
			Description:            d.Get(shared.KeyDescription).(string),
			FirstFullBackupWindows: firstFullSnapshotWindows,
			LocalRetentionLimit:    fromLocalRetention(d),
			Name:                   d.Get(shared.KeyName).(string),
			ObjectSpecificConfigs: &gqlsla.ObjectSpecificConfigs{
				AWSDynamoDBConfig:                 awsDynamoDBConfig,
				AWSS3Config:                       awsS3Config,
				AWSRDSConfig:                      awsRDSConfig,
				AzureBlobConfig:                   blobConfig,
				AzurePostgresFlexibleServerConfig: azurePostgresConfig,
				AzureSQLDatabaseDBConfig:          azureSQLConfig,
				AzureSQLManagedInstanceDBConfig:   azureSQLMIConfig,
				VMwareVMConfig:                    vmwareVMConfig,
				SapHanaConfig:                     sapHanaConfig,
				DB2Config:                         db2Config,
				MssqlConfig:                       mssqlConfig,
				OracleConfig:                      oracleConfig,
				MongoConfig:                       mongoConfig,
				ManagedVolumeSlaConfig:            managedVolumeConfig,
				PostgresDbClusterSlaConfig:        postgresDbClusterConfig,
				MysqldbSlaConfig:                  mysqldbConfig,
				NcdSlaConfig:                      ncdConfig,
				InformixSlaConfig:                 informixConfig,
				GcpCloudSqlConfig:                 gcpCloudSqlConfig,
			},
			ObjectTypes:       objectTypes,
			ReplicationSpecs:  replicationSpecs,
			RetentionLock:     retentionLockMode != "" && retentionLockMode != gqlsla.NoLock,
			RetentionLockMode: retentionLockMode,
			SnapshotSchedule:  schedule,
		}

		switch op {
		case "create":
			id, err := sla.Wrap(client).CreateDomain(ctx, createParams)
			if err != nil {
				return diag.FromErr(err)
			}

			d.SetId(id.String())
			readSLADomain(ctx, d, m)
			return nil
		case "update":
			id, err := uuid.Parse(d.Id())
			if err != nil {
				return diag.FromErr(err)
			}

			// When updating a data center archival, RSC requires the group ID to be set to nil.
			for i, spec := range createParams.ArchivalSpecs {
				if len(spec.ArchivalLocationToClusterMapping) > 0 {
					createParams.ArchivalSpecs[i].GroupID = uuid.Nil
				}
			}

			applyToExisting := d.Get(shared.KeyApplyChangesToExistingSnapshots).(bool)
			applyToNonPolicy := applyToExisting && d.Get(shared.KeyApplyChangesToNonPolicySnapshots).(bool)

			if err := sla.Wrap(client).UpdateDomain(ctx, gqlsla.UpdateDomainParams{
				ID:                              id,
				ShouldApplyToExistingSnapshots:  &gqlsla.BoolValue{Value: applyToExisting},
				ShouldApplyToNonPolicySnapshots: &gqlsla.BoolValue{Value: applyToNonPolicy},
				CreateDomainParams:              createParams,
			}); err != nil {
				return diag.FromErr(err)
			}
			return nil
		default:
			panic("unknown operation")
		}
	}
}

func readSLADomain(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	tflog.Trace(ctx, "readSLADomain")

	client, err := m.(*shared.Client).Polaris()
	if err != nil {
		return diag.FromErr(err)
	}

	id, err := uuid.Parse(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}

	slaDomain, err := sla.Wrap(client).DomainByID(ctx, id)
	if errors.Is(err, graphql.ErrNotFound) {
		d.SetId("")
		return nil
	}
	if err != nil {
		return diag.FromErr(err)
	}

	objectTypes := &schema.Set{F: schema.HashString}
	for _, objectType := range slaDomain.ObjectTypes {
		objectTypes.Add(string(objectType))
	}

	if err := d.Set(shared.KeyName, slaDomain.Name); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyDescription, slaDomain.Description); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyObjectTypes, objectTypes); err != nil {
		return diag.FromErr(err)
	}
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

	existing := d.Get(shared.KeyArchival).([]any)
	archival, err := toArchival(slaDomain, existing)
	if err != nil {
		return diag.FromErr(err)
	}

	// Only persist frequencies to resource state when the user explicitly
	// configured them. This avoids a perpetual diff when the provider
	// derives frequencies from the snapshot schedule.
	explicitFreqs := make(map[string]bool)
	for _, old := range existing {
		oldBlock := old.(map[string]any)
		if freqSet, ok := oldBlock[shared.KeyFrequency].(*schema.Set); ok && freqSet.Len() > 0 {
			explicitFreqs[oldBlock[shared.KeyArchivalLocationID].(string)] = true
		}
	}
	for _, a := range archival {
		block := a.(map[string]any)
		if !explicitFreqs[block[shared.KeyArchivalLocationID].(string)] {
			block[shared.KeyFrequency] = nil
		}
	}

	if err := d.Set(shared.KeyArchival, archival); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyAWSDynamoDBConfig, toAWSDynamoDBConfig(slaDomain.ObjectSpecificConfigs.AWSDynamoDBConfig)); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyAWSRDSConfig, toAWSRDSConfig(slaDomain.ObjectSpecificConfigs.AWSRDSConfig)); err != nil {
		return diag.FromErr(err)
	}

	var azureBlobConfig []any
	if slaDomain.ObjectSpecificConfigs.AzureBlobConfig != nil {
		azureBlobConfig = []any{map[string]any{
			shared.KeyArchivalLocationID: slaDomain.ObjectSpecificConfigs.AzureBlobConfig.BackupLocationID.String(),
		}}
	}
	if err := d.Set(shared.KeyAzureBlobConfig, azureBlobConfig); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyAzureSQLDatabaseConfig, toAzureSQLConfig(slaDomain.ObjectSpecificConfigs.AzureSQLDatabaseDBConfig)); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyAzureSQLManagedInstanceConfig, toAzureSQLConfig(slaDomain.ObjectSpecificConfigs.AzureSQLManagedInstanceDBConfig)); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyBackupType, string(slaDomain.BackupType)); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyVMwareVMConfig, toVMwareVMConfig(slaDomain.ObjectSpecificConfigs.VMwareVMConfig)); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeySapHanaConfig, toSapHanaConfig(slaDomain.ObjectSpecificConfigs.SapHanaConfig)); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyDB2Config, toDB2Config(slaDomain.ObjectSpecificConfigs.DB2Config)); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyMSSQLConfig, toMssqlConfig(slaDomain.ObjectSpecificConfigs.MssqlConfig)); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyOracleConfig, toOracleConfig(slaDomain.ObjectSpecificConfigs.OracleConfig)); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyMongoConfig, toMongoConfig(slaDomain.ObjectSpecificConfigs.MongoConfig)); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyManagedVolumeConfig, toManagedVolumeConfig(slaDomain.ObjectSpecificConfigs.ManagedVolumeSlaConfig)); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyAzurePostgresFlexibleServerConfig,
		toAzurePostgresFlexibleServerConfig(slaDomain.ObjectSpecificConfigs.AzurePostgresFlexibleServerConfig)); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyPostgresDBClusterConfig, toPostgresDbClusterConfig(slaDomain.ObjectSpecificConfigs.PostgresDbClusterSlaConfig)); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyMySQLDBConfig, toMysqldbConfig(slaDomain.ObjectSpecificConfigs.MysqldbSlaConfig)); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyInformixConfig, toInformixConfig(slaDomain.ObjectSpecificConfigs.InformixSlaConfig)); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyGCPCloudSQLConfig, toGcpCloudSqlConfig(slaDomain.ObjectSpecificConfigs.GcpCloudSqlConfig)); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyNCDConfig, toNcdConfig(slaDomain.ObjectSpecificConfigs.NcdSlaConfig)); err != nil {
		return diag.FromErr(err)
	}

	// AWS S3 object type is supported in two ways, either using backup location specs, or
	// using object specific configs if multiple backup locations are not enabled.
	backupLocations, err := toBackupLocations(slaDomain, d.Get(shared.KeyBackupLocation).([]any))
	if err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyBackupLocation, backupLocations); err != nil {
		return diag.FromErr(err)
	}

	snapshotWindow, err := toSnapshotWindow(slaDomain.BackupWindows)
	if err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeySnapshotWindow, snapshotWindow); err != nil {
		return diag.FromErr(err)
	}
	firstFullSnapshot, err := toSnapshotWindow(slaDomain.FirstFullBackupWindows)
	if err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyFirstFullSnapshot, firstFullSnapshot); err != nil {
		return diag.FromErr(err)
	}

	var replicationSpecs []gqlsla.ReplicationSpec
	for _, spec := range slaDomain.ReplicationSpecs {
		var replicationPairs []gqlsla.ReplicationPair
		for _, pair := range spec.ReplicationPairs {
			replicationPairs = append(replicationPairs, gqlsla.ReplicationPair{
				SourceClusterID: pair.SourceCluster.ID,
				TargetClusterID: pair.TargetCluster.ID,
			})
		}

		// Convert cascading archival specs from GraphQL response to SDK structure
		var cascadingArchivalSpecs []gqlsla.CascadingArchivalSpec
		for _, cas := range spec.CascadingArchivalSpecs {
			cascadingSpec := gqlsla.CascadingArchivalSpec{
				ArchivalThreshold: cas.ArchivalThreshold,
				Frequencies:       cas.Frequencies,
			}

			// Convert archival location
			if cas.ArchivalLocation != nil {
				locationID, err := uuid.Parse(cas.ArchivalLocation.ID)
				if err == nil {
					//lint:ignore SA1019 Allow deprecated field when reading
					cascadingSpec.ArchivalLocationID = &locationID
				}
			}

			// Convert archival tiering spec
			if cas.ArchivalTieringSpec != nil {
				cascadingSpec.ArchivalTieringSpec = &gqlsla.ArchivalTieringSpec{
					InstantTiering:                 cas.ArchivalTieringSpec.InstantTiering,
					MinAccessibleDurationInSeconds: cas.ArchivalTieringSpec.MinAccessibleDurationInSeconds,
					ColdStorageClass:               cas.ArchivalTieringSpec.ColdStorageClass,
					TierExistingSnapshots:          cas.ArchivalTieringSpec.TierExistingSnapshots,
				}
			}

			// Convert archival location to cluster mapping
			for _, mapping := range cas.ArchivalLocationToClusterMapping {
				clusterID, err := uuid.Parse(mapping.Cluster.ID)
				if err != nil {
					continue
				}
				locationID, err := uuid.Parse(mapping.Location.ID)
				if err != nil {
					continue
				}
				cascadingSpec.ArchivalLocationToClusterMappings = append(
					cascadingSpec.ArchivalLocationToClusterMappings,
					gqlsla.ArchivalLocationToClusterMapping{
						ClusterID:  clusterID,
						LocationID: locationID,
					},
				)
			}

			cascadingArchivalSpecs = append(cascadingArchivalSpecs, cascadingSpec)
		}

		replicationSpecs = append(replicationSpecs, gqlsla.ReplicationSpec{
			AWSRegion:   spec.AWSRegion,
			AWSAccount:  spec.AWS.AccountID,
			AzureRegion: spec.AzureRegion,
			RetentionDuration: &gqlsla.RetentionDuration{
				Duration: spec.RetentionDuration.Duration,
				Unit:     spec.RetentionDuration.Unit,
			},
			ReplicationLocalRetentionDuration: spec.ReplicationLocalRetentionDuration,
			CascadingArchivalSpecs:            cascadingArchivalSpecs,
			ReplicationPairs:                  replicationPairs,
		})
	}
	if err := d.Set(shared.KeyReplicationSpec, toReplicationSpec(replicationSpecs)); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyRetentionLock, toRetentionLock(slaDomain)); err != nil {
		return diag.FromErr(err)
	}

	if slaDomain.LocalRetentionLimit != nil {
		if err := d.Set(shared.KeyLocalRetention, toLocalRetention(&gqlsla.RetentionDuration{
			Duration: slaDomain.LocalRetentionLimit.Duration,
			Unit:     slaDomain.LocalRetentionLimit.Unit,
		})); err != nil {
			return diag.FromErr(err)
		}
	}
	return nil
}

func deleteSLADomain(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	tflog.Trace(ctx, "deleteSLADomain")

	client, err := m.(*shared.Client).Polaris()
	if err != nil {
		return diag.FromErr(err)
	}

	id, err := uuid.Parse(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}

	// Wait for the SLA domain service to report zero assigned objects
	// before deleting. This handles eventual consistency between the
	// hierarchy service (which processes unassignments) and the SLA
	// domain service (which enforces the "no assigned objects"
	// precondition on delete).
	for { // Bounded by the resource's Delete timeout.
		count, err := sla.Wrap(client).DomainObjectCount(ctx, id)
		if err != nil {
			return diag.FromErr(err)
		}
		if count == 0 {
			break
		}

		tflog.Debug(ctx, "SLA domain still has assigned objects, waiting before delete", map[string]any{
			"sla_id":       id.String(),
			"object_count": count,
		})

		select {
		case <-ctx.Done():
			return diag.FromErr(ctx.Err())
		case <-time.After(5 * time.Second):
		}
	}

	if err := sla.Wrap(client).DeleteDomain(ctx, id); err != nil {
		return diag.FromErr(err)
	}

	d.SetId("")
	return nil
}

// importSLADomain imports an SLA domain by ID (UUID) or name. If the import ID
// is a valid UUID, the SLA domain is looked up by ID. Otherwise, the SLA domain
// is looked up by name.
func importSLADomain(ctx context.Context, d *schema.ResourceData, m any) ([]*schema.ResourceData, error) {
	tflog.Trace(ctx, "importSLADomain")

	client, err := m.(*shared.Client).Polaris()
	if err != nil {
		return nil, err
	}

	importID := d.Id()

	// Try to parse the import ID as a UUID.
	id, err := uuid.Parse(importID)
	if err != nil {
		// If it's not a UUID, treat it as a name and look up the SLA domain.
		slaDomain, err := sla.Wrap(client).DomainByName(ctx, importID)
		if err != nil {
			return nil, fmt.Errorf("failed to find SLA domain by name %q: %w", importID, err)
		}
		d.SetId(slaDomain.ID.String())
		return []*schema.ResourceData{d}, nil
	}
	// Verify the SLA domain exists.
	if _, err := sla.Wrap(client).DomainByID(ctx, id); err != nil {
		return nil, fmt.Errorf("failed to find SLA domain by ID %q: %w", importID, err)
	}

	d.SetId(id.String())
	return []*schema.ResourceData{d}, nil
}

func fromAWSDynamoDBConfig(d *schema.ResourceData) (*gqlsla.AWSDynamoDBConfig, error) {
	block, ok := d.GetOk(shared.KeyAWSDynamoDBConfig)
	if !ok {
		return nil, nil
	}

	if len(block.([]any)) == 0 || block.([]any)[0] == nil {
		return nil, nil
	}

	dynamoDBConfig := block.([]any)[0].(map[string]any)
	kmsAlias, ok := dynamoDBConfig[shared.KeyKMSAlias].(string)
	if !ok {
		return nil, nil
	}
	return &gqlsla.AWSDynamoDBConfig{
		KMSAliasForPrimaryBackup: kmsAlias,
	}, nil
}

func toAWSDynamoDBConfig(dynamoDBConfig *gqlsla.AWSDynamoDBConfig) []any {
	if dynamoDBConfig == nil {
		return nil
	}

	return []any{map[string]any{
		shared.KeyKMSAlias: dynamoDBConfig.KMSAliasForPrimaryBackup,
	}}
}

func fromAWSRDSConfig(d *schema.ResourceData) (*gqlsla.AWSRDSConfig, error) {
	block, ok := d.GetOk(shared.KeyAWSRDSConfig)
	if !ok {
		return nil, nil
	}

	rdsConfig := block.([]any)[0].(map[string]any)
	return &gqlsla.AWSRDSConfig{
		LogRetention: gqlsla.RetentionDuration{
			Duration: rdsConfig[shared.KeyLogRetention].(int),
			Unit:     gqlsla.RetentionUnit(rdsConfig[shared.KeyLogRetentionUnit].(string)),
		},
	}, nil
}

func toAWSRDSConfig(rdsConfig *gqlsla.AWSRDSConfig) []any {
	if rdsConfig == nil {
		return nil
	}

	return []any{map[string]any{
		shared.KeyLogRetention:     rdsConfig.LogRetention.Duration,
		shared.KeyLogRetentionUnit: rdsConfig.LogRetention.Unit,
	}}
}

func fromAWSS3Config(locations []any) (*gqlsla.AWSS3Config, error) {
	if len(locations) == 0 {
		return nil, nil
	}
	if len(locations) > 1 {
		return nil, fmt.Errorf("multiple backup locations not supported")
	}
	groupID, err := uuid.Parse(locations[0].(map[string]any)[shared.KeyArchivalGroupID].(string))
	if err != nil {
		return nil, err
	}
	return &gqlsla.AWSS3Config{
		ArchivalLocationID: groupID,
	}, nil
}

func fromAzureBlobConfig(d *schema.ResourceData) (*gqlsla.AzureBlobConfig, error) {
	block, ok := d.GetOk(shared.KeyAzureBlobConfig)
	if !ok {
		return nil, nil
	}

	blobConfig := block.([]any)[0].(map[string]any)
	archivalLocationID, err := uuid.Parse(blobConfig[shared.KeyArchivalLocationID].(string))
	if err != nil {
		return nil, err
	}

	return &gqlsla.AzureBlobConfig{
		BackupLocationID:                archivalLocationID,
		ContinuousBackupRetentionInDays: 1,
	}, nil
}

// ltrConfigSchema returns the schema for an Azure SQL long-term retention (LTR)
// configuration block. Its presence marks the SLA as V1 (Azure-managed).
func ltrConfigSchema() *schema.Schema {
	return &schema.Schema{
		Type:     schema.TypeList,
		Optional: true,
		MaxItems: 1,
		Description: "Long-term retention (LTR) configuration for a V1 (Azure-managed) Azure SQL SLA. When " +
			"set, the SLA manages Azure native LTR backups and must not specify a Rubrik backup location or " +
			"snapshot schedule. When omitted, the SLA is a V2 (Rubrik-managed) SLA.",
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				shared.KeyWeeklyRetention:  ltrRetentionSchema("weekly"),
				shared.KeyMonthlyRetention: ltrRetentionSchema("monthly"),
				shared.KeyYearlyRetention: {
					Type:        schema.TypeList,
					Optional:    true,
					MaxItems:    1,
					Description: "The yearly Azure SQL long-term retention.",
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							shared.KeyRetention:     ltrRetentionValueSchema(),
							shared.KeyRetentionUnit: ltrRetentionUnitSchema(),
							shared.KeyWeekOfYear: {
								Type:         schema.TypeInt,
								Required:     true,
								ValidateFunc: validation.IntBetween(1, 52),
								Description:  "The week of the year (1-52) to retain as the yearly backup.",
							},
						},
					},
				},
			},
		},
	}
}

// ltrRetentionSchema returns the schema for a single (weekly or monthly) Azure
// SQL LTR retention block.
func ltrRetentionSchema(period string) *schema.Schema {
	return &schema.Schema{
		Type:        schema.TypeList,
		Optional:    true,
		MaxItems:    1,
		Description: "The " + period + " Azure SQL long-term retention.",
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				shared.KeyRetention:     ltrRetentionValueSchema(),
				shared.KeyRetentionUnit: ltrRetentionUnitSchema(),
			},
		},
	}
}

// ltrRetentionValueSchema returns the schema for an LTR retention value. Azure
// accepts 0, or a value equivalent to between 7 and 3650 days; the exact bound
// depends on the unit and is enforced by RSC/Azure.
func ltrRetentionValueSchema() *schema.Schema {
	return &schema.Schema{
		Type:         schema.TypeInt,
		Required:     true,
		ValidateFunc: validation.IntAtLeast(0),
		Description:  "Retention value in the configured retention unit. Azure accepts 0, or 7 to 3650 days.",
	}
}

// ltrRetentionUnitSchema returns the schema for an LTR retention unit.
func ltrRetentionUnitSchema() *schema.Schema {
	return &schema.Schema{
		Type:     schema.TypeString,
		Required: true,
		ValidateFunc: validation.StringInSlice([]string{
			string(gqlsla.Days),
			string(gqlsla.Weeks),
			string(gqlsla.Months),
			string(gqlsla.Years),
		}, false),
		Description: "Unit for the retention value. One of DAYS, WEEKS, MONTHS or YEARS.",
	}
}

// errLTRConfigRequiresFeature is returned when ltr_config is used while the
// CNP_AZURE_SQL_SLA_REVAMP feature is not enabled for the account.
var errLTRConfigRequiresFeature = errors.New(
	"ltr_config requires the CNP_AZURE_SQL_SLA_REVAMP feature, which is not enabled for this account")

// validateAzureSQLDatabaseObjectType validates an Azure SQL Database SLA. When
// the CNP_AZURE_SQL_SLA_REVAMP feature is enabled it applies the V1/V2 model;
// otherwise it applies the legacy model (a single instant-archival location is
// required, no V1/V2 split) so configurations created before the feature
// continue to work unchanged.
func validateAzureSQLDatabaseObjectType(revamp bool, objectTypeList []any, config *gqlsla.AzureDBConfig, schedule gqlsla.SnapshotSchedule, backupLocations []gqlsla.BackupLocationSpec, archivalSpecs []gqlsla.ArchivalSpec, replicationSpecs []gqlsla.ReplicationSpec) error {
	if config == nil {
		return fmt.Errorf("the Azure SQL Database object type requires Azure SQL Database configuration")
	}
	if len(replicationSpecs) > 0 {
		return fmt.Errorf("the Azure SQL Database object type does not support replication")
	}

	if !revamp {
		// Legacy behavior (feature disabled).
		if config.LTRConfig != nil {
			return errLTRConfigRequiresFeature
		}
		if len(objectTypeList) > 1 {
			return fmt.Errorf("the Azure SQL Database object type cannot be combined with other object types")
		}
		if len(archivalSpecs) != 1 || archivalSpecs[0].Threshold != 0 {
			return fmt.Errorf("the Azure SQL Database object type requires an archival location with instant archival enabled")
		}
		return nil
	}

	// Revamp behavior (feature enabled): V1/V2 model.
	if !onlyAzureSQLObjectTypes(objectTypeList) {
		return fmt.Errorf("the Azure SQL Database object type can only be combined with Azure SQL Managed Instance")
	}
	return validateAzureSQLSLA("Azure SQL Database", config, schedule, backupLocations, archivalSpecs)
}

// validateAzureSQLManagedInstanceObjectType validates an Azure SQL Managed
// Instance SLA, gated on the CNP_AZURE_SQL_SLA_REVAMP feature in the same way as
// validateAzureSQLDatabaseObjectType. Legacy MI SLAs do not support archival.
func validateAzureSQLManagedInstanceObjectType(revamp bool, objectTypeList []any, miConfig, dbConfig *gqlsla.AzureDBConfig, schedule gqlsla.SnapshotSchedule, backupLocations []gqlsla.BackupLocationSpec, archivalSpecs []gqlsla.ArchivalSpec, replicationSpecs []gqlsla.ReplicationSpec) error {
	if miConfig == nil {
		return fmt.Errorf("the Azure SQL Managed Instance object type requires Azure SQL Managed Instance configuration")
	}
	if len(replicationSpecs) > 0 {
		return fmt.Errorf("the Azure SQL Managed Instance object type does not support replication")
	}

	if !revamp {
		// Legacy behavior (feature disabled).
		if miConfig.LTRConfig != nil {
			return errLTRConfigRequiresFeature
		}
		if dbConfig != nil {
			return fmt.Errorf("the Azure SQL Managed Instance object type cannot be combined with Azure SQL Database configuration")
		}
		if len(archivalSpecs) > 0 {
			return fmt.Errorf("the Azure SQL Managed Instance object type does not support archival locations")
		}
		return nil
	}

	// Revamp behavior (feature enabled): V1/V2 model.
	if !onlyAzureSQLObjectTypes(objectTypeList) {
		return fmt.Errorf("the Azure SQL Managed Instance object type can only be combined with Azure SQL Database")
	}
	return validateAzureSQLSLA("Azure SQL Managed Instance", miConfig, schedule, backupLocations, archivalSpecs)
}

// validateAzureSQLSLA enforces the V1/V2 separation for Azure SQL Database and
// Managed Instance SLAs. A V1 (Azure-managed) SLA carries an LTR config and must
// not specify a Rubrik backup location, snapshot schedule, or archival location.
// A V2 (Rubrik-managed) SLA omits the LTR config and must specify a backup
// location and a snapshot schedule. The archival location for Azure SQL now
// lives in backup_location (renamed from "archival location"), not the top-level
// archival block.
func validateAzureSQLSLA(name string, config *gqlsla.AzureDBConfig, schedule gqlsla.SnapshotSchedule, backupLocations []gqlsla.BackupLocationSpec, archivalSpecs []gqlsla.ArchivalSpec) error {
	if config.LTRConfig != nil {
		// V1 (Azure-managed, long-term retention).
		if len(backupLocations) > 0 {
			return fmt.Errorf("%s V1 (Azure-managed) SLA with ltr_config must not specify a backup_location", name)
		}
		if !scheduleEmpty(schedule) {
			return fmt.Errorf("%s V1 (Azure-managed) SLA with ltr_config must not specify a Rubrik snapshot schedule", name)
		}
		if len(archivalSpecs) > 0 {
			return fmt.Errorf("%s V1 (Azure-managed) SLA with ltr_config must not specify an archival location", name)
		}
		return nil
	}

	// V2 (Rubrik-managed).
	if len(archivalSpecs) > 0 {
		return fmt.Errorf("%s stores its backup location in backup_location, not the archival block; remove the archival block", name)
	}
	if len(backupLocations) == 0 {
		return fmt.Errorf("%s V2 (Rubrik-managed) SLA requires a backup_location; set ltr_config for a V1 (Azure-managed) SLA", name)
	}
	if scheduleEmpty(schedule) {
		return fmt.Errorf("%s V2 (Rubrik-managed) SLA requires a snapshot schedule", name)
	}
	return nil
}

// slaDomainCustomizeDiff blocks changing an existing Azure SQL SLA Domain
// between V1 (Azure-managed, with ltr_config) and V2 (Rubrik-managed, without
// ltr_config). RSC does not allow switching the backup service of an existing
// SLA — the UI directs the user to create a new SLA Domain instead. Editing
// retention values within a version is still allowed.
func slaDomainCustomizeDiff(ctx context.Context, d *schema.ResourceDiff, m any) error {
	// Note, this runs on create as well as update, so it must not be placed
	// behind a d.Id() check.
	blocks, _ := d.Get(shared.KeyAzurePostgresFlexibleServerConfig).([]any)
	objectTypes, _ := d.Get(shared.KeyObjectTypes).(*schema.Set)
	if err := validateAzurePostgresFlexibleServerConfig(len(blocks) > 0, objectTypes); err != nil {
		return err
	}
	if objectTypes != nil && objectTypes.Contains(string(gqlsla.ObjectAWSConfig)) {
		if err := validateAWSConfigObjectType(objectTypes.List(), awsConfigScheduleFromDiff(d), backupLocationCount(d)); err != nil {
			return err
		}
	}

	// The number of backup_location blocks is not known during plan when the
	// blocks are generated from values only known after apply. The check is
	// then left to the CustomizeDiff run made when the plan is finalized
	// during apply. A schedule frequency that is not yet known reads as 0,
	// which passes the checks, for the same reason.
	if objectTypes != nil && objectTypes.Contains(string(gqlsla.ObjectGCPBigQuery)) && d.NewValueKnown(shared.KeyBackupLocation) {
		var schedule gqlsla.SnapshotSchedule
		if gcpBigQueryPlannedBlockCount(d, shared.KeyMinuteSchedule) > 0 {
			schedule.Minute = &gqlsla.MinuteSnapshotSchedule{}
		}
		if frequency, ok := gcpBigQueryPlannedFrequency(d, shared.KeyHourlySchedule); ok {
			schedule.Hourly = &gqlsla.HourlySnapshotSchedule{BasicSchedule: gqlsla.BasicSnapshotSchedule{Frequency: frequency}}
		}
		if frequency, ok := gcpBigQueryPlannedFrequency(d, shared.KeyDailySchedule); ok {
			schedule.Daily = &gqlsla.DailySnapshotSchedule{BasicSchedule: gqlsla.BasicSnapshotSchedule{Frequency: frequency}}
		}
		if frequency, ok := gcpBigQueryPlannedFrequency(d, shared.KeyWeeklySchedule); ok {
			schedule.Weekly = &gqlsla.WeeklySnapshotSchedule{BasicSchedule: gqlsla.BasicSnapshotSchedule{Frequency: frequency}}
		}
		if gcpBigQueryPlannedBlockCount(d, shared.KeyMonthlySchedule) > 0 {
			schedule.Monthly = &gqlsla.MonthlySnapshotSchedule{}
		}
		if gcpBigQueryPlannedBlockCount(d, shared.KeyQuarterlySchedule) > 0 {
			schedule.Quarterly = &gqlsla.QuarterlySnapshotSchedule{}
		}
		if gcpBigQueryPlannedBlockCount(d, shared.KeyYearlySchedule) > 0 {
			schedule.Yearly = &gqlsla.YearlySnapshotSchedule{}
		}

		err := validateGCPBigQueryObjectType(objectTypes.List(), schedule,
			gcpBigQueryPlannedBlockCount(d, shared.KeyBackupLocation), gcpBigQueryPlannedBlockCount(d, shared.KeyArchival),
			gcpBigQueryPlannedBlockCount(d, shared.KeyReplicationSpec))
		if err != nil {
			return err
		}
	}

	// Changing the backup service of an existing SLA domain is rejected below.
	// Creating a new SLA domain with any backup service is allowed, so the
	// check is scoped rather than returning early for the whole function.
	if d.Id() != "" {
		for _, key := range []string{shared.KeyAzureSQLDatabaseConfig, shared.KeyAzureSQLManagedInstanceConfig} {
			o, n := d.GetChange(key)
			oList, _ := o.([]any)
			nList, _ := n.([]any)
			if len(oList) == 0 || len(nList) == 0 {
				continue // config block added or removed wholesale — not an in-place service flip.
			}
			if configHasLTRConfig(o) != configHasLTRConfig(n) {
				return fmt.Errorf("cannot change the backup service of an existing Azure SQL SLA Domain " +
					"between Azure-managed (V1, with ltr_config) and Rubrik-managed (V2, without ltr_config); " +
					"create a new SLA Domain to use a different backup service")
			}
		}
	}

	return nil
}

// configHasLTRConfig reports whether an azure_sql_*_config block value carries a
// non-empty ltr_config (i.e. is a V1 / Azure-managed SLA).
func configHasLTRConfig(v any) bool {
	list, ok := v.([]any)
	if !ok || len(list) == 0 || list[0] == nil {
		return false
	}
	block, ok := list[0].(map[string]any)
	if !ok {
		return false
	}
	ltr, ok := block[shared.KeyLTRConfig].([]any)
	return ok && len(ltr) > 0 && ltr[0] != nil
}

// validateAzurePostgresFlexibleServerConfig validates that the Azure Postgres
// flexible server configuration block is only used with its own object type,
// enforcing what the field documents.
//
// This is called from CustomizeDiff so that it fails during plan rather than
// part way through an apply. It cannot be a schema ValidateFunc: those receive
// only their own attribute's value, so they cannot see object_types, and a block
// cannot carry one at all.
func validateAzurePostgresFlexibleServerConfig(configPresent bool, objectTypes *schema.Set) error {
	if !configPresent {
		return nil
	}
	if objectTypes == nil || !objectTypes.Contains(string(gqlsla.ObjectAzurePostgresFlexibleServer)) {
		return fmt.Errorf("%s is only valid when %s is %s", shared.KeyAzurePostgresFlexibleServerConfig,
			shared.KeyObjectTypes, gqlsla.ObjectAzurePostgresFlexibleServer)
	}

	return nil
}

// minAWSConfigHourlyFrequency is the smallest hourly snapshot frequency RSC
// accepts for an SLA carrying the AWS Config object type.
const minAWSConfigHourlyFrequency = 6

// validateAWSConfigObjectType validates an SLA carrying the AWS Config (Cloud
// Applications) object type.
//
// RSC rejects minute schedules, hourly frequencies below 6 hours and more than
// one backup location for this object type when the SLA is created or updated.
// The backup location itself is optional. The object type cannot be combined
// with any other, matching the RSC UI, which does not allow it.
//
// This is called from CustomizeDiff so that it fails during plan rather than
// part way through an apply.
func validateAWSConfigObjectType(objectTypeList []any, schedule gqlsla.SnapshotSchedule, backupLocationCount int) error {
	if len(objectTypeList) > 1 {
		return fmt.Errorf("the AWS Config object type cannot be combined with other object types")
	}
	if backupLocationCount > 1 {
		return fmt.Errorf("the AWS Config object type supports at most one backup_location")
	}
	if schedule.Minute != nil {
		return fmt.Errorf("the AWS Config object type does not support a minute schedule")
	}
	if schedule.Hourly != nil && schedule.Hourly.BasicSchedule.Frequency < minAWSConfigHourlyFrequency {
		return fmt.Errorf("the AWS Config object type requires an hourly frequency of at least %d hours",
			minAWSConfigHourlyFrequency)
	}

	return nil
}

// awsConfigScheduleFromDiff returns the parts of the planned snapshot schedule
// validateAWSConfigObjectType checks. An hourly frequency that is not yet known
// is left out; CustomizeDiff runs again with known values when the plan is
// finalized during apply.
func awsConfigScheduleFromDiff(d *schema.ResourceDiff) gqlsla.SnapshotSchedule {
	var schedule gqlsla.SnapshotSchedule
	if blocks, _ := d.Get(shared.KeyMinuteSchedule).([]any); len(blocks) > 0 {
		schedule.Minute = &gqlsla.MinuteSnapshotSchedule{}
	}
	if blocks, _ := d.Get(shared.KeyHourlySchedule).([]any); len(blocks) > 0 && d.NewValueKnown(shared.KeyHourlySchedule+".0."+shared.KeyFrequency) {
		if block, ok := blocks[0].(map[string]any); ok {
			frequency, _ := block[shared.KeyFrequency].(int)
			schedule.Hourly = &gqlsla.HourlySnapshotSchedule{
				BasicSchedule: gqlsla.BasicSnapshotSchedule{Frequency: frequency},
			}
		}
	}
	return schedule
}

// backupLocationCount returns the number of planned backup_location blocks.
func backupLocationCount(d *schema.ResourceDiff) int {
	blocks, _ := d.Get(shared.KeyBackupLocation).([]any)
	return len(blocks)
}

// validateGCPBigQueryObjectType validates an SLA carrying the GCP BigQuery
// object type.
//
// RSC rejects minute schedules for this object type, and requires the most
// frequent schedule to take a snapshot at least every 7 days, since a longer
// interval outlasts the BigQuery change history window and turns every
// incremental backup into a full backup. Monthly, quarterly and yearly
// schedules are always further apart than that, so the SLA needs an hourly,
// daily or weekly schedule within the limit.
//
// The other rules are not expressed in the RSC schema. The object type cannot
// be combined with any other, matching the RSC UI, which does not allow it. A
// backup location is mandatory and the archival block is not used, because
// BigQuery backs up directly to its backup locations, which are carried in
// backupLocationSpecs rather than the legacy archivalSpecs.
//
// This is called from CustomizeDiff so that it fails during plan rather than
// part way through an apply.
func validateGCPBigQueryObjectType(objectTypeList []any, schedule gqlsla.SnapshotSchedule, backupLocationCount, archivalCount, replicationCount int) error {
	if len(objectTypeList) > 1 {
		return fmt.Errorf("the GCP BigQuery object type cannot be combined with other object types")
	}
	if archivalCount > 0 {
		return fmt.Errorf("the GCP BigQuery object type stores its backup location in backup_location, not the " +
			"archival block; remove the archival block")
	}
	if backupLocationCount == 0 {
		return fmt.Errorf("the GCP BigQuery object type requires a backup_location")
	}
	if replicationCount > 0 {
		return fmt.Errorf("the GCP BigQuery object type does not support replication")
	}
	if schedule.Minute != nil {
		return fmt.Errorf("the GCP BigQuery object type does not support a minute schedule")
	}

	// The interval is measured by the most frequent schedule, in hours.
	const maxIntervalHours = 7 * 24
	var intervals []int
	if schedule.Hourly != nil {
		intervals = append(intervals, schedule.Hourly.BasicSchedule.Frequency)
	}
	if schedule.Daily != nil {
		intervals = append(intervals, 24*schedule.Daily.BasicSchedule.Frequency)
	}
	if schedule.Weekly != nil {
		intervals = append(intervals, 7*24*schedule.Weekly.BasicSchedule.Frequency)
	}
	hasLongSchedule := schedule.Monthly != nil || schedule.Quarterly != nil || schedule.Yearly != nil
	if len(intervals) == 0 && !hasLongSchedule {
		return nil
	}
	if len(intervals) == 0 || slices.Min(intervals) > maxIntervalHours {
		return fmt.Errorf("the GCP BigQuery object type requires a snapshot at least every 7 days; add an " +
			"hourly, daily or weekly schedule with an interval of at most 7 days")
	}

	return nil
}

// gcpBigQueryPlannedFrequency returns the planned frequency of the GCP BigQuery
// SLA schedule block with the specified key, and whether the block is present.
// A frequency that is not yet known reads as 0.
func gcpBigQueryPlannedFrequency(d *schema.ResourceDiff, key string) (int, bool) {
	blocks, _ := d.Get(key).([]any)
	if len(blocks) == 0 {
		return 0, false
	}
	block, _ := blocks[0].(map[string]any)
	frequency, _ := block[shared.KeyFrequency].(int)
	return frequency, true
}

// gcpBigQueryPlannedBlockCount returns the number of planned blocks with the
// specified key for a GCP BigQuery SLA.
func gcpBigQueryPlannedBlockCount(d *schema.ResourceDiff, key string) int {
	blocks, _ := d.Get(key).([]any)
	return len(blocks)
}

// validateAzurePostgresFlexibleServerObjectType validates an Azure Postgres
// flexible server SLA.
//
// Two of these rules are not expressed in the RSC schema. The object type
// cannot be combined with any other, matching the RSC UI, which does not allow
// it. A backup location is mandatory because the Postgres object adapter
// supports multiple backup locations but not multiple archival, so these SLAs
// carry their location in backupLocationSpecs rather than the legacy
// archivalSpecs.
func validateAzurePostgresFlexibleServerObjectType(objectTypeList []any, backupLocations []gqlsla.BackupLocationSpec, archivalSpecs []gqlsla.ArchivalSpec, replicationSpecs []gqlsla.ReplicationSpec) error {
	if len(objectTypeList) > 1 {
		return fmt.Errorf("the Azure Postgres Flexible Server object type cannot be combined with other object types")
	}
	if len(archivalSpecs) > 0 {
		return fmt.Errorf("the Azure Postgres Flexible Server object type stores its backup location in " +
			"backup_location, not the archival block; remove the archival block")
	}
	if len(backupLocations) == 0 {
		return fmt.Errorf("the Azure Postgres Flexible Server object type requires a backup_location")
	}
	if len(replicationSpecs) > 0 {
		return fmt.Errorf("the Azure Postgres Flexible Server object type does not support replication")
	}

	return nil
}

// onlyAzureSQLObjectTypes reports whether every object type in the list is an
// Azure SQL Database or Azure SQL Managed Instance. These two may be combined in
// a single SLA (matching the UI) but not with any other object type.
func onlyAzureSQLObjectTypes(objectTypes []any) bool {
	for _, ot := range objectTypes {
		switch gqlsla.ObjectType(ot.(string)) {
		case gqlsla.ObjectAzureSQLDatabase, gqlsla.ObjectAzureSQLManagedInstance:
		default:
			return false
		}
	}
	return true
}

// scheduleEmpty reports whether no Rubrik snapshot schedule is configured.
func scheduleEmpty(s gqlsla.SnapshotSchedule) bool {
	return s.Daily == nil && s.Hourly == nil && s.Minute == nil && s.Monthly == nil &&
		s.Quarterly == nil && s.Weekly == nil && s.Yearly == nil
}

func fromAzureSQLConfig(d *schema.ResourceData, key string) (*gqlsla.AzureDBConfig, error) {
	block, ok := d.GetOk(key)
	if !ok {
		return nil, nil
	}

	sqlConfig := block.([]any)[0].(map[string]any)
	return &gqlsla.AzureDBConfig{
		LogRetentionInDays: sqlConfig[shared.KeyLogRetention].(int),
		LTRConfig:          fromLTRConfig(sqlConfig[shared.KeyLTRConfig].([]any)),
	}, nil
}

// fromLTRConfig builds the SDK LTR config from the ltr_config schema block. It
// returns nil when no LTR config is set, marking the SLA as V2.
func fromLTRConfig(block []any) *gqlsla.AzureSQLLTRConfig {
	if len(block) == 0 || block[0] == nil {
		return nil
	}

	ltr := block[0].(map[string]any)
	config := &gqlsla.AzureSQLLTRConfig{
		WeeklyBackupRetention:  fromLTRRetention(ltr[shared.KeyWeeklyRetention].([]any)),
		MonthlyBackupRetention: fromLTRRetention(ltr[shared.KeyMonthlyRetention].([]any)),
	}

	if yearly := ltr[shared.KeyYearlyRetention].([]any); len(yearly) > 0 && yearly[0] != nil {
		y := yearly[0].(map[string]any)
		config.YearlyBackupRetention = &gqlsla.AzureSQLYearlyLTRRetention{
			Retention: gqlsla.AzureSQLLTRRetention{
				Retention:     y[shared.KeyRetention].(int),
				RetentionUnit: gqlsla.RetentionUnit(y[shared.KeyRetentionUnit].(string)),
			},
			WeekOfYear: y[shared.KeyWeekOfYear].(int),
		}
	}

	return config
}

// fromLTRRetention builds a single LTR retention from a weekly/monthly block.
func fromLTRRetention(block []any) *gqlsla.AzureSQLLTRRetention {
	if len(block) == 0 || block[0] == nil {
		return nil
	}

	r := block[0].(map[string]any)
	return &gqlsla.AzureSQLLTRRetention{
		Retention:     r[shared.KeyRetention].(int),
		RetentionUnit: gqlsla.RetentionUnit(r[shared.KeyRetentionUnit].(string)),
	}
}

func toAzureSQLConfig(sqlConfig *gqlsla.AzureDBConfig) []any {
	if sqlConfig == nil {
		return nil
	}

	return []any{map[string]any{
		shared.KeyLogRetention: sqlConfig.LogRetentionInDays,
		shared.KeyLTRConfig:    toLTRConfig(sqlConfig.LTRConfig),
	}}
}

// toLTRConfig converts the SDK LTR config into the ltr_config schema block.
func toLTRConfig(ltr *gqlsla.AzureSQLLTRConfig) []any {
	if ltr == nil {
		return nil
	}

	block := map[string]any{
		shared.KeyWeeklyRetention:  toLTRRetention(ltr.WeeklyBackupRetention),
		shared.KeyMonthlyRetention: toLTRRetention(ltr.MonthlyBackupRetention),
	}
	if ltr.YearlyBackupRetention != nil {
		block[shared.KeyYearlyRetention] = []any{map[string]any{
			shared.KeyRetention:     ltr.YearlyBackupRetention.Retention.Retention,
			shared.KeyRetentionUnit: string(ltr.YearlyBackupRetention.Retention.RetentionUnit),
			shared.KeyWeekOfYear:    ltr.YearlyBackupRetention.WeekOfYear,
		}}
	}

	return []any{block}
}

// toLTRRetention converts a single SDK LTR retention into a schema block.
func toLTRRetention(r *gqlsla.AzureSQLLTRRetention) []any {
	if r == nil {
		return nil
	}

	return []any{map[string]any{
		shared.KeyRetention:     r.Retention,
		shared.KeyRetentionUnit: string(r.RetentionUnit),
	}}
}

func fromVMwareVMConfig(d *schema.ResourceData) (*gqlsla.VMwareVMConfig, error) {
	block, ok := d.GetOk(shared.KeyVMwareVMConfig)
	if !ok {
		return nil, nil
	}

	if len(block.([]any)) == 0 || block.([]any)[0] == nil {
		return nil, nil
	}

	vmwareConfig := block.([]any)[0].(map[string]any)
	return &gqlsla.VMwareVMConfig{
		LogRetentionSeconds: int64(vmwareConfig[shared.KeyLogRetention].(int)),
	}, nil
}

func toVMwareVMConfig(vmwareConfig *gqlsla.VMwareVMConfig) []any {
	if vmwareConfig == nil {
		return nil
	}

	return []any{map[string]any{
		shared.KeyLogRetention: int(vmwareConfig.LogRetentionSeconds),
	}}
}

func fromSapHanaConfig(d *schema.ResourceData) (*gqlsla.SapHanaConfig, error) {
	block, ok := d.GetOk(shared.KeySapHanaConfig)
	if !ok {
		return nil, nil
	}

	if len(block.([]any)) == 0 || block.([]any)[0] == nil {
		return nil, nil
	}

	config := block.([]any)[0].(map[string]any)
	sapHanaConfig := &gqlsla.SapHanaConfig{}

	if freq, ok := config[shared.KeyIncrementalFrequency].(int); ok && freq > 0 {
		sapHanaConfig.IncrementalFrequency = gqlsla.RetentionDuration{
			Duration: freq,
			Unit:     gqlsla.RetentionUnit(config[shared.KeyIncrementalFrequencyUnit].(string)),
		}
	}
	if ret, ok := config[shared.KeyLogRetention].(int); ok && ret > 0 {
		sapHanaConfig.LogRetention = gqlsla.RetentionDuration{
			Duration: ret,
			Unit:     gqlsla.RetentionUnit(config[shared.KeyLogRetentionUnit].(string)),
		}
	}
	if freq, ok := config[shared.KeyDifferentialFrequency].(int); ok && freq > 0 {
		sapHanaConfig.DifferentialFrequency = gqlsla.RetentionDuration{
			Duration: freq,
			Unit:     gqlsla.RetentionUnit(config[shared.KeyDifferentialFrequencyUnit].(string)),
		}
	}

	if snapConfig, ok := config[shared.KeyStorageSnapshotConfig].([]any); ok && len(snapConfig) > 0 && snapConfig[0] != nil {
		snap := snapConfig[0].(map[string]any)
		sapHanaConfig.StorageSnapshotConfig = &gqlsla.SapHanaStorageSnapshotConfig{
			Frequency: gqlsla.RetentionDuration{
				Duration: snap[shared.KeyFrequency].(int),
				Unit:     gqlsla.RetentionUnit(snap[shared.KeyFrequencyUnit].(string)),
			},
			Retention: gqlsla.RetentionDuration{
				Duration: snap[shared.KeyRetention].(int),
				Unit:     gqlsla.RetentionUnit(snap[shared.KeyRetentionUnit].(string)),
			},
		}
	}

	return sapHanaConfig, nil
}

func toSapHanaConfig(config *gqlsla.SapHanaConfig) []any {
	if config == nil {
		return nil
	}

	// Pre-seed unit fields with the schema's Default to avoid drift when the
	// matching duration is unset. The Default is injected during plan, not
	// during d.Set(), so state must carry the same value after refresh.
	result := map[string]any{
		shared.KeyIncrementalFrequencyUnit:  string(gqlsla.Days),
		shared.KeyLogRetentionUnit:          string(gqlsla.Days),
		shared.KeyDifferentialFrequencyUnit: string(gqlsla.Days),
	}
	if config.IncrementalFrequency.Duration > 0 {
		result[shared.KeyIncrementalFrequency] = config.IncrementalFrequency.Duration
		result[shared.KeyIncrementalFrequencyUnit] = string(config.IncrementalFrequency.Unit)
	}
	if config.LogRetention.Duration > 0 {
		result[shared.KeyLogRetention] = config.LogRetention.Duration
		result[shared.KeyLogRetentionUnit] = string(config.LogRetention.Unit)
	}
	if config.DifferentialFrequency.Duration > 0 {
		result[shared.KeyDifferentialFrequency] = config.DifferentialFrequency.Duration
		result[shared.KeyDifferentialFrequencyUnit] = string(config.DifferentialFrequency.Unit)
	}
	if c := config.StorageSnapshotConfig; c != nil && (c.Frequency.Duration > 0 || c.Retention.Duration > 0) {
		result[shared.KeyStorageSnapshotConfig] = []any{map[string]any{
			shared.KeyFrequency:     c.Frequency.Duration,
			shared.KeyFrequencyUnit: string(c.Frequency.Unit),
			shared.KeyRetention:     c.Retention.Duration,
			shared.KeyRetentionUnit: string(c.Retention.Unit),
		}}
	}

	return []any{result}
}

func fromDB2Config(d *schema.ResourceData) (*gqlsla.DB2Config, error) {
	block, ok := d.GetOk(shared.KeyDB2Config)
	if !ok {
		return nil, nil
	}

	if len(block.([]any)) == 0 || block.([]any)[0] == nil {
		return nil, nil
	}

	config := block.([]any)[0].(map[string]any)
	db2Config := &gqlsla.DB2Config{}

	if freq, ok := config[shared.KeyIncrementalFrequency].(int); ok && freq > 0 {
		db2Config.IncrementalFrequency = gqlsla.RetentionDuration{
			Duration: freq,
			Unit:     gqlsla.RetentionUnit(config[shared.KeyIncrementalFrequencyUnit].(string)),
		}
	}
	if ret, ok := config[shared.KeyLogRetention].(int); ok && ret > 0 {
		db2Config.LogRetention = gqlsla.RetentionDuration{
			Duration: ret,
			Unit:     gqlsla.RetentionUnit(config[shared.KeyLogRetentionUnit].(string)),
		}
	}
	if freq, ok := config[shared.KeyDifferentialFrequency].(int); ok && freq > 0 {
		db2Config.DifferentialFrequency = gqlsla.RetentionDuration{
			Duration: freq,
			Unit:     gqlsla.RetentionUnit(config[shared.KeyDifferentialFrequencyUnit].(string)),
		}
	}
	if method, ok := config[shared.KeyLogArchivalMethod].(string); ok && method != "" {
		db2Config.LogArchivalMethod = gqlsla.Db2LogArchivalMethod(method)
	}

	return db2Config, nil
}

func toDB2Config(config *gqlsla.DB2Config) []any {
	if config == nil {
		return nil
	}

	result := map[string]any{
		shared.KeyIncrementalFrequencyUnit:  string(gqlsla.Days),
		shared.KeyLogRetentionUnit:          string(gqlsla.Days),
		shared.KeyDifferentialFrequencyUnit: string(gqlsla.Days),
	}
	if config.IncrementalFrequency.Duration > 0 {
		result[shared.KeyIncrementalFrequency] = config.IncrementalFrequency.Duration
		result[shared.KeyIncrementalFrequencyUnit] = string(config.IncrementalFrequency.Unit)
	}
	if config.LogRetention.Duration > 0 {
		result[shared.KeyLogRetention] = config.LogRetention.Duration
		result[shared.KeyLogRetentionUnit] = string(config.LogRetention.Unit)
	}
	if config.DifferentialFrequency.Duration > 0 {
		result[shared.KeyDifferentialFrequency] = config.DifferentialFrequency.Duration
		result[shared.KeyDifferentialFrequencyUnit] = string(config.DifferentialFrequency.Unit)
	}
	if config.LogArchivalMethod != "" {
		result[shared.KeyLogArchivalMethod] = string(config.LogArchivalMethod)
	}

	return []any{result}
}

func fromMssqlConfig(d *schema.ResourceData) (*gqlsla.MssqlConfig, error) {
	block, ok := d.GetOk(shared.KeyMSSQLConfig)
	if !ok {
		return nil, nil
	}

	if len(block.([]any)) == 0 || block.([]any)[0] == nil {
		return nil, nil
	}

	config := block.([]any)[0].(map[string]any)
	return &gqlsla.MssqlConfig{
		Frequency: gqlsla.RetentionDuration{
			Duration: config[shared.KeyFrequency].(int),
			Unit:     gqlsla.RetentionUnit(config[shared.KeyFrequencyUnit].(string)),
		},
		LogRetention: gqlsla.RetentionDuration{
			Duration: config[shared.KeyLogRetention].(int),
			Unit:     gqlsla.RetentionUnit(config[shared.KeyLogRetentionUnit].(string)),
		},
	}, nil
}

func toMssqlConfig(config *gqlsla.MssqlConfig) []any {
	if config == nil {
		return nil
	}

	return []any{map[string]any{
		shared.KeyFrequency:        config.Frequency.Duration,
		shared.KeyFrequencyUnit:    config.Frequency.Unit,
		shared.KeyLogRetention:     config.LogRetention.Duration,
		shared.KeyLogRetentionUnit: config.LogRetention.Unit,
	}}
}

func fromOracleConfig(d *schema.ResourceData) (*gqlsla.OracleConfig, error) {
	block, ok := d.GetOk(shared.KeyOracleConfig)
	if !ok {
		return nil, nil
	}

	if len(block.([]any)) == 0 || block.([]any)[0] == nil {
		return nil, nil
	}

	config := block.([]any)[0].(map[string]any)
	oracleConfig := &gqlsla.OracleConfig{
		Frequency: gqlsla.RetentionDuration{
			Duration: config[shared.KeyFrequency].(int),
			Unit:     gqlsla.RetentionUnit(config[shared.KeyFrequencyUnit].(string)),
		},
		LogRetention: gqlsla.RetentionDuration{
			Duration: config[shared.KeyLogRetention].(int),
			Unit:     gqlsla.RetentionUnit(config[shared.KeyLogRetentionUnit].(string)),
		},
	}

	if hostRet, ok := config[shared.KeyHostLogRetention].(int); ok && hostRet > 0 {
		oracleConfig.HostLogRetention = gqlsla.RetentionDuration{
			Duration: hostRet,
			Unit:     gqlsla.RetentionUnit(config[shared.KeyHostLogRetentionUnit].(string)),
		}
	}

	if retainIndefinitely, _ := config[shared.KeyRetainArchiveLogsIndefinitely].(bool); retainIndefinitely {
		// -2/Minute is a CDM-specific sentinel meaning "retain all archived redo logs indefinitely".
		oracleConfig.HostLogRetention = gqlsla.RetentionDuration{
			Duration: -2,
			Unit:     gqlsla.Minute,
		}
	}

	return oracleConfig, nil
}

func toOracleConfig(config *gqlsla.OracleConfig) []any {
	if config == nil {
		return nil
	}

	result := map[string]any{
		shared.KeyFrequency:                     config.Frequency.Duration,
		shared.KeyFrequencyUnit:                 string(config.Frequency.Unit),
		shared.KeyLogRetention:                  config.LogRetention.Duration,
		shared.KeyLogRetentionUnit:              string(config.LogRetention.Unit),
		shared.KeyHostLogRetentionUnit:          string(gqlsla.Days),
		shared.KeyRetainArchiveLogsIndefinitely: false,
	}

	switch config.HostLogRetention.Duration {
	case -2:
		// -2 is a CDM-specific sentinel meaning "retain all archived redo logs indefinitely".
		result[shared.KeyRetainArchiveLogsIndefinitely] = true
	case 0:
		// not set — leave absent
	default:
		result[shared.KeyHostLogRetention] = config.HostLogRetention.Duration
		result[shared.KeyHostLogRetentionUnit] = string(config.HostLogRetention.Unit)
	}

	return []any{result}
}

func fromMongoConfig(d *schema.ResourceData) (*gqlsla.MongoConfig, error) {
	block, ok := d.GetOk(shared.KeyMongoConfig)
	if !ok {
		return nil, nil
	}

	if len(block.([]any)) == 0 || block.([]any)[0] == nil {
		return nil, nil
	}

	config := block.([]any)[0].(map[string]any)
	return &gqlsla.MongoConfig{
		LogFrequency: gqlsla.RetentionDuration{
			Duration: config[shared.KeyFrequency].(int),
			Unit:     gqlsla.RetentionUnit(config[shared.KeyFrequencyUnit].(string)),
		},
		LogRetention: gqlsla.RetentionDuration{
			Duration: config[shared.KeyRetention].(int),
			Unit:     gqlsla.RetentionUnit(config[shared.KeyRetentionUnit].(string)),
		},
	}, nil
}

func toMongoConfig(config *gqlsla.MongoConfig) []any {
	if config == nil {
		return nil
	}

	return []any{map[string]any{
		shared.KeyFrequency:     config.LogFrequency.Duration,
		shared.KeyFrequencyUnit: config.LogFrequency.Unit,
		shared.KeyRetention:     config.LogRetention.Duration,
		shared.KeyRetentionUnit: config.LogRetention.Unit,
	}}
}

func fromManagedVolumeConfig(d *schema.ResourceData) (*gqlsla.ManagedVolumeSlaConfig, error) {
	block, ok := d.GetOk(shared.KeyManagedVolumeConfig)
	if !ok {
		return nil, nil
	}

	if len(block.([]any)) == 0 || block.([]any)[0] == nil {
		return nil, nil
	}

	config := block.([]any)[0].(map[string]any)
	return &gqlsla.ManagedVolumeSlaConfig{
		LogRetention: gqlsla.RetentionDuration{
			Duration: config[shared.KeyLogRetention].(int),
			Unit:     gqlsla.RetentionUnit(config[shared.KeyLogRetentionUnit].(string)),
		},
	}, nil
}

func toManagedVolumeConfig(config *gqlsla.ManagedVolumeSlaConfig) []any {
	if config == nil {
		return nil
	}

	return []any{map[string]any{
		shared.KeyLogRetention:     config.LogRetention.Duration,
		shared.KeyLogRetentionUnit: config.LogRetention.Unit,
	}}
}

// fromAzurePostgresFlexibleServerConfig returns the Azure Postgres flexible
// server configuration from the resource data, or nil when the block is absent.
func fromAzurePostgresFlexibleServerConfig(d *schema.ResourceData) *gqlsla.AzurePostgresFlexibleServerConfig {
	block, ok := d.GetOk(shared.KeyAzurePostgresFlexibleServerConfig)
	if !ok {
		return nil
	}
	if len(block.([]any)) == 0 || block.([]any)[0] == nil {
		return nil
	}

	config := block.([]any)[0].(map[string]any)
	return &gqlsla.AzurePostgresFlexibleServerConfig{
		BackupRetentionInDays: config[shared.KeyBackupRetentionInDays].(int),
	}
}

// toAzurePostgresFlexibleServerConfig returns the resource data representation
// of the Azure Postgres flexible server configuration.
func toAzurePostgresFlexibleServerConfig(config *gqlsla.AzurePostgresFlexibleServerConfig) []any {
	if config == nil {
		return nil
	}

	return []any{map[string]any{
		shared.KeyBackupRetentionInDays: config.BackupRetentionInDays,
	}}
}

func fromPostgresDbClusterConfig(d *schema.ResourceData) (*gqlsla.PostgresDbClusterSlaConfig, error) {
	block, ok := d.GetOk(shared.KeyPostgresDBClusterConfig)
	if !ok {
		return nil, nil
	}

	if len(block.([]any)) == 0 || block.([]any)[0] == nil {
		return nil, nil
	}

	config := block.([]any)[0].(map[string]any)
	return &gqlsla.PostgresDbClusterSlaConfig{
		LogRetention: gqlsla.RetentionDuration{
			Duration: config[shared.KeyLogRetention].(int),
			Unit:     gqlsla.RetentionUnit(config[shared.KeyLogRetentionUnit].(string)),
		},
	}, nil
}

func toPostgresDbClusterConfig(config *gqlsla.PostgresDbClusterSlaConfig) []any {
	if config == nil {
		return nil
	}

	return []any{map[string]any{
		shared.KeyLogRetention:     config.LogRetention.Duration,
		shared.KeyLogRetentionUnit: config.LogRetention.Unit,
	}}
}

func fromMysqldbConfig(d *schema.ResourceData) (*gqlsla.MysqldbSlaConfig, error) {
	block, ok := d.GetOk(shared.KeyMySQLDBConfig)
	if !ok {
		return nil, nil
	}

	if len(block.([]any)) == 0 || block.([]any)[0] == nil {
		return nil, nil
	}

	config := block.([]any)[0].(map[string]any)
	return &gqlsla.MysqldbSlaConfig{
		LogFrequency: gqlsla.RetentionDuration{
			Duration: config[shared.KeyFrequency].(int),
			Unit:     gqlsla.RetentionUnit(config[shared.KeyFrequencyUnit].(string)),
		},
		LogRetention: gqlsla.RetentionDuration{
			Duration: config[shared.KeyRetention].(int),
			Unit:     gqlsla.RetentionUnit(config[shared.KeyRetentionUnit].(string)),
		},
	}, nil
}

func toMysqldbConfig(config *gqlsla.MysqldbSlaConfig) []any {
	if config == nil {
		return nil
	}

	return []any{map[string]any{
		shared.KeyFrequency:     config.LogFrequency.Duration,
		shared.KeyFrequencyUnit: config.LogFrequency.Unit,
		shared.KeyRetention:     config.LogRetention.Duration,
		shared.KeyRetentionUnit: config.LogRetention.Unit,
	}}
}

func fromInformixConfig(d *schema.ResourceData) (*gqlsla.InformixSlaConfig, error) {
	block, ok := d.GetOk(shared.KeyInformixConfig)
	if !ok {
		return nil, nil
	}

	if len(block.([]any)) == 0 || block.([]any)[0] == nil {
		return nil, nil
	}

	config := block.([]any)[0].(map[string]any)
	informixConfig := &gqlsla.InformixSlaConfig{}

	if freq, ok := config[shared.KeyIncrementalFrequency].(int); ok && freq > 0 {
		informixConfig.IncrementalFrequency = gqlsla.RetentionDuration{
			Duration: freq,
			Unit:     gqlsla.RetentionUnit(config[shared.KeyIncrementalFrequencyUnit].(string)),
		}
	}
	if ret, ok := config[shared.KeyIncrementalRetention].(int); ok && ret > 0 {
		informixConfig.IncrementalRetention = gqlsla.RetentionDuration{
			Duration: ret,
			Unit:     gqlsla.RetentionUnit(config[shared.KeyIncrementalRetentionUnit].(string)),
		}
	}
	if freq, ok := config[shared.KeyFrequency].(int); ok && freq > 0 {
		informixConfig.LogFrequency = gqlsla.RetentionDuration{
			Duration: freq,
			Unit:     gqlsla.RetentionUnit(config[shared.KeyFrequencyUnit].(string)),
		}
	}
	if ret, ok := config[shared.KeyRetention].(int); ok && ret > 0 {
		informixConfig.LogRetention = gqlsla.RetentionDuration{
			Duration: ret,
			Unit:     gqlsla.RetentionUnit(config[shared.KeyRetentionUnit].(string)),
		}
	}

	return informixConfig, nil
}

func toInformixConfig(config *gqlsla.InformixSlaConfig) []any {
	if config == nil {
		return nil
	}

	result := map[string]any{
		shared.KeyIncrementalFrequencyUnit: string(gqlsla.Days),
		shared.KeyIncrementalRetentionUnit: string(gqlsla.Days),
		shared.KeyFrequencyUnit:            string(gqlsla.Days),
		shared.KeyRetentionUnit:            string(gqlsla.Days),
	}
	if config.IncrementalFrequency.Duration > 0 {
		result[shared.KeyIncrementalFrequency] = config.IncrementalFrequency.Duration
		result[shared.KeyIncrementalFrequencyUnit] = string(config.IncrementalFrequency.Unit)
	}
	if config.IncrementalRetention.Duration > 0 {
		result[shared.KeyIncrementalRetention] = config.IncrementalRetention.Duration
		result[shared.KeyIncrementalRetentionUnit] = string(config.IncrementalRetention.Unit)
	}
	if config.LogFrequency.Duration > 0 {
		result[shared.KeyFrequency] = config.LogFrequency.Duration
		result[shared.KeyFrequencyUnit] = string(config.LogFrequency.Unit)
	}
	if config.LogRetention.Duration > 0 {
		result[shared.KeyRetention] = config.LogRetention.Duration
		result[shared.KeyRetentionUnit] = string(config.LogRetention.Unit)
	}

	return []any{result}
}

func fromGcpCloudSqlConfig(d *schema.ResourceData) (*gqlsla.GcpCloudSqlConfig, error) {
	block, ok := d.GetOk(shared.KeyGCPCloudSQLConfig)
	if !ok {
		return nil, nil
	}

	if len(block.([]any)) == 0 || block.([]any)[0] == nil {
		return nil, nil
	}

	config := block.([]any)[0].(map[string]any)
	return &gqlsla.GcpCloudSqlConfig{
		LogRetention: gqlsla.RetentionDuration{
			Duration: config[shared.KeyLogRetention].(int),
			Unit:     gqlsla.RetentionUnit(config[shared.KeyLogRetentionUnit].(string)),
		},
	}, nil
}

func toGcpCloudSqlConfig(config *gqlsla.GcpCloudSqlConfig) []any {
	if config == nil {
		return nil
	}

	return []any{map[string]any{
		shared.KeyLogRetention:     config.LogRetention.Duration,
		shared.KeyLogRetentionUnit: config.LogRetention.Unit,
	}}
}

func fromNcdConfig(d *schema.ResourceData) (*gqlsla.NcdSlaConfig, error) {
	block, ok := d.GetOk(shared.KeyNCDConfig)
	if !ok {
		return nil, nil
	}

	if len(block.([]any)) == 0 || block.([]any)[0] == nil {
		return nil, nil
	}

	config := block.([]any)[0].(map[string]any)
	ncdConfig := &gqlsla.NcdSlaConfig{}

	parseUUIDs := func(key string) []uuid.UUID {
		if locs, ok := config[key].([]any); ok && len(locs) > 0 {
			var uuids []uuid.UUID
			for _, loc := range locs {
				if id, err := uuid.Parse(loc.(string)); err == nil {
					uuids = append(uuids, id)
				}
			}
			return uuids
		}
		return nil
	}

	ncdConfig.MinutelyBackupLocations = parseUUIDs(shared.KeyMinutelyBackupLocations)
	ncdConfig.HourlyBackupLocations = parseUUIDs(shared.KeyHourlyBackupLocations)
	ncdConfig.DailyBackupLocations = parseUUIDs(shared.KeyDailyBackupLocations)
	ncdConfig.WeeklyBackupLocations = parseUUIDs(shared.KeyWeeklyBackupLocations)
	ncdConfig.MonthlyBackupLocations = parseUUIDs(shared.KeyMonthlyBackupLocations)
	ncdConfig.QuarterlyBackupLocations = parseUUIDs(shared.KeyQuarterlyBackupLocations)
	ncdConfig.YearlyBackupLocations = parseUUIDs(shared.KeyYearlyBackupLocations)

	return ncdConfig, nil
}

func toNcdConfig(config *gqlsla.NcdSlaConfig) []any {
	if config == nil {
		return nil
	}

	uuidsToStrings := func(uuids []uuid.UUID) []any {
		if len(uuids) == 0 {
			return nil
		}
		var strs []any
		for _, id := range uuids {
			strs = append(strs, id.String())
		}
		return strs
	}

	result := map[string]any{}
	if locs := uuidsToStrings(config.MinutelyBackupLocations); locs != nil {
		result[shared.KeyMinutelyBackupLocations] = locs
	}
	if locs := uuidsToStrings(config.HourlyBackupLocations); locs != nil {
		result[shared.KeyHourlyBackupLocations] = locs
	}
	if locs := uuidsToStrings(config.DailyBackupLocations); locs != nil {
		result[shared.KeyDailyBackupLocations] = locs
	}
	if locs := uuidsToStrings(config.WeeklyBackupLocations); locs != nil {
		result[shared.KeyWeeklyBackupLocations] = locs
	}
	if locs := uuidsToStrings(config.MonthlyBackupLocations); locs != nil {
		result[shared.KeyMonthlyBackupLocations] = locs
	}
	if locs := uuidsToStrings(config.QuarterlyBackupLocations); locs != nil {
		result[shared.KeyQuarterlyBackupLocations] = locs
	}
	if locs := uuidsToStrings(config.YearlyBackupLocations); locs != nil {
		result[shared.KeyYearlyBackupLocations] = locs
	}

	return []any{result}
}

func fromBackupLocation(locations []any) []gqlsla.BackupLocationSpec {
	var specs []gqlsla.BackupLocationSpec
	for _, l := range locations {
		l := l.(map[string]any)
		groupID, err := uuid.Parse(l[shared.KeyArchivalGroupID].(string))
		if err != nil {
			return nil
		}
		specs = append(specs, gqlsla.BackupLocationSpec{
			ArchivalGroupID: groupID,
		})
	}
	return specs
}

func toBackupLocations(slaDomain gqlsla.Domain, existing []any) ([]any, error) {
	blocks := make(map[string]map[string]any)
	for _, spec := range slaDomain.BackupLocationSpecs {
		id := spec.ArchivalGroup.ID
		if blocks[id] != nil {
			return nil, fmt.Errorf("archival location %q used multiple times", id)
		}
		blocks[id] = map[string]any{
			shared.KeyArchivalGroupID: id,
		}
	}

	// Preserve order from existing, then add new ones to the end.
	var sorted []any
	for _, old := range existing {
		id := old.(map[string]any)[shared.KeyArchivalGroupID].(string)
		if block, ok := blocks[id]; ok {
			sorted = append(sorted, block)
			delete(blocks, id)
		}
	}

	// Add remaining blocks in the order they appear in backupLocationSpecs.
	for _, spec := range slaDomain.BackupLocationSpecs {
		id := spec.ArchivalGroup.ID
		if _, ok := blocks[id]; !ok {
			continue
		}
		sorted = append(sorted, blocks[id])
	}

	// AWS S3 fallback when multiple backup locations are not enabled.
	if len(sorted) == 0 && slaDomain.ObjectSpecificConfigs.AWSS3Config != nil {
		sorted = append(sorted, map[string]any{
			shared.KeyArchivalGroupID: slaDomain.ObjectSpecificConfigs.AWSS3Config.ArchivalLocationID.String(),
		})
	}
	return sorted, nil
}

func fromDailySchedule(d *schema.ResourceData) *gqlsla.DailySnapshotSchedule {
	data, ok := d.GetOk(shared.KeyDailySchedule)
	if !ok {
		return nil
	}

	schedule := data.([]any)[0].(map[string]any)
	return &gqlsla.DailySnapshotSchedule{
		BasicSchedule: gqlsla.BasicSnapshotSchedule{
			Frequency:     schedule[shared.KeyFrequency].(int),
			Retention:     schedule[shared.KeyRetention].(int),
			RetentionUnit: gqlsla.RetentionUnit(schedule[shared.KeyRetentionUnit].(string)),
		},
	}
}

func toDailySchedule(slaDomain gqlsla.Domain) []any {
	if slaDomain.SnapshotSchedule.Daily == nil {
		return nil
	}

	return []any{map[string]any{
		shared.KeyFrequency:     slaDomain.SnapshotSchedule.Daily.BasicSchedule.Frequency,
		shared.KeyRetention:     slaDomain.SnapshotSchedule.Daily.BasicSchedule.Retention,
		shared.KeyRetentionUnit: slaDomain.SnapshotSchedule.Daily.BasicSchedule.RetentionUnit,
	}}
}

func fromHourlySchedule(d *schema.ResourceData) *gqlsla.HourlySnapshotSchedule {
	data, ok := d.GetOk(shared.KeyHourlySchedule)
	if !ok {
		return nil
	}

	schedule := data.([]any)[0].(map[string]any)
	return &gqlsla.HourlySnapshotSchedule{
		BasicSchedule: gqlsla.BasicSnapshotSchedule{
			Frequency:     schedule[shared.KeyFrequency].(int),
			Retention:     schedule[shared.KeyRetention].(int),
			RetentionUnit: gqlsla.RetentionUnit(schedule[shared.KeyRetentionUnit].(string)),
		},
	}
}

func toHourlySchedule(slaDomain gqlsla.Domain) []any {
	if slaDomain.SnapshotSchedule.Hourly == nil {
		return nil
	}

	return []any{map[string]any{
		shared.KeyFrequency:     slaDomain.SnapshotSchedule.Hourly.BasicSchedule.Frequency,
		shared.KeyRetention:     slaDomain.SnapshotSchedule.Hourly.BasicSchedule.Retention,
		shared.KeyRetentionUnit: slaDomain.SnapshotSchedule.Hourly.BasicSchedule.RetentionUnit,
	}}
}

func fromMinuteSchedule(d *schema.ResourceData) *gqlsla.MinuteSnapshotSchedule {
	data, ok := d.GetOk(shared.KeyMinuteSchedule)
	if !ok {
		return nil
	}

	schedule := data.([]any)[0].(map[string]any)
	return &gqlsla.MinuteSnapshotSchedule{
		BasicSchedule: gqlsla.BasicSnapshotSchedule{
			Frequency:     schedule[shared.KeyFrequency].(int),
			Retention:     schedule[shared.KeyRetention].(int),
			RetentionUnit: gqlsla.RetentionUnit(schedule[shared.KeyRetentionUnit].(string)),
		},
	}
}

func toMinuteSchedule(slaDomain gqlsla.Domain) []any {
	if slaDomain.SnapshotSchedule.Minute == nil {
		return nil
	}

	return []any{map[string]any{
		shared.KeyFrequency:     slaDomain.SnapshotSchedule.Minute.BasicSchedule.Frequency,
		shared.KeyRetention:     slaDomain.SnapshotSchedule.Minute.BasicSchedule.Retention,
		shared.KeyRetentionUnit: slaDomain.SnapshotSchedule.Minute.BasicSchedule.RetentionUnit,
	}}
}

func fromMonthlySchedule(d *schema.ResourceData) *gqlsla.MonthlySnapshotSchedule {
	data, ok := d.GetOk(shared.KeyMonthlySchedule)
	if !ok {
		return nil
	}

	schedule := data.([]any)[0].(map[string]any)
	return &gqlsla.MonthlySnapshotSchedule{
		BasicSchedule: gqlsla.BasicSnapshotSchedule{
			Frequency:     schedule[shared.KeyFrequency].(int),
			Retention:     schedule[shared.KeyRetention].(int),
			RetentionUnit: gqlsla.RetentionUnit(schedule[shared.KeyRetentionUnit].(string)),
		},
		DayOfMonth: gqlsla.DayOfMonth(schedule[shared.KeyDayOfMonth].(string)),
	}
}

func toMonthlySchedule(slaDomain gqlsla.Domain) []any {
	if slaDomain.SnapshotSchedule.Monthly == nil {
		return nil
	}

	return []any{map[string]any{
		shared.KeyFrequency:     slaDomain.SnapshotSchedule.Monthly.BasicSchedule.Frequency,
		shared.KeyRetention:     slaDomain.SnapshotSchedule.Monthly.BasicSchedule.Retention,
		shared.KeyRetentionUnit: slaDomain.SnapshotSchedule.Monthly.BasicSchedule.RetentionUnit,
		shared.KeyDayOfMonth:    slaDomain.SnapshotSchedule.Monthly.DayOfMonth,
	}}
}

func fromQuarterlySchedule(d *schema.ResourceData) *gqlsla.QuarterlySnapshotSchedule {
	data, ok := d.GetOk(shared.KeyQuarterlySchedule)
	if !ok {
		return nil
	}

	schedule := data.([]any)[0].(map[string]any)
	return &gqlsla.QuarterlySnapshotSchedule{
		BasicSchedule: gqlsla.BasicSnapshotSchedule{
			Frequency:     schedule[shared.KeyFrequency].(int),
			Retention:     schedule[shared.KeyRetention].(int),
			RetentionUnit: gqlsla.RetentionUnit(schedule[shared.KeyRetentionUnit].(string)),
		},
		DayOfQuarter:      gqlsla.DayOfQuarter(schedule[shared.KeyDayOfQuarter].(string)),
		QuarterStartMonth: gqlsla.Month(schedule[shared.KeyQuarterStartMonth].(string)),
	}
}

func toQuarterlySchedule(slaDomain gqlsla.Domain) []any {
	if slaDomain.SnapshotSchedule.Quarterly == nil {
		return nil
	}

	return []any{map[string]any{
		shared.KeyFrequency:         slaDomain.SnapshotSchedule.Quarterly.BasicSchedule.Frequency,
		shared.KeyRetention:         slaDomain.SnapshotSchedule.Quarterly.BasicSchedule.Retention,
		shared.KeyRetentionUnit:     slaDomain.SnapshotSchedule.Quarterly.BasicSchedule.RetentionUnit,
		shared.KeyDayOfQuarter:      slaDomain.SnapshotSchedule.Quarterly.DayOfQuarter,
		shared.KeyQuarterStartMonth: slaDomain.SnapshotSchedule.Quarterly.QuarterStartMonth,
	}}
}

func fromWeeklySchedule(d *schema.ResourceData) *gqlsla.WeeklySnapshotSchedule {
	data, ok := d.GetOk(shared.KeyWeeklySchedule)
	if !ok {
		return nil
	}

	schedule := data.([]any)[0].(map[string]any)
	weeklySchedule := &gqlsla.WeeklySnapshotSchedule{
		BasicSchedule: gqlsla.BasicSnapshotSchedule{
			Frequency:     schedule[shared.KeyFrequency].(int),
			Retention:     schedule[shared.KeyRetention].(int),
			RetentionUnit: gqlsla.RetentionUnit(schedule[shared.KeyRetentionUnit].(string)),
		},
	}

	// Only set DayOfWeek if it's provided. For M365 Backup Storage SLAs,
	// the day_of_week field should be omitted.
	if dayOfWeek, ok := schedule[shared.KeyDayOfWeek].(string); ok && dayOfWeek != "" {
		weeklySchedule.DayOfWeek = gqlsla.Day(dayOfWeek)
	}

	return weeklySchedule
}

func toWeeklySchedule(slaDomain gqlsla.Domain) []any {
	if slaDomain.SnapshotSchedule.Weekly == nil {
		return nil
	}

	return []any{map[string]any{
		shared.KeyFrequency:     slaDomain.SnapshotSchedule.Weekly.BasicSchedule.Frequency,
		shared.KeyRetention:     slaDomain.SnapshotSchedule.Weekly.BasicSchedule.Retention,
		shared.KeyRetentionUnit: slaDomain.SnapshotSchedule.Weekly.BasicSchedule.RetentionUnit,
		shared.KeyDayOfWeek:     slaDomain.SnapshotSchedule.Weekly.DayOfWeek,
	}}
}

func fromYearlySchedule(d *schema.ResourceData) *gqlsla.YearlySnapshotSchedule {
	data, ok := d.GetOk(shared.KeyYearlySchedule)
	if !ok {
		return nil
	}

	schedule := data.([]any)[0].(map[string]any)
	return &gqlsla.YearlySnapshotSchedule{
		BasicSchedule: gqlsla.BasicSnapshotSchedule{
			Frequency:     schedule[shared.KeyFrequency].(int),
			Retention:     schedule[shared.KeyRetention].(int),
			RetentionUnit: gqlsla.RetentionUnit(schedule[shared.KeyRetentionUnit].(string)),
		},
		DayOfYear:      gqlsla.DayOfYear(schedule[shared.KeyDayOfYear].(string)),
		YearStartMonth: gqlsla.Month(schedule[shared.KeyYearStartMonth].(string)),
	}
}

func toYearlySchedule(slaDomain gqlsla.Domain) []any {
	if slaDomain.SnapshotSchedule.Yearly == nil {
		return nil
	}

	return []any{map[string]any{
		shared.KeyFrequency:      slaDomain.SnapshotSchedule.Yearly.BasicSchedule.Frequency,
		shared.KeyRetention:      slaDomain.SnapshotSchedule.Yearly.BasicSchedule.Retention,
		shared.KeyRetentionUnit:  slaDomain.SnapshotSchedule.Yearly.BasicSchedule.RetentionUnit,
		shared.KeyDayOfYear:      slaDomain.SnapshotSchedule.Yearly.DayOfYear,
		shared.KeyYearStartMonth: slaDomain.SnapshotSchedule.Yearly.YearStartMonth,
	}}
}

func toRetentionLock(slaDomain gqlsla.Domain) []any {
	if !slaDomain.RetentionLock {
		return nil
	}

	mode := slaDomain.RetentionLockMode
	if mode != gqlsla.Compliance && mode != gqlsla.Protection {
		mode = gqlsla.NoLock
	}

	// Set acknowledgment to true if mode is COMPLIANCE, false otherwise
	// This ensures the state reflects the requirement
	acknowledged := mode == gqlsla.Compliance

	return []any{map[string]any{
		shared.KeyMode: mode,
		shared.KeyRetentionLockComplianceAcknowledgment: acknowledged,
	}}
}
