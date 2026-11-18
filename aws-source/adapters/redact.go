package adapters

import (
	"net/url"
	"strings"

	ecstypes "github.com/aws/aws-sdk-go-v2/service/ecs/types"
)

// redactedValue replaces secret values in item attributes. Keeping the field
// with a marker shows that a value is set without storing the value itself.
const redactedValue = "[REDACTED]"

// redactKeyValuePairs returns a copy of pairs with every value replaced by
// redactedValue. Names are kept. The input slice is not modified.
func redactKeyValuePairs(pairs []ecstypes.KeyValuePair) []ecstypes.KeyValuePair {
	if pairs == nil {
		return nil
	}

	out := make([]ecstypes.KeyValuePair, len(pairs))
	for i, kv := range pairs {
		out[i] = kv
		if kv.Value != nil {
			out[i].Value = new(redactedValue)
		}
	}

	return out
}

// secretOptionKeyMarkers are substrings of option names (lowercased) whose
// values are treated as credentials, such as splunk-token or a FireLens
// apikey.
var secretOptionKeyMarkers = []string{"token", "password", "secret", "apikey", "api-key", "api_key", "credential"}

// redactSecretOptions returns a copy of options with the values of
// credential-like keys replaced by redactedValue. Other options, such as log
// group names, are kept. The input map is not modified.
func redactSecretOptions(options map[string]string) map[string]string {
	if options == nil {
		return nil
	}

	out := make(map[string]string, len(options))
	for k, v := range options {
		out[k] = v

		lower := strings.ToLower(k)
		for _, marker := range secretOptionKeyMarkers {
			if strings.Contains(lower, marker) {
				out[k] = redactedValue
				break
			}
		}
	}

	return out
}

// stripPresignedQuery removes the X-Amz-* query parameters that make a URL a
// presigned S3 URL, leaving the unsigned location.
func stripPresignedQuery(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}

	qps := u.Query()
	for k := range qps {
		if strings.HasPrefix(strings.ToLower(k), "x-amz-") {
			qps.Del(k)
		}
	}
	u.RawQuery = qps.Encode()

	return u.String(), nil
}

// redactTaskDefinition returns a copy of td whose container environment
// values and credential-like log options are replaced by redactedValue.
// Secrets[].ValueFrom ARNs are references, not secret payloads, and are kept.
func redactTaskDefinition(td *ecstypes.TaskDefinition) *ecstypes.TaskDefinition {
	if td == nil {
		return nil
	}

	tdCopy := *td
	if td.ContainerDefinitions != nil {
		tdCopy.ContainerDefinitions = make([]ecstypes.ContainerDefinition, len(td.ContainerDefinitions))
		for i, cd := range td.ContainerDefinitions {
			cd.Environment = redactKeyValuePairs(cd.Environment)
			if cd.LogConfiguration != nil {
				logCopy := *cd.LogConfiguration
				logCopy.Options = redactSecretOptions(logCopy.Options)
				cd.LogConfiguration = &logCopy
			}
			if cd.FirelensConfiguration != nil {
				firelensCopy := *cd.FirelensConfiguration
				firelensCopy.Options = redactSecretOptions(firelensCopy.Options)
				cd.FirelensConfiguration = &firelensCopy
			}
			tdCopy.ContainerDefinitions[i] = cd
		}
	}

	return &tdCopy
}

// redactTask returns a copy of task whose container override environment
// values are replaced by redactedValue. Variable names are kept.
func redactTask(task ecstypes.Task) ecstypes.Task {
	if task.Overrides == nil || task.Overrides.ContainerOverrides == nil {
		return task
	}

	overridesCopy := *task.Overrides
	overridesCopy.ContainerOverrides = make([]ecstypes.ContainerOverride, len(task.Overrides.ContainerOverrides))
	for i, co := range task.Overrides.ContainerOverrides {
		co.Environment = redactKeyValuePairs(co.Environment)
		overridesCopy.ContainerOverrides[i] = co
	}
	task.Overrides = &overridesCopy

	return task
}
