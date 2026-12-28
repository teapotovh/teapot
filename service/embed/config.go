package embed

import "github.com/teapotovh/teapot/lib/config"

// EmbedSpec is the on-disk form of EmbedConfig.
type EmbedSpec struct {
	TokenizerPath   config.Value[string]  `toml:"tokenizer_path"`
	ONNXRuntimePath config.Value[string]  `toml:"onnx_runtime_path"`
	ModelPath       config.Value[string]  `toml:"model_path"`
	ChunkSize       config.Value[uint32]  `toml:"chunk_size"`
	Overlap         config.Value[float32] `toml:"overlap"`
}

// Resolve returns the runtime embed service configuration.
func (c EmbedSpec) Resolve() EmbedConfig {
	return EmbedConfig{
		TokenizerPath:   c.TokenizerPath.Or(""),
		ONNXRuntimePath: c.ONNXRuntimePath.Or("/lib/libonnxruntime.so"),
		ModelPath:       c.ModelPath.Or(""),
		ChunkSize:       c.ChunkSize.Or(256),
		Overlap:         c.Overlap.Or(0.15),
	}
}

// Ensure EmbedSpec implements config.Resolver[EmbedConfig].
var _ config.Resolver[EmbedConfig] = EmbedSpec{}
