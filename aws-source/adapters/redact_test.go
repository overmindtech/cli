package adapters

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/ec2"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/overmindtech/cli/go/sdp-go"
)

// itemAttributesJSON returns the item's attributes as a JSON string so tests
// can check that a value does not appear anywhere in them.
func itemAttributesJSON(t *testing.T, item *sdp.Item) string {
	t.Helper()

	b, err := json.Marshal(item.GetAttributes().GetAttrStruct().AsMap())
	if err != nil {
		t.Fatal(err)
	}

	return string(b)
}

func assertAbsent(t *testing.T, attrs string, values ...string) {
	t.Helper()

	for _, v := range values {
		if strings.Contains(attrs, v) {
			t.Errorf("expected attributes not to contain %q, got %s", v, attrs)
		}
	}
}

func assertPresent(t *testing.T, attrs string, values ...string) {
	t.Helper()

	for _, v := range values {
		if !strings.Contains(attrs, v) {
			t.Errorf("expected attributes to contain %q, got %s", v, attrs)
		}
	}
}

func TestLaunchTemplateVersionOutputMapperRedactsUserData(t *testing.T) {
	const userData = "c2VudGluZWwtdXNlci1kYXRh" // base64("sentinel-user-data")

	output := &ec2.DescribeLaunchTemplateVersionsOutput{
		LaunchTemplateVersions: []ec2types.LaunchTemplateVersion{
			{
				LaunchTemplateId: new("lt-015547202038ae102"),
				VersionNumber:    new(int64(1)),
				LaunchTemplateData: &ec2types.ResponseLaunchTemplateData{
					ImageId:  new("ami-084e8c05825742534"),
					UserData: new(userData),
				},
			},
		},
	}

	items, err := launchTemplateVersionOutputMapper(context.Background(), nil, "foo", nil, output)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %v", len(items))
	}

	attrs := itemAttributesJSON(t, items[0])
	assertAbsent(t, attrs, userData)

	data, err := items[0].GetAttributes().Get("LaunchTemplateData")
	if err != nil {
		t.Fatal(err)
	}
	dataMap, ok := data.(map[string]any)
	if !ok {
		t.Fatalf("expected LaunchTemplateData to be a map, got %T", data)
	}
	if dataMap["UserData"] != redactedValue {
		t.Errorf("expected UserData to be %q, got %v", redactedValue, dataMap["UserData"])
	}

	// The input must not be modified, so other consumers still see the
	// original value.
	if *output.LaunchTemplateVersions[0].LaunchTemplateData.UserData != userData {
		t.Error("expected the DescribeLaunchTemplateVersions output not to be modified")
	}
}

func TestTaskDefinitionGetFuncRedactsSecrets(t *testing.T) {
	item, err := taskDefinitionGetFunc(context.Background(), &ecsTestClient{}, "foo", &ecs.DescribeTaskDefinitionInput{
		TaskDefinition: new("ecs-template-ecs-demo-app:1"),
	})
	if err != nil {
		t.Fatal(err)
	}

	attrs := itemAttributesJSON(t, item)
	assertAbsent(t, attrs,
		"sentinel-taskdef-env-value",
		"sentinel-taskdef-log-token",
		// Non-secret env values are redacted too; the link is kept below.
		"database01.my-company.com",
	)
	assertPresent(t, attrs,
		// Names, non-secret log options and secret references are kept.
		"API_TOKEN",
		"DATABASE_SERVER",
		"ECSLogGroup-ecs-template",
		"arn:aws:ssm:us-east-2:123456789012:parameter/prod-123",
		redactedValue,
	)

	foundDNSLink := false
	for _, liq := range item.GetLinkedItemQueries() {
		if liq.GetQuery().GetType() == "dns" && liq.GetQuery().GetQuery() == "database01.my-company.com" {
			foundDNSLink = true
		}
	}
	if !foundDNSLink {
		t.Error("expected links to still be extracted from environment values before redaction")
	}
}

func TestTaskGetFuncRedactsEnvironmentOverrides(t *testing.T) {
	item, err := taskGetFunc(context.Background(), &ecsTestClient{}, "foo", &ecs.DescribeTasksInput{})
	if err != nil {
		t.Fatal(err)
	}

	attrs := itemAttributesJSON(t, item)
	assertAbsent(t, attrs, "sentinel-task-override-value")
	assertPresent(t, attrs, "DB_PASSWORD", redactedValue)
}

func TestFunctionGetFuncStripsPresignedCodeLocation(t *testing.T) {
	item, err := functionGetFunc(context.Background(), &TestLambdaClient{}, "foo", &lambda.GetFunctionInput{})
	if err != nil {
		t.Fatal(err)
	}

	attrs := itemAttributesJSON(t, item)
	assertAbsent(t, attrs, "X-Amz-", "IQoJb3JpZ2l")
	assertPresent(t, attrs, "versionId=3Lk06tjGEoY451GYYupIohtTV96CkVKC")

	// The shared fixture must not be modified.
	if !strings.Contains(*testFuncCode.Location, "X-Amz-Security-Token") {
		t.Error("expected the GetFunction output not to be modified")
	}
}

func TestRedactSecretOptions(t *testing.T) {
	in := map[string]string{
		"awslogs-group": "group",
		"splunk-token":  "secret1",
		"apikey":        "secret2",
		"Password":      "secret3",
	}

	out := redactSecretOptions(in)

	if out["awslogs-group"] != "group" {
		t.Errorf("expected awslogs-group to be kept, got %q", out["awslogs-group"])
	}
	for _, k := range []string{"splunk-token", "apikey", "Password"} {
		if out[k] != redactedValue {
			t.Errorf("expected %v to be redacted, got %q", k, out[k])
		}
	}
	if in["splunk-token"] != "secret1" {
		t.Error("expected the input map not to be modified")
	}
}
