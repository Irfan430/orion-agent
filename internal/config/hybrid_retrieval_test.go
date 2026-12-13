package config

import "testing"

// M-I2: hybrid_retrieval is opt-in. Absent or false = OFF (the
// pre-M-I2 recall path exactly); only an explicit true enables
// the BM25 keyword leg, following the side_calls precedent.
func TestHybridRetrievalConfigOptIn(t *testing.T) {
	cfg, err := loadFreePoolConfig(t, `"default_provider":"ollama"`)
	if err != nil {
		t.Fatalf("Load absent: %v", err)
	}
	if cfg.HybridRetrievalEnabled() {
		t.Error("absent hybrid_retrieval: enabled, want off")
	}

	cfg, err = loadFreePoolConfig(t, `"default_provider":"ollama","hybrid_retrieval":true`)
	if err != nil {
		t.Fatalf("Load true: %v", err)
	}
	if !cfg.HybridRetrievalEnabled() {
		t.Error("hybrid_retrieval:true: disabled, want on")
	}

	cfg, err = loadFreePoolConfig(t, `"default_provider":"ollama","hybrid_retrieval":false`)
	if err != nil {
		t.Fatalf("Load false: %v", err)
	}
	if cfg.HybridRetrievalEnabled() {
		t.Error("hybrid_retrieval:false: enabled, want off")
	}

	var nilCfg *Config
	if nilCfg.HybridRetrievalEnabled() {
		t.Error("nil config: enabled, want off")
	}
}
