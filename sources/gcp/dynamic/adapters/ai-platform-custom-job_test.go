package adapters_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"google.golang.org/api/aiplatform/v1"

	"github.com/overmindtech/cli/go/discovery"
	"github.com/overmindtech/cli/go/sdp-go"
	"github.com/overmindtech/cli/go/sdpcache"
	"github.com/overmindtech/cli/sources/gcp/dynamic"
	gcpshared "github.com/overmindtech/cli/sources/gcp/shared"
	"github.com/overmindtech/cli/sources/shared"
)

func TestAIPlatformCustomJob(t *testing.T) {
	ctx := context.Background()
	projectID := "test-project"
	linker := gcpshared.NewLinker()
	jobID := "test-job"
	const (
		containerEnvName     = "DATABASE_URL"
		containerEnvSentinel = "ovm-vertex-container-env-sentinel-3c9d"
		pythonEnvName        = "HF_TOKEN"
		pythonEnvSentinel    = "ovm-vertex-python-env-sentinel-6a1f"
	)

	customJob := &aiplatform.GoogleCloudAiplatformV1CustomJob{
		Name: fmt.Sprintf("projects/%s/locations/global/customJobs/%s", projectID, jobID),
		JobSpec: &aiplatform.GoogleCloudAiplatformV1CustomJobSpec{
			ServiceAccount: "aiplatform-sa@test-project.iam.gserviceaccount.com",
			Network:        fmt.Sprintf("projects/%s/global/networks/default", projectID),
			WorkerPoolSpecs: []*aiplatform.GoogleCloudAiplatformV1WorkerPoolSpec{
				{
					ContainerSpec: &aiplatform.GoogleCloudAiplatformV1ContainerSpec{
						ImageUri: "us-central1-docker.pkg.dev/test-project/repo/trainer:latest",
						Env: []*aiplatform.GoogleCloudAiplatformV1EnvVar{
							{Name: containerEnvName, Value: containerEnvSentinel},
						},
					},
				},
				{
					PythonPackageSpec: &aiplatform.GoogleCloudAiplatformV1PythonPackageSpec{
						ExecutorImageUri: "us-docker.pkg.dev/vertex-ai/training/pytorch-gpu.2-1:latest",
						PythonModule:     "trainer.task",
						Env: []*aiplatform.GoogleCloudAiplatformV1EnvVar{
							{Name: pythonEnvName, Value: pythonEnvSentinel},
						},
					},
				},
			},
		},
		EncryptionSpec: &aiplatform.GoogleCloudAiplatformV1EncryptionSpec{
			KmsKeyName: "projects/test-project/locations/global/keyRings/my-keyring/cryptoKeys/my-key",
		},
	}

	jobList := &aiplatform.GoogleCloudAiplatformV1ListCustomJobsResponse{
		CustomJobs: []*aiplatform.GoogleCloudAiplatformV1CustomJob{customJob},
	}

	sdpItemType := gcpshared.AIPlatformCustomJob

	expectedCallAndResponses := map[string]shared.MockResponse{
		fmt.Sprintf("https://aiplatform.googleapis.com/v1/projects/%s/locations/global/customJobs/%s", projectID, jobID): {
			StatusCode: http.StatusOK,
			Body:       customJob,
		},
		fmt.Sprintf("https://aiplatform.googleapis.com/v1/projects/%s/locations/global/customJobs", projectID): {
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
			t.Fatalf("Failed to get custom job: %v", err)
		}

		if sdpItem.GetType() != sdpItemType.String() {
			t.Errorf("Expected type %s, got %s", sdpItemType.String(), sdpItem.GetType())
		}

		attrsJSON, marshalErr := json.Marshal(sdpItem.GetAttributes().GetAttrStruct().AsMap())
		if marshalErr != nil {
			t.Fatalf("marshal attributes: %v", marshalErr)
		}
		for _, sentinel := range []string{containerEnvSentinel, pythonEnvSentinel} {
			if strings.Contains(string(attrsJSON), sentinel) {
				t.Errorf("plaintext env value leaked in attributes: %s", attrsJSON)
			}
		}
		for _, name := range []string{containerEnvName, pythonEnvName} {
			if !strings.Contains(string(attrsJSON), name) {
				t.Errorf("expected env name %q to remain in attributes: %s", name, attrsJSON)
			}
		}

		t.Run("StaticTests", func(t *testing.T) {
			queryTests := shared.QueryTests{
				{
					// encryptionSpec.kmsKeyName
					ExpectedType:   gcpshared.CloudKMSCryptoKey.String(),
					ExpectedMethod: sdp.QueryMethod_GET,
					ExpectedQuery:  shared.CompositeLookupKey("global", "my-keyring", "my-key"),
					ExpectedScope:  projectID,
				},
				{
					// jobSpec.network
					ExpectedType:   gcpshared.ComputeNetwork.String(),
					ExpectedMethod: sdp.QueryMethod_GET,
					ExpectedQuery:  "default",
					ExpectedScope:  projectID,
				},
				{
					// jobSpec.serviceAccount
					ExpectedType:   gcpshared.IAMServiceAccount.String(),
					ExpectedMethod: sdp.QueryMethod_GET,
					ExpectedQuery:  "aiplatform-sa@test-project.iam.gserviceaccount.com",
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
			t.Fatalf("Failed to list custom jobs: %v", err)
		}

		if len(sdpItems) != 1 {
			t.Errorf("Expected 1 custom job, got %d", len(sdpItems))
		}
	})

	t.Run("ErrorHandling", func(t *testing.T) {
		errorResponses := map[string]shared.MockResponse{
			fmt.Sprintf("https://aiplatform.googleapis.com/v1/projects/%s/locations/global/customJobs/%s", projectID, jobID): {
				StatusCode: http.StatusNotFound,
				Body:       map[string]any{"error": "Custom job not found"},
			},
		}

		httpCli := shared.NewMockHTTPClientProvider(errorResponses)
		adapter, err := dynamic.MakeAdapter(sdpItemType, linker, httpCli, sdpcache.NewNoOpCache(), []gcpshared.LocationInfo{gcpshared.NewProjectLocation(projectID)})
		if err != nil {
			t.Fatalf("Failed to create adapter for %s: %v", sdpItemType, err)
		}

		_, err = adapter.Get(ctx, projectID, jobID, true)
		if err == nil {
			t.Error("Expected error when getting non-existent custom job, but got nil")
		}
	})
}
