package agent

import "testing"

func TestIsCoordinatorBlockedTool(t *testing.T) {
	blocked := []string{"write_file", "edit_file", "delete_file", "run_command", "bash", "execute_command"}
	for _, tool := range blocked {
		if !IsCoordinatorBlockedTool(tool) {
			t.Fatalf("expected %q to be blocked in CoordinatorMode", tool)
		}
	}

	allowed := []string{"read_file", "grep_search", "swarm_spawn_worker", "swarm_status", "list_dir"}
	for _, tool := range allowed {
		if IsCoordinatorBlockedTool(tool) {
			t.Fatalf("expected %q to be allowed in CoordinatorMode", tool)
		}
	}
}
