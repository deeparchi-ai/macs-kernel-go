package shared

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/deeparchi-ai/macs-kernel-go/pkg/kernel"
)

func parmlibPath(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatalf("abs: %v", err)
	}
	return filepath.Join(root, "etc", "macs-parmlib")
}

// ── PARMLIB Tests ──

func TestPARMLIB_Load_IEASYS(t *testing.T) {
	pl := NewPARMLIB(parmlibPath(t))
	var cfg struct {
		Kernel struct {
			MaxAgents int `yaml:"max_agents"`
		} `yaml:"kernel"`
	}
	if err := pl.Load("IEASYS", &cfg); err != nil {
		t.Fatalf("load IEASYS: %v", err)
	}
	if cfg.Kernel.MaxAgents != 256 {
		t.Errorf("max_agents = %d, want 256", cfg.Kernel.MaxAgents)
	}
}

func TestPARMLIB_Load_NotFound(t *testing.T) {
	pl := NewPARMLIB(parmlibPath(t))
	var cfg map[string]interface{}
	if err := pl.Load("NONEXIST", &cfg); err == nil {
		t.Error("expected error for missing member")
	}
}

func TestPARMLIB_Load_BadYAML(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "BAD.yaml"), []byte("not: valid: ["), 0644); err != nil {
		t.Fatalf("write bad yaml: %v", err)
	}
	pl := NewPARMLIB(dir)
	var cfg map[string]interface{}
	if err := pl.Load("BAD", &cfg); err == nil {
		t.Error("expected error for malformed YAML")
	}
}

func TestPARMLIB_List(t *testing.T) {
	pl := NewPARMLIB(parmlibPath(t))
	members, err := pl.List()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(members) != 15 {
		t.Errorf("member count = %d, want 15", len(members))
	}
	for _, m := range members {
		if strings.Contains(m, ".yaml") {
			t.Errorf("member %q contains suffix", m)
		}
	}
}

func TestPARMLIB_CaseInsensitive(t *testing.T) {
	pl := NewPARMLIB(parmlibPath(t))
	var cfg map[string]interface{}
	if err := pl.Load("ieasys", &cfg); err != nil {
		t.Errorf("case-insensitive load failed: %v", err)
	}
}

func TestPARMLIB_Path(t *testing.T) {
	pl := NewPARMLIB("/tmp/parmlib")
	if pl.Path() != "/tmp/parmlib" {
		t.Errorf("path = %q", pl.Path())
	}
}

// ── Registry Tests ──

func TestRegistry_GetAgent_NotFound(t *testing.T) {
	r := NewRegistry()
	if got := r.GetAgent("ghost"); got != nil {
		t.Errorf("expected nil, got %+v", got)
	}
}

func TestRegistry_UpdateAgent_Creates(t *testing.T) {
	r := NewRegistry()
	r.UpdateAgent("agent-a", func(s *AgentState) {
		s.TrustScore = 0.9
	})
	if r.AgentCount() != 1 {
		t.Errorf("agent count = %d, want 1", r.AgentCount())
	}
	got := r.GetAgent("agent-a")
	if got == nil || got.TrustScore != 0.9 {
		t.Errorf("agent state mismatch: got %+v", got)
	}
}

func TestRegistry_UpdateAgent_Modifies(t *testing.T) {
	r := NewRegistry()
	r.UpdateAgent("agent-b", func(s *AgentState) {
		s.Health = StatusHealthy
	})
	r.UpdateAgent("agent-b", func(s *AgentState) {
		s.Health = StatusDegraded
	})
	got := r.GetAgent("agent-b")
	if got.Health != StatusDegraded {
		t.Errorf("health = %v, want degraded", got.Health)
	}
}

func TestRegistry_ListAgents_Filter(t *testing.T) {
	r := NewRegistry()
	r.UpdateAgent("agent-1", func(s *AgentState) { s.Health = StatusHealthy })
	r.UpdateAgent("agent-2", func(s *AgentState) { s.Health = StatusDegraded })

	filtered := r.ListAgents(func(s *AgentState) bool { return s.Health == StatusDegraded })
	if len(filtered) != 1 || filtered[0].LUName != "agent-2" {
		t.Errorf("filtered agents = %+v", filtered)
	}
}

func TestRegistry_Concurrent(t *testing.T) {
	r := NewRegistry()
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r.UpdateAgent("shared", func(s *AgentState) { s.CrashCount++ })
		}(i)
	}
	wg.Wait()
	got := r.GetAgent("shared")
	if got.CrashCount != 100 {
		t.Errorf("crash count = %d, want 100", got.CrashCount)
	}
}

func TestRegistry_CB_RoundTrip(t *testing.T) {
	r := NewRegistry()
	r.RegisterCB("svc-a", "closed")
	cb := r.GetCB("svc-a")
	if cb == nil || cb.State != "closed" {
		t.Errorf("cb mismatch: %+v", cb)
	}
	r.UpdateCB("svc-a", "open")
	if got := r.GetCB("svc-a"); got.State != "open" {
		t.Errorf("cb state = %s, want open", got.State)
	}
}

func TestRegistry_Job_RoundTrip(t *testing.T) {
	r := NewRegistry()
	job := &JobState{ID: "job-1", Status: "running", ClaimedBy: "agent-a"}
	r.RegisterJob(job)
	got := r.GetJob("job-1")
	if got == nil || got.Status != "running" {
		t.Errorf("job mismatch: %+v", got)
	}
	if len(r.ListJobs("running")) != 1 {
		t.Errorf("running job count mismatch")
	}
}

func TestRegistry_GetJob_NotFound(t *testing.T) {
	r := NewRegistry()
	if r.GetJob("missing") != nil {
		t.Error("expected nil for missing job")
	}
}

// ── Dispatch Table Tests ──

func TestDispatchTable(t *testing.T) {
	dt := NewDispatchTable()

	var last kernel.AuditEvent
	dt.SetAdmit(func(req kernel.AdmissionRequest) kernel.AdmissionResult {
		return kernel.AdmissionResult{Allowed: true}
	})
	dt.SetStatus(func() string { return "ok" })
	dt.SetEmit(func(ev kernel.AuditEvent) { last = ev })

	res := dt.Admit(kernel.AdmissionRequest{AgentLU: "a"})
	if !res.Allowed {
		t.Error("admit should be allowed")
	}
	if dt.Status() != "ok" {
		t.Errorf("status = %q, want ok", dt.Status())
	}
	dt.Emit(kernel.AuditEvent{Type: "x"})
	if last.Type != "x" {
		t.Error("emit hook not called")
	}
}

// ── Subpool Tests ──

func TestSubpool_Create(t *testing.T) {
	sm := NewSubpoolManager()
	sp := sm.Create("agent-a")
	if sp == nil || sp.Owner != "agent-a" {
		t.Errorf("subpool mismatch: %+v", sp)
	}
	if sm.Count() != 1 {
		t.Errorf("count = %d, want 1", sm.Count())
	}
}

func TestSubpool_Release_FreesKeys(t *testing.T) {
	sm := NewSubpoolManager()
	sm.Create("agent-a")
	sm.AddKey("agent-a", "key-1")
	sm.AddKey("agent-a", "key-2")
	sm.AddKey("agent-a", "key-3")
	freed := sm.Release("agent-a")
	if len(freed) != 3 {
		t.Errorf("freed keys = %d, want 3", len(freed))
	}
}

func TestSubpool_Release_RemovesPool(t *testing.T) {
	sm := NewSubpoolManager()
	sm.Create("agent-a")
	sm.Release("agent-a")
	if sm.Get("agent-a") != nil {
		t.Error("pool should be removed")
	}
	if sm.Count() != 0 {
		t.Errorf("count = %d, want 0", sm.Count())
	}
}

func TestSubpool_Count(t *testing.T) {
	sm := NewSubpoolManager()
	if sm.Count() != 0 {
		t.Error("initial count should be 0")
	}
	sm.Create("a")
	sm.Create("b")
	if sm.Count() != 2 {
		t.Errorf("count = %d, want 2", sm.Count())
	}
}

func TestSubpool_Get_NotFound(t *testing.T) {
	sm := NewSubpoolManager()
	if sm.Get("nobody") != nil {
		t.Error("expected nil for missing subpool")
	}
}

// ── Checkpoint Tests ──

func TestCheckpoint_Register_Get(t *testing.T) {
	cp := NewCheckpoint()
	cp.Register(&JobState{ID: "job-1", Status: "queued"})
	got := cp.Get("job-1")
	if got == nil || got.Status != "queued" {
		t.Errorf("checkpoint get mismatch: %+v", got)
	}
}

func TestCheckpoint_Claim_Atomic(t *testing.T) {
	cp := NewCheckpoint()
	cp.Register(&JobState{ID: "job-1", Status: "queued"})

	var wg sync.WaitGroup
	successes := 0
	var mu sync.Mutex
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			agent := []string{"agent-a", "agent-b"}[i]
			if cp.Claim("job-1", agent) {
				mu.Lock()
				successes++
				mu.Unlock()
			}
		}(i)
	}
	wg.Wait()
	if successes != 1 {
		t.Errorf("successes = %d, want exactly 1", successes)
	}
}

func TestCheckpoint_Release(t *testing.T) {
	cp := NewCheckpoint()
	cp.Register(&JobState{ID: "job-1", Status: "queued"})
	if !cp.Claim("job-1", "agent-a") {
		t.Fatal("claim failed")
	}
	if !cp.Release("job-1") {
		t.Fatal("release failed")
	}
	if !cp.Claim("job-1", "agent-b") {
		t.Fatal("reclaim after release failed")
	}
}

func TestCheckpoint_List_Filter(t *testing.T) {
	cp := NewCheckpoint()
	cp.Register(&JobState{ID: "j1", Status: "running"})
	cp.Register(&JobState{ID: "j2", Status: "queued"})
	cp.Register(&JobState{ID: "j3", Status: "running"})

	running := cp.List("running")
	if len(running) != 2 {
		t.Errorf("running count = %d, want 2", len(running))
	}
}

func TestCheckpoint_Complete(t *testing.T) {
	cp := NewCheckpoint()
	cp.Register(&JobState{ID: "job-1", Status: "running", ClaimedBy: "agent-a"})
	if !cp.Complete("job-1", "done") {
		t.Fatal("complete failed")
	}
	got := cp.Get("job-1")
	if got.Status != "done" || got.Result != "done" || got.CompletedAt.IsZero() {
		t.Errorf("complete mismatch: %+v", got)
	}
}

func TestCheckpoint_Claim_Unknown(t *testing.T) {
	cp := NewCheckpoint()
	if cp.Claim("missing", "agent-a") {
		t.Error("claim of unknown job should fail")
	}
}

// ── Types Tests ──

func TestHealthStatus_String(t *testing.T) {
	if StatusHealthy.String() != "healthy" {
		t.Errorf("StatusHealthy = %q", StatusHealthy.String())
	}
	if StatusDown.String() != "down" {
		t.Errorf("StatusDown = %q", StatusDown.String())
	}
}
