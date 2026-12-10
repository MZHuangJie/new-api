package plugins_test

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	builtinplugins "github.com/QuantumNous/new-api/plugins"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAlibabaHappyWan(t *testing.T) {
	source, err := builtinplugins.Source("alibaba")
	require.NoError(t, err)
	registry := jsplugin.NewRegistry()
	plugin, err := registry.RegisterFactory(source, jsplugin.Options{Key: "alibaba"})
	require.NoError(t, err)

	roundTrip := func(t *testing.T, value any) map[string]any {
		encoded, marshalErr := common.Marshal(value)
		require.NoError(t, marshalErr)
		var decoded map[string]any
		require.NoError(t, common.Unmarshal(encoded, &decoded))
		return decoded
	}
	submit := func(t *testing.T, body map[string]any) map[string]any {
		value, callErr := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
			"model": "happywan", "upstreamModel": "happywan", "baseUrl": "https://ws-x.cn-beijing.maas.aliyuncs.com", "apiKey": "k", "requestBody": body,
		})
		require.NoError(t, callErr)
		return roundTrip(t, value)
	}

	t.Run("prompt only defaults to 1080P and five seconds", func(t *testing.T) {
		value := submit(t, map[string]any{"model": "happywan", "prompt": "a cat"})
		requestBody := value["body"].(map[string]any)
		parameters := requestBody["parameters"].(map[string]any)
		assert.Equal(t, "1080P", parameters["resolution"])
		assert.Equal(t, float64(5), parameters["duration"])
		assert.Contains(t, value["url"], "/api/v1/services/aigc/video-generation/video-synthesis")
	})

	t.Run("media array accepts up to fifty reference images", func(t *testing.T) {
		media := make([]any, 50)
		for i := range media {
			media[i] = map[string]any{"type": "reference_image", "url": "https://cdn.example/a.png"}
		}
		value := submit(t, map[string]any{"model": "happywan", "prompt": "a cat", "media": media})
		input := value["body"].(map[string]any)["input"].(map[string]any)
		assert.Len(t, input["media"], 50)

		media = append(media, map[string]any{"type": "reference_image", "url": "https://cdn.example/b.png"})
		_, callErr := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
			"model": "happywan", "upstreamModel": "happywan", "baseUrl": "https://ws-x.cn-beijing.maas.aliyuncs.com", "apiKey": "k",
			"requestBody": map[string]any{"model": "happywan", "prompt": "a cat", "media": media},
		})
		require.Error(t, callErr)
		assert.Contains(t, callErr.Error(), "too many input.media")
	})

	t.Run("reference_task_type and output options are forwarded", func(t *testing.T) {
		value := submit(t, map[string]any{
			"model": "happywan", "prompt": "extend it",
			"media":              []any{map[string]any{"type": "reference_video", "url": "https://cdn.example/a.mp4"}},
			"reference_task_type": "extend", "ratio": "adaptive", "duration": 4, "output_format": "mov", "return_last_frame": true, "audio": false,
		})
		parameters := value["body"].(map[string]any)["parameters"].(map[string]any)
		assert.Equal(t, "extend", parameters["reference_task_type"])
		assert.Equal(t, "adaptive", parameters["ratio"])
		assert.Equal(t, float64(4), parameters["duration"])
		assert.Equal(t, "mov", parameters["output_format"])
		assert.Equal(t, true, parameters["return_last_frame"])
		assert.Equal(t, false, parameters["audio"])
	})

	t.Run("usage sums input and output video seconds", func(t *testing.T) {
		value, callErr := plugin.Engine.Call(t.Context(), "extractUsage", map[string]any{
			"model": "happywan", "upstreamModel": "happywan", "usagePurpose": "facts",
			"requestBody": map[string]any{"model": "happywan", "prompt": "a cat", "duration": 4, "resolution": "720P"},
		})
		require.NoError(t, callErr)
		facts := roundTrip(t, value)
		assert.Equal(t, float64(4), facts["seconds"])
		assert.Equal(t, "720P", facts["resolution"])

		value, callErr = plugin.Engine.Call(t.Context(), "extractUsageOnComplete", map[string]any{
			"model": "happywan", "upstreamModel": "happywan",
		}, map[string]any{}, map[string]any{
			"output": map[string]any{"task_status": "SUCCEEDED", "video_url": "https://cdn.example/a.mp4"},
			"usage":  map[string]any{"output_video_duration": 6.0, "input_video_duration": 3.0, "SR": 1080},
		})
		require.NoError(t, callErr)
		done := roundTrip(t, value)
		assert.Equal(t, float64(9), done["seconds"])
		assert.Equal(t, "1080P", done["resolution"])
	})
}
