package rds

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/rds"
	"github.com/aws/aws-sdk-go-v2/service/rds/types"
)

// Details is a database with how it is set up.
type Details struct {
	Database Database `json:"database"`
	// Members are the instances of a cluster, the writer first.
	Members []Database `json:"members"`
	Created *time.Time `json:"created"`
	// Endpoint is the host name to connect to, or empty while there is none.
	Endpoint string `json:"endpoint"`
	// ReaderEndpoint leads to the instances of a cluster that can only be read.
	ReaderEndpoint string `json:"readerEndpoint"`
	// Hosts are all names that lead to the database, also through its cluster. For a
	// cluster, they are also those of its instances.
	Hosts []string `json:"hosts"`
	Port  int      `json:"port"`
	// Schema is the name of the database that was created with it, or empty.
	Schema string `json:"schema"`
	User   string `json:"user"`
	// Secret is the ARN of the secret with the password, if RDS manages one. All
	// instances of a cluster share it.
	Secret string `json:"secret"`
	// Class is such as db.r6g.large. It is empty for a cluster whose instances
	// have classes of their own.
	Class string `json:"class"`
	// Zones begin with the one in which the database runs at the moment.
	Zones []string `json:"zones"`
	// Standby is true if another zone takes over when this one fails.
	Standby     bool   `json:"standby"`
	StorageType string `json:"storageType"`
	Encrypted   bool   `json:"encrypted"`
	KMSKey      string `json:"kmsKey"`
	// Public is true if the database has an address in the internet.
	Public bool `json:"public"`
	// Protected is true if the database cannot be deleted.
	Protected bool `json:"protected"`
	// AutoUpgrade is true if AWS installs minor versions.
	AutoUpgrade bool   `json:"autoUpgrade"`
	Backup      Backup `json:"backup"`
	// MaintenanceWindow is when AWS works on it, such as sun:05:00-sun:06:00 in UTC.
	MaintenanceWindow string `json:"maintenanceWindow"`
	// CertificateEnd is when the certificate for encrypted connections expires.
	CertificateEnd *time.Time `json:"certificateEnd"`
	// LogGroups are where the database writes its logs in CloudWatch.
	LogGroups []string `json:"logGroups"`
	// Source is what a read replica gets its data from, and Replicas are those of
	// this one. They are ARNs.
	Source   string   `json:"source"`
	Replicas []string `json:"replicas"`
	// Pending are changes that wait for the next maintenance or restart.
	Pending []Pending `json:"pending"`
	// NeedsRestart is true if changed parameters only apply after a restart.
	NeedsRestart bool `json:"needsRestart"`
	// The errors say why parts are missing. Each needs a permission of its own.
	ClusterError     string `json:"clusterError"`
	MembersError     string `json:"membersError"`
	MaintenanceError string `json:"maintenanceError"`
}

// Backup is how far back a database can be restored.
type Backup struct {
	// Days is 0 if there are no automatic backups.
	Days int `json:"days"`
	// Window is when they are made, such as 03:00-04:00 in UTC.
	Window string `json:"window"`
	// Latest is the last second that can be restored, or nil.
	Latest *time.Time `json:"latest"`
}

// Setting is something that changes.
type Setting string

const (
	SettingClass       Setting = "class"
	SettingStorage     Setting = "storage" // GiB
	SettingStorageType Setting = "storageType"
	SettingVersion     Setting = "version"
	SettingStandby     Setting = "standby" // true or false
	SettingPort        Setting = "port"
	SettingBackupDays  Setting = "backupDays"
	SettingCertificate Setting = "certificate"
	SettingName        Setting = "name"
	SettingIOPS        Setting = "iops"
	// SettingPassword has no value.
	SettingPassword Setting = "password"
)

// Pending is the new value of a setting that does not apply yet.
type Pending struct {
	Setting Setting `json:"setting"`
	Value   string  `json:"value"`
}

const (
	instanceType = "db"
	clusterType  = "cluster"
)

// parseARN returns whether an ARN is that of a cluster, and its name.
func parseARN(arn string) (isCluster bool, name string, err error) {
	parts := strings.SplitN(arn, ":", 7)
	if len(parts) < 7 || parts[2] != "rds" || parts[5] != instanceType && parts[5] != clusterType {
		return false, "", fmt.Errorf("RDS: %q is no ARN of a database", arn)
	}
	return parts[5] == clusterType, parts[6], nil
}

// Details returns a database, given its ARN.
func (s *Service) Details(ctx context.Context, stageID, arn string) (Details, error) {
	isCluster, name, err := parseARN(arn)
	if err != nil {
		return Details{}, err
	}
	c, err := s.client(stageID)
	if err != nil {
		return Details{}, err
	}
	read := instanceDetails
	if isCluster {
		read = clusterDetails
	}
	d, err := read(ctx, c.rds, name)
	if err != nil {
		return Details{}, err
	}
	due, err := maintenance(ctx, c.rds)
	if err != nil {
		d.MaintenanceError = err.Error()
	}
	d.Database.addMaintenance(due)
	for i := range d.Members {
		d.Members[i].addMaintenance(due)
	}
	return d, ctx.Err()
}

func instanceDetails(ctx context.Context, client rdsAPI, name string) (Details, error) {
	i, err := readInstance(ctx, client, name)
	if err != nil {
		return Details{}, err
	}
	arn := aws.ToString(i.DBInstanceArn)
	d := Details{
		Database: newInstance(i), Members: []Database{}, Created: i.InstanceCreateTime, Port: int(aws.ToInt32(i.DbInstancePort)),
		Schema: aws.ToString(i.DBName), User: aws.ToString(i.MasterUsername), Secret: secretOf(i.MasterUserSecret), Class: aws.ToString(i.DBInstanceClass),
		Zones: zonesOf(i.AvailabilityZone, i.SecondaryAvailabilityZone), Standby: aws.ToBool(i.MultiAZ), StorageType: aws.ToString(i.StorageType),
		Encrypted: aws.ToBool(i.StorageEncrypted), KMSKey: aws.ToString(i.KmsKeyId), Public: aws.ToBool(i.PubliclyAccessible),
		Protected: aws.ToBool(i.DeletionProtection), AutoUpgrade: aws.ToBool(i.AutoMinorVersionUpgrade),
		Backup:            Backup{Days: int(aws.ToInt32(i.BackupRetentionPeriod)), Window: aws.ToString(i.PreferredBackupWindow), Latest: i.LatestRestorableTime},
		MaintenanceWindow: aws.ToString(i.PreferredMaintenanceWindow), LogGroups: logGroups("instance", name, i.EnabledCloudwatchLogsExports),
		Source:   firstOf(siblings(arn, instanceType, aws.ToString(i.ReadReplicaSourceDBInstanceIdentifier)), siblings(arn, clusterType, aws.ToString(i.ReadReplicaSourceDBClusterIdentifier))),
		Replicas: append(siblings(arn, instanceType, i.ReadReplicaDBInstanceIdentifiers...), siblings(arn, clusterType, i.ReadReplicaDBClusterIdentifiers...)...),
		Pending:  pendingOf(i.PendingModifiedValues),
		NeedsRestart: slices.ContainsFunc(i.DBParameterGroups, func(g types.DBParameterGroupStatus) bool {
			return aws.ToString(g.ParameterApplyStatus) == pendingReboot
		}),
	}
	if i.Endpoint != nil { // missing while the database is created
		d.Endpoint, d.Port = aws.ToString(i.Endpoint.Address), int(aws.ToInt32(i.Endpoint.Port))
	}
	d.Hosts = hosts(d.Endpoint)
	if i.CertificateDetails != nil {
		d.CertificateEnd = i.CertificateDetails.ValidTill
	}
	if cluster := d.Database.Cluster; cluster != "" {
		// All instances of a cluster share its log groups.
		d.LogGroups = logGroups("cluster", cluster, i.EnabledCloudwatchLogsExports)
		c, err := readCluster(ctx, client, cluster)
		if err != nil {
			d.ClusterError = err.Error()
		} else {
			d.Database.Writer = writersOf([]types.DBCluster{c})[name]
			d.Secret = secretOf(c.MasterUserSecret)
			names := append([]string{d.Endpoint}, c.CustomEndpoints...)
			if d.Database.Writer {
				names = append(names, aws.ToString(c.Endpoint))
			}
			// Without any other instance, the writer is also the one to read from.
			if !d.Database.Writer || len(c.DBClusterMembers) == 1 {
				names = append(names, aws.ToString(c.ReaderEndpoint))
			}
			d.Hosts = hosts(names...)
		}
	}
	return d, nil
}

func clusterDetails(ctx context.Context, client rdsAPI, name string) (Details, error) {
	c, err := readCluster(ctx, client, name)
	if err != nil {
		return Details{}, err
	}
	arn := aws.ToString(c.DBClusterArn)
	d := Details{
		Database: newCluster(c), Members: []Database{}, Created: c.ClusterCreateTime, Endpoint: aws.ToString(c.Endpoint), ReaderEndpoint: aws.ToString(c.ReaderEndpoint),
		Port: int(aws.ToInt32(c.Port)), Schema: aws.ToString(c.DatabaseName), User: aws.ToString(c.MasterUsername), Secret: secretOf(c.MasterUserSecret),
		Class: aws.ToString(c.DBClusterInstanceClass), Zones: append([]string{}, c.AvailabilityZones...), Standby: aws.ToBool(c.MultiAZ), StorageType: aws.ToString(c.StorageType),
		Encrypted: aws.ToBool(c.StorageEncrypted), KMSKey: aws.ToString(c.KmsKeyId), Public: aws.ToBool(c.PubliclyAccessible),
		Protected: aws.ToBool(c.DeletionProtection), AutoUpgrade: aws.ToBool(c.AutoMinorVersionUpgrade),
		Backup:            Backup{Days: int(aws.ToInt32(c.BackupRetentionPeriod)), Window: aws.ToString(c.PreferredBackupWindow), Latest: c.LatestRestorableTime},
		MaintenanceWindow: aws.ToString(c.PreferredMaintenanceWindow), LogGroups: logGroups("cluster", name, c.EnabledCloudwatchLogsExports),
		Source: firstOf(siblings(arn, clusterType, aws.ToString(c.ReplicationSourceIdentifier))), Replicas: siblings(arn, clusterType, c.ReadReplicaIdentifiers...), Pending: pendingOfCluster(c.PendingModifiedValues),
		NeedsRestart: slices.ContainsFunc(c.DBClusterMembers, func(m types.DBClusterMember) bool {
			return aws.ToString(m.DBClusterParameterGroupStatus) == pendingReboot
		}),
	}
	if c.CertificateDetails != nil {
		d.CertificateEnd = c.CertificateDetails.ValidTill
	}
	d.Hosts = hosts(append([]string{d.Endpoint, d.ReaderEndpoint}, c.CustomEndpoints...)...)
	instances, err := readInstances(ctx, client, name)
	if err != nil {
		d.MembersError = err.Error()
		return d, nil
	}
	for _, i := range instances {
		if i.Endpoint != nil {
			d.Hosts = append(d.Hosts, hosts(aws.ToString(i.Endpoint.Address))...)
		}
	}
	d.Members = append(d.Members, arranged(instances, []types.DBCluster{c})[1:]...)
	return d, nil
}

func readInstance(ctx context.Context, client rdsAPI, name string) (types.DBInstance, error) {
	out, err := client.DescribeDBInstances(ctx, &rds.DescribeDBInstancesInput{DBInstanceIdentifier: &name})
	if err != nil {
		return types.DBInstance{}, err
	}
	if len(out.DBInstances) == 0 {
		return types.DBInstance{}, &types.DBInstanceNotFoundFault{}
	}
	return out.DBInstances[0], nil
}

func readCluster(ctx context.Context, client rdsAPI, name string) (types.DBCluster, error) {
	out, err := client.DescribeDBClusters(ctx, &rds.DescribeDBClustersInput{DBClusterIdentifier: &name})
	if err != nil {
		return types.DBCluster{}, err
	}
	if len(out.DBClusters) == 0 {
		return types.DBCluster{}, &types.DBClusterNotFoundFault{}
	}
	return out.DBClusters[0], nil
}

// pendingReboot is the status of a parameter group whose changes need a restart.
const pendingReboot = "pending-reboot"

func secretOf(secret *types.MasterUserSecret) string {
	if secret == nil {
		return ""
	}
	return aws.ToString(secret.SecretArn)
}

// hosts leaves out those that do not exist, or not yet.
func hosts(names ...string) []string {
	return slices.DeleteFunc(append([]string{}, names...), func(name string) bool { return name == "" })
}

func zonesOf(zones ...*string) []string {
	found := []string{}
	for _, zone := range zones {
		if zone != nil {
			found = append(found, *zone)
		}
	}
	return found
}

func firstOf(lists ...[]string) string {
	for _, list := range lists {
		if len(list) > 0 {
			return list[0]
		}
	}
	return ""
}

// siblings returns the ARNs of databases of a type. AWS only names those in the
// account and region of arn, and writes the whole ARN for others.
func siblings(arn, kind string, names ...string) []string {
	found := []string{}
	for _, name := range names {
		switch {
		case name == "":
		case strings.HasPrefix(name, "arn:"):
			found = append(found, name)
		default:
			found = append(found, strings.Join(append(strings.Split(arn, ":")[:5:5], kind, name), ":"))
		}
	}
	return found
}

func logGroups(kind, name string, logs []string) []string {
	groups := []string{}
	for _, log := range logs {
		groups = append(groups, "/aws/rds/"+kind+"/"+name+"/"+log)
	}
	return groups
}

// pendingList collects the values that are set.
type pendingList []Pending

func (l *pendingList) text(setting Setting, value *string) {
	if value != nil {
		*l = append(*l, Pending{setting, *value})
	}
}

func (l *pendingList) number(setting Setting, value *int32) {
	if value != nil {
		*l = append(*l, Pending{setting, strconv.Itoa(int(*value))})
	}
}

func (l *pendingList) password(value *string) {
	if value != nil {
		*l = append(*l, Pending{SettingPassword, ""})
	}
}

func pendingOf(v *types.PendingModifiedValues) []Pending {
	list := pendingList{}
	if v == nil {
		return list
	}
	list.text(SettingName, v.DBInstanceIdentifier)
	list.text(SettingClass, v.DBInstanceClass)
	list.text(SettingVersion, v.EngineVersion)
	list.number(SettingStorage, v.AllocatedStorage)
	list.text(SettingStorageType, v.StorageType)
	list.number(SettingIOPS, v.Iops)
	if v.MultiAZ != nil {
		list = append(list, Pending{SettingStandby, strconv.FormatBool(*v.MultiAZ)})
	}
	list.number(SettingPort, v.Port)
	list.number(SettingBackupDays, v.BackupRetentionPeriod)
	list.text(SettingCertificate, v.CACertificateIdentifier)
	list.password(v.MasterUserPassword)
	return list
}

func pendingOfCluster(v *types.ClusterPendingModifiedValues) []Pending {
	list := pendingList{}
	if v == nil {
		return list
	}
	list.text(SettingName, v.DBClusterIdentifier)
	list.text(SettingVersion, v.EngineVersion)
	list.number(SettingStorage, v.AllocatedStorage)
	list.text(SettingStorageType, v.StorageType)
	list.number(SettingIOPS, v.Iops)
	list.number(SettingBackupDays, v.BackupRetentionPeriod)
	list.password(v.MasterUserPassword)
	return list
}

// Event is something that has happened to a database.
type Event struct {
	At         time.Time `json:"at"`
	Message    string    `json:"message"`
	Categories []string  `json:"categories"`
}

// eventAge is how long AWS keeps events.
const eventAge = 14 * 24 * time.Hour

// Events returns what has happened to a database in the last 14 days, latest first.
func (s *Service) Events(ctx context.Context, stageID, arn string) ([]Event, error) {
	isCluster, name, err := parseARN(arn)
	if err != nil {
		return nil, err
	}
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	source := types.SourceTypeDbInstance
	if isCluster {
		source = types.SourceTypeDbCluster
	}
	events := []Event{}
	pages := rds.NewDescribeEventsPaginator(c.rds, &rds.DescribeEventsInput{SourceIdentifier: &name, SourceType: source, Duration: aws.Int32(int32(eventAge.Minutes()))})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, e := range page.Events {
			events = append(events, Event{At: aws.ToTime(e.Date), Message: aws.ToString(e.Message), Categories: append([]string{}, e.EventCategories...)})
		}
	}
	slices.SortStableFunc(events, func(a, b Event) int { return b.At.Compare(a.At) })
	return events, nil
}
