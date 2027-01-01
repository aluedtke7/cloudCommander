package rds

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	cloudwatchtypes "github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
	"github.com/aws/aws-sdk-go-v2/service/rds"
	"github.com/aws/aws-sdk-go-v2/service/rds/types"

	"github.com/aluedtke7/cloudCommander/internal/metrics"
	"github.com/aluedtke7/cloudCommander/internal/uses"
)

const (
	databaseARN = "arn:aws:rds:eu-central-1:111122223333:db:"
	clusterARN  = "arn:aws:rds:eu-central-1:111122223333:cluster:"
)

var errDenied = errors.New("denied")

// fakeAWS returns two entries per page.
type fakeAWS struct {
	instances   []types.DBInstance
	clusters    []types.DBCluster
	maintenance []types.ResourcePendingMaintenanceActions
	events      []types.Event
	points      map[string][]metrics.Point // by instance, metric and statistic
	denied      map[string]error           // by call
	asked       *rds.DescribeEventsInput
	variables   map[string]string // by name, each of a function of the same name
	changes     []string
	snapshots   []types.DBSnapshot
	ofClusters  []types.DBClusterSnapshot
	atStart     map[string]string // by name, each of a service
}

// page returns two of the entries, and the marker of those that follow.
func page[T any](all []T, marker *string) ([]T, *string) {
	first, _ := strconv.Atoi(aws.ToString(marker))
	end := min(first+2, len(all))
	if end < len(all) {
		return all[first:end], aws.String(strconv.Itoa(end))
	}
	return all[first:end], nil
}

func (f *fakeAWS) DescribeDBInstances(_ context.Context, in *rds.DescribeDBInstancesInput, _ ...func(*rds.Options)) (*rds.DescribeDBInstancesOutput, error) {
	found := slices.DeleteFunc(slices.Clone(f.instances), func(i types.DBInstance) bool {
		return in.DBInstanceIdentifier != nil && *i.DBInstanceIdentifier != *in.DBInstanceIdentifier ||
			len(in.Filters) > 0 && (*in.Filters[0].Name != "db-cluster-id" || aws.ToString(i.DBClusterIdentifier) != in.Filters[0].Values[0])
	})
	entries, marker := page(found, in.Marker)
	return &rds.DescribeDBInstancesOutput{DBInstances: entries, Marker: marker}, f.denied["DescribeDBInstances"]
}

func (f *fakeAWS) DescribeDBClusters(_ context.Context, in *rds.DescribeDBClustersInput, _ ...func(*rds.Options)) (*rds.DescribeDBClustersOutput, error) {
	found := slices.DeleteFunc(slices.Clone(f.clusters), func(c types.DBCluster) bool {
		return in.DBClusterIdentifier != nil && *c.DBClusterIdentifier != *in.DBClusterIdentifier
	})
	entries, marker := page(found, in.Marker)
	return &rds.DescribeDBClustersOutput{DBClusters: entries, Marker: marker}, f.denied["DescribeDBClusters"]
}

func (f *fakeAWS) DescribePendingMaintenanceActions(_ context.Context, in *rds.DescribePendingMaintenanceActionsInput, _ ...func(*rds.Options)) (*rds.DescribePendingMaintenanceActionsOutput, error) {
	entries, marker := page(f.maintenance, in.Marker)
	return &rds.DescribePendingMaintenanceActionsOutput{PendingMaintenanceActions: entries, Marker: marker}, f.denied["DescribePendingMaintenanceActions"]
}

func (f *fakeAWS) DescribeEvents(_ context.Context, in *rds.DescribeEventsInput, _ ...func(*rds.Options)) (*rds.DescribeEventsOutput, error) {
	f.asked = in
	entries, marker := page(f.events, in.Marker)
	return &rds.DescribeEventsOutput{Events: entries, Marker: marker}, f.denied["DescribeEvents"]
}

func (f *fakeAWS) GetMetricData(_ context.Context, in *cloudwatch.GetMetricDataInput, _ ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error) {
	out := &cloudwatch.GetMetricDataOutput{}
	for _, q := range in.MetricDataQueries {
		m := q.MetricStat.Metric
		r := cloudwatchtypes.MetricDataResult{Id: q.Id}
		if *m.Namespace == "AWS/RDS" && *m.Dimensions[0].Name == "DBInstanceIdentifier" {
			for _, p := range f.points[*m.Dimensions[0].Value+" "+*m.MetricName+" "+*q.MetricStat.Stat] {
				if !p.At.Before(*in.StartTime) && p.At.Before(*in.EndTime) {
					r.Timestamps, r.Values = append(r.Timestamps, p.At), append(r.Values, p.Value)
				}
			}
		}
		out.MetricDataResults = append(out.MetricDataResults, r)
	}
	return out, f.denied["GetMetricData"]
}

func newFixture(t *testing.T) (*Service, *fakeAWS) {
	t.Helper()
	f := &fakeAWS{denied: map[string]error{}, points: map[string][]metrics.Point{}}
	s, err := newService(func(stageID string) (clients, error) {
		if stageID != "dev" {
			return clients{}, errors.New("not signed in")
		}
		return clients{f, f}, nil
	}, allow, []uses.Source{f.references}, filepath.Join(t.TempDir(), "filters.json"))
	if err != nil {
		t.Fatal(err)
	}
	return s, f
}

func instance(name, engine, cluster string) types.DBInstance {
	i := types.DBInstance{DBInstanceIdentifier: &name, DBInstanceArn: aws.String(databaseARN + name), Engine: &engine, EngineVersion: aws.String("16.4"), DBInstanceStatus: aws.String("available"), AllocatedStorage: aws.Int32(200)}
	if cluster != "" {
		i.DBClusterIdentifier = &cluster
	}
	return i
}

func cluster(name, engine, writer string) types.DBCluster {
	return types.DBCluster{
		DBClusterIdentifier: &name, DBClusterArn: aws.String(clusterARN + name), Engine: &engine, EngineVersion: aws.String("16.6"), Status: aws.String("available"), AllocatedStorage: aws.Int32(100),
		DBClusterMembers: []types.DBClusterMember{{DBInstanceIdentifier: aws.String("orders-0")}, {DBInstanceIdentifier: &writer, IsClusterWriter: aws.Bool(true)}},
	}
}

func TestDatabases(t *testing.T) {
	s, f := newFixture(t)
	restarts, due := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC), time.Date(2027, 1, 12, 0, 0, 0, 0, time.UTC)
	growing, stopped, full := instance("Billing", "mysql", ""), instance("archive", "postgres", ""), instance("reports", "postgres", "")
	growing.MaxAllocatedStorage, full.MaxAllocatedStorage = aws.Int32(500), aws.Int32(200)
	stopped.DBInstanceStatus, stopped.AutomaticRestartTime = aws.String("stopped"), &restarts
	f.instances = []types.DBInstance{
		instance("orders-0", "aurora-postgresql", "orders"), growing, instance("orders-1", "aurora-postgresql", "orders"), stopped, full,
		instance("graph", "neptune", "graphs"), instance("papers", "docdb", "documents"), instance("zone-a", "mysql", "three-zones"),
	}
	f.clusters = []types.DBCluster{cluster("orders", "aurora-postgresql", "orders-1"), cluster("documents", "docdb", "papers"), cluster("three-zones", "mysql", "zone-a")}
	f.maintenance = []types.ResourcePendingMaintenanceActions{
		{ResourceIdentifier: aws.String(databaseARN + "Billing"), PendingMaintenanceActionDetails: []types.PendingMaintenanceAction{{Action: aws.String("system-update"), Description: aws.String("New OS"), ForcedApplyDate: &due}}},
		{ResourceIdentifier: aws.String(clusterARN + "orders"), PendingMaintenanceActionDetails: []types.PendingMaintenanceAction{{Action: aws.String("db-upgrade"), CurrentApplyDate: &due}}},
		{ResourceIdentifier: aws.String(databaseARN + "gone"), PendingMaintenanceActionDetails: []types.PendingMaintenanceAction{{}}},
	}

	database := func(name, engine string, rest Database) Database {
		rest.ARN, rest.Name, rest.Engine, rest.Version = databaseARN+name, name, engine, "16.4"
		if rest.IsCluster {
			rest.ARN, rest.Version = clusterARN+name, "16.6"
		}
		if rest.Status == "" {
			rest.Status = "available"
		}
		if rest.Maintenance == nil {
			rest.Maintenance = []Maintenance{}
		}
		return rest
	}
	want := []Database{
		database("archive", "postgres", Database{Status: "stopped", Restarts: &restarts, Storage: 200}),
		database("Billing", "mysql", Database{Storage: 200, MostStorage: 500, Maintenance: []Maintenance{{Action: "system-update", Description: "New OS", Forced: &due}}}),
		database("orders", "aurora-postgresql", Database{IsCluster: true, Maintenance: []Maintenance{{Action: "db-upgrade", Planned: &due}}}),
		database("orders-1", "aurora-postgresql", Database{Cluster: "orders", Writer: true}),
		database("orders-0", "aurora-postgresql", Database{Cluster: "orders"}),
		database("reports", "postgres", Database{Storage: 200}),
		database("three-zones", "mysql", Database{IsCluster: true, Storage: 100}),
		database("zone-a", "mysql", Database{Cluster: "three-zones", Writer: true, Storage: 200}),
	}
	got, err := s.Databases(t.Context(), "dev")
	if err != nil || got.ClustersError != "" || got.MaintenanceError != "" {
		t.Fatalf("Databases: %v, %+v", err, got)
	}
	if !reflect.DeepEqual(got.Databases, want) {
		t.Errorf("databases\n%+v, want\n%+v", got.Databases, want)
	}
	if names, err := s.Names(t.Context(), "dev"); err != nil || len(names) != len(want) {
		t.Errorf("Names = %+v, %v", names, err)
	}

	f.denied["DescribeDBClusters"], f.denied["DescribePendingMaintenanceActions"] = errDenied, errDenied
	got, err = s.Databases(t.Context(), "dev")
	if err != nil || got.ClustersError == "" || got.MaintenanceError == "" || len(got.Databases) != 6 {
		t.Errorf("without clusters and maintenance: %+v, %v", got, err)
	}
	f.denied["DescribeDBInstances"] = errDenied
	if _, err := s.Databases(t.Context(), "dev"); !errors.Is(err, errDenied) {
		t.Errorf("without permission: %v", err)
	}
	if _, err := s.Databases(t.Context(), "prod"); err == nil {
		t.Error("no error in a stage that is not signed in")
	}
}

func TestNoDatabases(t *testing.T) {
	s, _ := newFixture(t)
	if got, err := s.Databases(t.Context(), "dev"); err != nil || got.Databases == nil {
		t.Errorf("Databases = %+v, %v", got, err)
	}
}

func TestInstanceDetails(t *testing.T) {
	s, f := newFixture(t)
	at := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	i := instance("inventory", "postgres", "")
	i.Endpoint = &types.Endpoint{Address: aws.String("inventory.example.com"), Port: aws.Int32(5432)}
	i.InstanceCreateTime, i.LatestRestorableTime, i.CertificateDetails = &at, &at, &types.CertificateDetails{ValidTill: &at}
	i.DBName, i.MasterUsername, i.DBInstanceClass, i.StorageType = aws.String("stock"), aws.String("admin"), aws.String("db.t4g.medium"), aws.String("gp3")
	i.MasterUserSecret = &types.MasterUserSecret{SecretArn: aws.String("secret")}
	i.AvailabilityZone, i.SecondaryAvailabilityZone, i.MultiAZ = aws.String("b"), aws.String("a"), aws.Bool(true)
	i.StorageEncrypted, i.KmsKeyId, i.PubliclyAccessible, i.DeletionProtection, i.AutoMinorVersionUpgrade = aws.Bool(true), aws.String("key"), aws.Bool(true), aws.Bool(true), aws.Bool(true)
	i.BackupRetentionPeriod, i.PreferredBackupWindow, i.PreferredMaintenanceWindow = aws.Int32(7), aws.String("03:00-04:00"), aws.String("sun:05:00-sun:06:00")
	i.EnabledCloudwatchLogsExports = []string{"postgresql"}
	i.ReadReplicaSourceDBInstanceIdentifier, i.ReadReplicaDBInstanceIdentifiers = aws.String("main"), []string{"copy", databaseARN + "far"}
	i.ReadReplicaDBClusterIdentifiers = []string{"aurora-copy"}
	i.PendingModifiedValues = &types.PendingModifiedValues{DBInstanceClass: aws.String("db.t4g.large"), AllocatedStorage: aws.Int32(300), MultiAZ: aws.Bool(false), MasterUserPassword: aws.String("hunter2")}
	i.DBParameterGroups = []types.DBParameterGroupStatus{{ParameterApplyStatus: aws.String("in-sync")}, {ParameterApplyStatus: aws.String("pending-reboot")}}
	f.instances = []types.DBInstance{instance("other", "mysql", ""), i}
	f.maintenance = []types.ResourcePendingMaintenanceActions{
		{ResourceIdentifier: aws.String(databaseARN + "inventory"), PendingMaintenanceActionDetails: []types.PendingMaintenanceAction{{Action: aws.String("ca-certificate-rotation")}}},
	}

	got, err := s.Details(t.Context(), "dev", databaseARN+"inventory")
	want := Details{
		Database: Database{ARN: databaseARN + "inventory", Name: "inventory", Engine: "postgres", Version: "16.4", Status: "available", Storage: 200, Maintenance: []Maintenance{{Action: "ca-certificate-rotation"}}},
		Members:  []Database{}, Created: &at, Endpoint: "inventory.example.com", Hosts: []string{"inventory.example.com"}, Port: 5432, Schema: "stock", User: "admin", Secret: "secret", Class: "db.t4g.medium",
		Zones: []string{"b", "a"}, Standby: true, StorageType: "gp3", Encrypted: true, KMSKey: "key", Public: true, Protected: true, AutoUpgrade: true,
		Backup: Backup{7, "03:00-04:00", &at}, MaintenanceWindow: "sun:05:00-sun:06:00", CertificateEnd: &at, LogGroups: []string{"/aws/rds/instance/inventory/postgresql"},
		Source: databaseARN + "main", Replicas: []string{databaseARN + "copy", databaseARN + "far", clusterARN + "aurora-copy"}, Pending: []Pending{{SettingClass, "db.t4g.large"}, {SettingStorage, "300"}, {SettingStandby, "false"}, {SettingPassword, ""}}, NeedsRestart: true,
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Details = %+v, %v, want\n%+v", got, err, want)
	}

	f.denied["DescribePendingMaintenanceActions"] = errDenied
	got, err = s.Details(t.Context(), "dev", databaseARN+"other")
	if err != nil || got.MaintenanceError == "" || got.Zones == nil || got.LogGroups == nil || got.Replicas == nil || got.Pending == nil || got.Database.Maintenance == nil {
		t.Errorf("a plain database: %+v, %v", got, err)
	}
	var gone *types.DBInstanceNotFoundFault
	if _, err := s.Details(t.Context(), "dev", databaseARN+"gone"); !errors.As(err, &gone) {
		t.Errorf("a database that is gone: %v", err)
	}
	for _, arn := range []string{"", "inventory", "arn:aws:rds:eu-central-1:111122223333:snapshot:x", "arn:aws:sqs:eu-central-1:111122223333:db:x"} {
		if _, err := s.Details(t.Context(), "dev", arn); err == nil {
			t.Errorf("%q: no error", arn)
		}
	}
}

func TestClusterDetails(t *testing.T) {
	s, f := newFixture(t)
	c := cluster("orders", "aurora-postgresql", "orders-1")
	c.Endpoint, c.ReaderEndpoint, c.Port = aws.String("orders.example.com"), aws.String("orders-ro.example.com"), aws.Int32(5432)
	c.EnabledCloudwatchLogsExports = []string{"postgresql"}
	c.ReplicationSourceIdentifier = aws.String(clusterARN + "main")
	c.PendingModifiedValues = &types.ClusterPendingModifiedValues{EngineVersion: aws.String("17.2"), MasterUserPassword: aws.String("hunter2")}
	c.MasterUserSecret, c.CustomEndpoints = &types.MasterUserSecret{SecretArn: aws.String("secret")}, []string{"reports.example.com"}
	c.DBClusterMembers[0].DBClusterParameterGroupStatus = aws.String("pending-reboot")
	f.clusters = []types.DBCluster{c}
	f.instances = []types.DBInstance{instance("orders-0", "aurora-postgresql", "orders"), instance("other", "mysql", ""), instance("orders-1", "aurora-postgresql", "orders"), instance("orders-2", "aurora-postgresql", "orders")}

	f.maintenance = []types.ResourcePendingMaintenanceActions{{ResourceIdentifier: aws.String(databaseARN + "orders-0"), PendingMaintenanceActionDetails: []types.PendingMaintenanceAction{{Action: aws.String("system-update")}}}}

	f.instances[2].EnabledCloudwatchLogsExports = []string{"postgresql"}
	f.instances[0].Endpoint, f.instances[2].Endpoint = &types.Endpoint{Address: aws.String("orders-0.example.com")}, &types.Endpoint{Address: aws.String("orders-1.example.com")}
	got, err := s.Details(t.Context(), "dev", clusterARN+"orders")
	if err != nil {
		t.Fatal(err)
	}
	var members []string
	for _, m := range got.Members {
		members = append(members, m.Name)
	}
	if !slices.Equal(members, []string{"orders-1", "orders-0", "orders-2"}) || !got.Members[0].Writer || len(got.Members[1].Maintenance) != 1 {
		t.Errorf("members %v", members)
	}
	if !got.Database.IsCluster || got.Endpoint != "orders.example.com" || got.ReaderEndpoint != "orders-ro.example.com" || got.Port != 5432 || got.Source != clusterARN+"main" || got.Replicas == nil || !got.NeedsRestart ||
		!slices.Equal(got.LogGroups, []string{"/aws/rds/cluster/orders/postgresql"}) || !slices.Equal(got.Pending, []Pending{{SettingVersion, "17.2"}, {SettingPassword, ""}}) {
		t.Errorf("Details = %+v", got)
	}
	if want := []string{"orders.example.com", "orders-ro.example.com", "reports.example.com", "orders-0.example.com", "orders-1.example.com"}; !slices.Equal(got.Hosts, want) {
		t.Errorf("hosts of the cluster %v, want %v", got.Hosts, want)
	}
	for name, want := range map[string][]string{"orders-1": {"orders-1.example.com", "reports.example.com", "orders.example.com"}, "orders-0": {"orders-0.example.com", "reports.example.com", "orders-ro.example.com"}} {
		if got, err := s.Details(t.Context(), "dev", databaseARN+name); err != nil || !slices.Equal(got.Hosts, want) || got.Secret != "secret" {
			t.Errorf("hosts of %s %v, %v, want %v", name, got.Hosts, err, want)
		}
	}
	if got, err := s.Details(t.Context(), "dev", databaseARN+"orders-1"); err != nil || !got.Database.Writer || got.Database.Cluster != "orders" || !slices.Equal(got.LogGroups, []string{"/aws/rds/cluster/orders/postgresql"}) {
		t.Errorf("the writer = %+v, %v", got, err)
	}
	f.clusters[0].DBClusterMembers = c.DBClusterMembers[1:]
	if got, err := s.Details(t.Context(), "dev", databaseARN+"orders-1"); err != nil || !slices.Contains(got.Hosts, "orders-ro.example.com") || !slices.Contains(got.Hosts, "orders.example.com") {
		t.Errorf("hosts of the only instance %v, %v", got.Hosts, err)
	}
	f.denied["DescribeDBClusters"] = errDenied
	if got, err := s.Details(t.Context(), "dev", databaseARN+"orders-1"); err != nil || got.ClusterError == "" {
		t.Errorf("an instance without its cluster = %+v, %v", got, err)
	}
	f.denied = map[string]error{"DescribeDBInstances": errDenied}
	if got, err := s.Details(t.Context(), "dev", clusterARN+"orders"); err != nil || got.MembersError == "" || got.Members == nil {
		t.Errorf("a cluster without its instances = %+v, %v", got, err)
	}
}

func TestEvents(t *testing.T) {
	s, f := newFixture(t)
	at := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	for i, message := range []string{"Backup", "Failover", "Low storage"} {
		f.events = append(f.events, types.Event{Date: aws.Time(at.Add(time.Duration(i) * time.Hour)), Message: &message})
	}
	got, err := s.Events(t.Context(), "dev", clusterARN+"orders")
	if err != nil || len(got) != 3 || got[0].Message != "Low storage" || got[2].Message != "Backup" || got[0].Categories == nil {
		t.Errorf("Events = %+v, %v", got, err)
	}
	if in := f.asked; *in.SourceIdentifier != "orders" || in.SourceType != types.SourceTypeDbCluster || *in.Duration != 20160 {
		t.Errorf("asked for %+v", in)
	}
	if _, err := s.Events(t.Context(), "dev", databaseARN+"orders-1"); err != nil || f.asked.SourceType != types.SourceTypeDbInstance {
		t.Errorf("asked for %+v, %v", f.asked, err)
	}
	f.denied["DescribeEvents"] = errDenied
	if _, err := s.Events(t.Context(), "dev", databaseARN+"x"); !errors.Is(err, errDenied) {
		t.Errorf("without permission: %v", err)
	}
}

func TestNumbers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, f := newFixture(t)
		start := latestStart()
		f.points["a CPUUtilization Average"] = []metrics.Point{{At: start, Value: 20}, {At: start.Add(history - step), Value: 40}}
		f.points["b DatabaseConnections Average"] = []metrics.Point{{At: start.Add(step), Value: 7}}
		f.points["a CPUUtilization Maximum"] = []metrics.Point{{At: start, Value: 52}, {At: start.Add(step), Value: 30}}
		got, err := s.Numbers(t.Context(), "dev", []string{"a", "b"})
		if err != nil || len(got) != 2 {
			t.Fatalf("Numbers = %+v, %v", got, err)
		}
		if a := got[0]; len(a.CPU) != 36 || *a.CPU[0] != 20 || *a.CPU[35] != 40 || a.CPU[1] != nil || a.Connections[0] != nil || *got[1].Connections[1] != 7 {
			t.Errorf("numbers = %+v", got)
		}
		activity, err := s.Activity(t.Context(), "dev", "a")
		if err != nil || *activity.HighestCPU != 52 || activity.HighestConnections != nil || *activity.CPU[0] != 20 || !activity.Start.Equal(start) || activity.Step != 300 {
			t.Errorf("Activity = %+v, %v", activity, err)
		}
		f.denied["GetMetricData"] = errDenied
		for _, err := range []error{second(s.Numbers(t.Context(), "dev", []string{"a"})), second(s.Activity(t.Context(), "dev", "a")), second(s.Storage(t.Context(), "dev", []string{"a"}))} {
			if !errors.Is(err, errDenied) {
				t.Errorf("without permission: %v", err)
			}
		}
	})
}

func second[T any](_ T, err error) error { return err }

func TestStorage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, f := newFixture(t)
		hour := time.Now().Truncate(time.Hour)
		for i := range 100 { // one gigabyte less each hour, 11 are left
			f.points["inventory FreeStorageSpace Average"] = append(f.points["inventory FreeStorageSpace Average"], metrics.Point{At: hour.Add(-time.Duration(i) * time.Hour), Value: float64(11+i) * 1e9})
		}
		got, err := s.Storage(t.Context(), "dev", []string{"inventory", "aurora"})
		if err != nil || len(got) != 2 {
			t.Fatalf("Storage = %+v, %v", got, err)
		}
		if g := got[0]; *g.Free != 11e9 || len(g.History) != 336 || g.Step != 3600 || g.Full == nil || g.Full.Sub(hour.Add(11*time.Hour)).Abs() > time.Second {
			t.Errorf("storage = %v of %d, full at %v", g.Free, len(g.History), g.Full)
		}
		if g := got[1]; g.Free != nil || g.Full != nil {
			t.Errorf("without numbers: %+v", g)
		}
	})
}

func TestFullAt(t *testing.T) {
	line := func(count int, at func(i int) float64) []*float64 {
		values := make([]*float64, count)
		for i := range values {
			values[i] = aws.Float64(at(i))
		}
		return values
	}
	falling := func(i int) float64 { return 100 - float64(i) }
	without := func(values []*float64, first, last int) []*float64 {
		for i := first; i <= last; i++ {
			values[i] = nil
		}
		return values
	}
	for name, test := range map[string]struct {
		values []*float64
		want   int // hours from the begin, or -1
	}{
		"falls":              {line(50, falling), 100},
		"has gaps":           {without(line(50, falling), 10, 20), 100},
		"is a bit late":      {without(line(50, falling), 48, 49), 100},
		"was stopped":        {without(line(50, falling), 40, 49), -1},
		"rises":              {line(50, func(i int) float64 { return float64(i) }), -1},
		"stays":              {line(50, func(int) float64 { return 5 }), -1},
		"only began":         {line(20, falling), -1},
		"falls very slowly":  {line(50, func(i int) float64 { return 1e6 - float64(i) }), -1},
		"was enlarged":       {line(80, func(i int) float64 { return 100 - float64(i%50) }), 150},
		"enlarged just now":  {line(60, func(i int) float64 { return 100 - float64(i%50) }), -1},
		"noise near the end": {line(96, func(i int) float64 { return 100 - float64(i) + float64(i%2) }), 100},
		"dips every night": {line(200, func(i int) float64 {
			if i%24 == 20 {
				return 270 - float64(i)
			}
			return 300 - float64(i)
		}), 300},
		"has nothing left": {line(101, falling), 100},
		"no numbers":       {make([]*float64, 50), -1},
		"empty":            {nil, -1},
	} {
		start := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
		got := fullAt(test.values, start, time.Hour)
		if (got == nil) != (test.want < 0) || got != nil && got.Sub(start.Add(time.Duration(test.want)*time.Hour)).Abs() > 2*time.Hour {
			t.Errorf("%s: full at %v, want after %d hours", name, got, test.want)
		}
	}
}

func TestFilter(t *testing.T) {
	s, _ := newFixture(t)
	if err := s.SaveFilter("dev", Filter{Kinds: []Kind{KindStopped, "unknown", KindLow}, Search: "orders"}); err != nil {
		t.Fatal(err)
	}
	if got, want := s.Filter("dev"), (Filter{[]Kind{KindLow, KindStopped}, "orders"}); !reflect.DeepEqual(got, want) {
		t.Errorf("filter = %+v, want %+v", got, want)
	}
	if got := s.Filter("prod"); got.Kinds == nil || got.Search != "" {
		t.Errorf("another stage = %+v", got)
	}
}
