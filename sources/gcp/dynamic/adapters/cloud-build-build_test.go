package adapters_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"google.golang.org/api/cloudbuild/v1"

	"github.com/overmindtech/cli/go/discovery"
	"github.com/overmindtech/cli/go/sdp-go"
	"github.com/overmindtech/cli/go/sdpcache"
	"github.com/overmindtech/cli/sources/gcp/dynamic"
	gcpshared "github.com/overmindtech/cli/sources/gcp/shared"
	"github.com/overmindtech/cli/sources/shared"
)

func TestCloudBuildBuild(t *testing.T) {
	ctx := context.Background()
	projectID := "test-project"
	linker := gcpshared.NewLinker()
	buildID := "test-build-id"
	const (
		stepEnvSentinel      = "ovm-build-step-env-sentinel-4f2a"
		optionEnvSentinel    = "ovm-build-option-env-sentinel-9e1c"
		substitutionSentinel = "ovm-build-substitution-sentinel-7b3d"
		argSentinel          = "ovm-build-step-arg-sentinel-1c8e"
		scriptSentinel       = "ovm-build-step-script-sentinel-6d4a"
		stepOutputSentinel   = "ovm-build-step-output-sentinel-3b9f"
	)

	build := &cloudbuild.Build{
		Id:   buildID,
		Name: fmt.Sprintf("projects/%s/locations/global/builds/%s", projectID, buildID),
		Source: &cloudbuild.Source{
			StorageSource: &cloudbuild.StorageSource{
				Bucket: "source-bucket",
			},
		},
		ServiceAccount: "cloudbuild-sa@test-project.iam.gserviceaccount.com",
		Steps: []*cloudbuild.BuildStep{
			{
				Name:      "ubuntu",
				Env:       []string{"NPM_TOKEN=" + stepEnvSentinel},
				SecretEnv: []string{"API_KEY"},
				Args:      []string{"--token", argSentinel},
				Script:    "curl -H 'Authorization: " + scriptSentinel + "' https://example.invalid",
			},
		},
		Results: &cloudbuild.Results{
			BuildStepOutputs: []string{stepOutputSentinel},
		},
		Options: &cloudbuild.BuildOptions{
			Env: []string{"DEPLOY_KEY=" + optionEnvSentinel},
		},
		Substitutions: map[string]string{
			"_DB_PASSWORD": substitutionSentinel,
		},
	}

	buildList := &cloudbuild.ListBuildsResponse{
		Builds: []*cloudbuild.Build{build},
	}

	sdpItemType := gcpshared.CloudBuildBuild

	expectedCallAndResponses := map[string]shared.MockResponse{
		fmt.Sprintf("https://cloudbuild.googleapis.com/v1/projects/%s/builds/%s", projectID, buildID): {
			StatusCode: http.StatusOK,
			Body:       build,
		},
		fmt.Sprintf("https://cloudbuild.googleapis.com/v1/projects/%s/builds", projectID): {
			StatusCode: http.StatusOK,
			Body:       buildList,
		},
	}

	t.Run("Get", func(t *testing.T) {
		httpCli := shared.NewMockHTTPClientProvider(expectedCallAndResponses)
		adapter, err := dynamic.MakeAdapter(sdpItemType, linker, httpCli, sdpcache.NewNoOpCache(), []gcpshared.LocationInfo{gcpshared.NewProjectLocation(projectID)})
		if err != nil {
			t.Fatalf("Failed to create adapter for %s: %v", sdpItemType, err)
		}

		sdpItem, err := adapter.Get(ctx, projectID, buildID, true)
		if err != nil {
			t.Fatalf("Failed to get build: %v", err)
		}

		if sdpItem.GetType() != sdpItemType.String() {
			t.Errorf("Expected type %s, got %s", sdpItemType.String(), sdpItem.GetType())
		}

		attrMap := sdpItem.GetAttributes().GetAttrStruct().AsMap()
		attrsJSON, marshalErr := json.Marshal(attrMap)
		if marshalErr != nil {
			t.Fatalf("marshal attributes: %v", marshalErr)
		}
		for _, sentinel := range []string{
			stepEnvSentinel, optionEnvSentinel, substitutionSentinel,
			argSentinel, scriptSentinel, stepOutputSentinel,
		} {
			if strings.Contains(string(attrsJSON), sentinel) {
				t.Errorf("plaintext value %q leaked in attributes: %s", sentinel, attrsJSON)
			}
		}

		steps, ok := attrMap["steps"].([]any)
		if !ok || len(steps) != 1 {
			t.Fatalf("expected 1 step, got %#v", attrMap["steps"])
		}
		step, ok := steps[0].(map[string]any)
		if !ok {
			t.Fatalf("expected step object, got %T", steps[0])
		}
		if !slices.Equal(step["env"].([]any), []any{"NPM_TOKEN="}) {
			t.Errorf("expected steps[0].env to keep only the key, got %#v", step["env"])
		}
		if !slices.Equal(step["secretEnv"].([]any), []any{"API_KEY"}) {
			t.Errorf("expected steps[0].secretEnv to remain, got %#v", step["secretEnv"])
		}

		options, ok := attrMap["options"].(map[string]any)
		if !ok {
			t.Fatalf("expected options object, got %T", attrMap["options"])
		}
		if !slices.Equal(options["env"].([]any), []any{"DEPLOY_KEY="}) {
			t.Errorf("expected options.env to keep only the key, got %#v", options["env"])
		}

		substitutions, ok := attrMap["substitutions"].(map[string]any)
		if !ok {
			t.Fatalf("expected substitutions map, got %T", attrMap["substitutions"])
		}
		if value, exists := substitutions["_DB_PASSWORD"]; !exists || value != "" {
			t.Errorf("expected substitution key to remain with an empty value, got %#v", substitutions)
		}

		t.Run("StaticTests", func(t *testing.T) {
			queryTests := shared.QueryTests{
				{
					// source.storageSource.bucket
					ExpectedType:   gcpshared.StorageBucket.String(),
					ExpectedMethod: sdp.QueryMethod_GET,
					ExpectedQuery:  "source-bucket",
					ExpectedScope:  projectID,
				},
				{
					// serviceAccount
					ExpectedType:   gcpshared.IAMServiceAccount.String(),
					ExpectedMethod: sdp.QueryMethod_GET,
					ExpectedQuery:  "cloudbuild-sa@test-project.iam.gserviceaccount.com",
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
			t.Fatalf("Failed to list builds: %v", err)
		}

		if len(sdpItems) != 1 {
			t.Errorf("Expected 1 build, got %d", len(sdpItems))
		}
	})

	t.Run("ErrorHandling", func(t *testing.T) {
		errorResponses := map[string]shared.MockResponse{
			fmt.Sprintf("https://cloudbuild.googleapis.com/v1/projects/%s/builds/%s", projectID, buildID): {
				StatusCode: http.StatusNotFound,
				Body:       map[string]any{"error": "Build not found"},
			},
		}

		httpCli := shared.NewMockHTTPClientProvider(errorResponses)
		adapter, err := dynamic.MakeAdapter(sdpItemType, linker, httpCli, sdpcache.NewNoOpCache(), []gcpshared.LocationInfo{gcpshared.NewProjectLocation(projectID)})
		if err != nil {
			t.Fatalf("Failed to create adapter for %s: %v", sdpItemType, err)
		}

		_, err = adapter.Get(ctx, projectID, buildID, true)
		if err == nil {
			t.Error("Expected error when getting non-existent build, but got nil")
		}
	})
}
