package runtime

import "time"

// DefaultLoopConfig is the bound set for tests and tools that do not read the
// process configuration; the API and worker derive theirs from config.LLM.
func DefaultLoopConfig() LoopConfig {
	return LoopConfig{MaxSteps: 8, CallTimeout: 20 * time.Second, TotalTimeout: 85 * time.Second}
}
