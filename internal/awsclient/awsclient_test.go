package awsclient

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
)

func TestClientsAreHidden(t *testing.T) {
	config := aws.Config{Region: "eu-central-1"}
	for _, client := range []any{
		NewAPIGateway(config), NewAPIGatewayV2(config), NewAutoScaling(config), NewCloudWatch(config), NewDynamoDB(config), NewEC2(config), NewECR(config), NewECS(config), NewElastiCache(config),
		NewLambda(config), NewLoadBalancing(config), NewLogs(config), NewRDS(config), NewSecretsManager(config), NewSNS(config), NewSQS(config), NewSSM(config), NewStepFunctions(config),
	} {
		calls := reflect.ValueOf(client)
		for i := range calls.NumField() {
			name := calls.Type().Name() + "." + calls.Type().Field(i).Name
			if calls.Field(i).Kind() != reflect.Func {
				t.Errorf("%s is no function, so the app may get much larger", name)
			} else if calls.Field(i).IsNil() {
				t.Errorf("%s is missing", name)
			}
		}
	}
}

func TestNobodyElseCreatesClients(t *testing.T) {
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || filepath.Dir(path) == filepath.Join("..", "awsclient") {
			return err
		}
		code, err := os.ReadFile(path)
		if strings.Contains(string(code), ".NewFromConfig(") {
			t.Errorf("%s creates a client of the SDK, which makes the app much larger. Add it to awsclient", path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
