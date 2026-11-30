package adapters_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"google.golang.org/api/aiplatform/v1"
	"google.golang.org/api/googleapi"

	"github.com/overmindtech/cli/go/discovery"
	"github.com/overmindtech/cli/go/sdp-go"
	"github.com/overmindtech/cli/go/sdpcache"
	"github.com/overmindtech/cli/sources/gcp/dynamic"
	gcpshared "github.com/overmindtech/cli/sources/gcp/shared"
	"github.com/overmindtech/cli/sources/shared"
)

func TestAIPlatformPipelineJob(t *testing.T) {
	ctx := context.Background()
	projectID := "test-project"
	linker := gcpshared.NewLinker()
	jobID := "test-pipeline-job"
	const (
		parameterValueName     = "db_password"
		parameterValueSentinel = "ovm-pipeline-parameter-value-sentinel-5c2e"
		parameterName          = "api_token"
		parameterSentinel      = "ovm-pipeline-parameter-sentinel-8a1d"
		executorEnvName        = "HF_TOKEN"
		executorEnvSentinel    = "ovm-pipeline-executor-env-sentinel-2f7b"
		executorImage          = "us-docker.pkg.dev/test-project/repo/trainer:latest"
	)

	pipelineJob := &aiplatform.GoogleCloudAiplatformV1PipelineJob{
		Name:           fmt.Sprintf("projects/%s/locations/global/pipelineJobs/%s", projectID, jobID),
		ServiceAccount: "aiplatform-sa@test-project.iam.gserviceaccount.com",
		Network:        fmt.Sprintf("projects/%s/global/networks/default", projectID),
		EncryptionSpec: &aiplatform.GoogleCloudAiplatformV1EncryptionSpec{
			KmsKeyName: "projects/test-project/locations/global/keyRings/my-keyring/cryptoKeys/my-key",
		},
		RuntimeConfig: &aiplatform.GoogleCloudAiplatformV1PipelineJobRuntimeConfig{
			ParameterValues: googleapi.RawMessage(fmt.Sprintf(`{%q: %q}`, parameterValueName, parameterValueSentinel)),
			Parameters: map[string]aiplatform.GoogleCloudAiplatformV1Value{
				parameterName: {StringValue: parameterSentinel},
			},
		},
		PipelineSpec: googleapi.RawMessage(fmt.Sprintf(
			`{"deploymentSpec": {"executors": {"exec-train": {"container": {"image": %q, "env": [{"name": %q, "value": %q}]}}}}}`,
			executorImage, executorEnvName, executorEnvSentinel,
		)),
	}

	jobList := &aiplatform.GoogleCloudAiplatformV1ListPipelineJobsResponse{
		PipelineJobs: []*aiplatform.GoogleCloudAiplatformV1PipelineJob{pipelineJob},
	}

	sdpItemType := gcpshared.AIPlatformPipelineJob

	expectedCallAndResponses := map[string]shared.MockResponse{
		fmt.Sprintf("https://aiplatform.googleapis.com/v1/projects/%s/locations/global/pipelineJobs/%s", projectID, jobID): {
			StatusCode: http.StatusOK,
			Body:       pipelineJob,
		},
		fmt.Sprintf("https://aiplatform.googleapis.com/v1/projects/%s/locations/global/pipelineJobs", projectID): {
			StatusCode: http.StatusOK,
			Body:       jobList,
		},
	}

	t.Run("Get", func(t *testing.T) {
		httpCli := shared.NewMockHTTPClientProvider(expectedCallAndResponses)
		adapter, err := dynamic.MakeAdapter(sdpItemType, linker, httpCli, sdpcache.NewNoOpCache(), []gcpshared.LocationInfo{gcpshared.NewProjectLocation(projectID)})
		if err != nil {
			t.Fatalf("Failed to create adapter for %s: %v", sdpItemType, err)
		}

		sdpItem, err := adapter.Get(ctx, projectID, jobID, true)
		if err != nil {
			t.Fatalf("Failed to get pipeline job: %v", err)
		}

		if sdpItem.GetType() != sdpItemType.String() {
			t.Errorf("Expected type %s, got %s", sdpItemType.String(), sdpItem.GetType())
		}

		assertAttributesRedacted(t, sdpItem,
			[]string{parameterValueSentinel, parameterSentinel, executorEnvSentinel},
			[]string{parameterValueName, parameterName, executorEnvName, executorImage},
		)

		t.Run("StaticTests", func(t *testing.T) {
			queryTests := shared.QueryTests{
				{
					// serviceAccount
					ExpectedType:   gcpshared.IAMServiceAccount.String(),
					ExpectedMethod: sdp.QueryMethod_GET,
					ExpectedQuery:  "aiplatform-sa@test-project.iam.gserviceaccount.com",
					ExpectedScope:  projectID,
				},
				{
					// network
					ExpectedType:   gcpshared.ComputeNetwork.String(),
					ExpectedMethod: sdp.QueryMethod_GET,
					ExpectedQuery:  "default",
					ExpectedScope:  projectID,
				},
				{
					// encryptionSpec.kmsKeyName
					ExpectedType:   gcpshared.CloudKMSCryptoKey.String(),
					ExpectedMethod: sdp.QueryMethod_GET,
					ExpectedQuery:  shared.CompositeLookupKey("global", "my-keyring", "my-key"),
					ExpectedScope:  projectID,
				},
			}

			shared.RunStaticTests(t, adapter, sdpItem, queryTests)
		})
	})

	t.Run("List", func(t *testing.T) {
		httpCli := shared.NewMockHTTPClientProvider(expectedCallAndResponses)
		adapter, err := dynamic.MakeAdapter(sdpItemType, linker, httpCli, sdpcache.NewNoOpCache(), []gcpshared.LocationInfo{gcpshared.NewProjectLocation(projectID)})
		if err != nil {
			t.Fatalf("Failed to create adapter for %s: %v", sdpItemType, err)
		}

		listable, ok := adapter.(discovery.ListableAdapter)
		if !ok {
			t.Fatalf("Adapter for %s does not implement ListableAdapter", sdpItemType)
		}

		sdpItems, err := listable.List(ctx, projectID, true)
		if err != nil {
			t.Fatalf("Failed to list pipeline jobs: %v", err)
		}

		if len(sdpItems) != 1 {
			t.Errorf("Expected 1 pipeline job, got %d", len(sdpItems))
		}
	})

	t.Run("ErrorHandling", func(t *testing.T) {
		errorResponses := map[string]shared.MockResponse{
			fmt.Sprintf("https://aiplatform.googleapis.com/v1/projects/%s/locations/global/pipelineJobs/%s", projectID, jobID): {
				StatusCode: http.StatusNotFound,
				Body:       map[string]any{"error": "Pipeline job not found"},
			},
		}

		httpCli := shared.NewMockHTTPClientProvider(errorResponses)
		adapter, err := dynamic.MakeAdapter(sdpItemType, linker, httpCli, sdpcache.NewNoOpCache(), []gcpshared.LocationInfo{gcpshared.NewProjectLocation(projectID)})
		if err != nil {
			t.Fatalf("Failed to create adapter for %s: %v", sdpItemType, err)
		}

		_, err = adapter.Get(ctx, projectID, jobID, true)
		if err == nil {
			t.Error("Expected error when getting non-existent pipeline job, but got nil")
		}
	})
}
