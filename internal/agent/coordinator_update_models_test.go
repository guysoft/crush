package agent

import (
	"context"
	"testing"

	"github.com/charmbracelet/crush/internal/config"
	"github.com/stretchr/testify/require"
)

// TestUpdateModelsPropagatesToAllPrimaryAgents pins the fix for a bug where
// UpdateModels only refreshed c.currentAgent (which is bound to the Coder
// agent at coordinator init and never reassigned). That left every other
// primary agent — Plan, Plan Read-only — frozen at whatever large/small
// model was selected when the coordinator started. Switching to Plan and
// picking a new model silently applied the choice to Coder while Plan
// kept running the startup model, which is how the user hit the
// "wrong model" symptom when returning to Coder to execute the plan.
//
// The fix loops over every entry in c.agents and pushes the freshly-built
// large/small models to each, so all primary agents share the same
// current selection.
func TestUpdateModelsPropagatesToAllPrimaryAgents(t *testing.T) {
	coord := newGateTestCoordinator(t, true)

	// Stand-ins for the Plan and PlanReadOnly agents. We intentionally
	// don't build the real ones — we only care that UpdateModels walks
	// every entry in the map and calls SetModels on each.
	plan := &mockSessionAgent{}
	planReadOnly := &mockSessionAgent{}
	coord.agents[config.AgentPlan] = plan
	coord.agents[config.AgentPlanReadOnly] = planReadOnly

	// Also swap Coder for a mock so we can inspect the propagation to it
	// too. c.currentAgent still points at the real coder from
	// newGateTestCoordinator, but UpdateModels no longer touches that
	// field — only c.agents.
	coderMock := &mockSessionAgent{}
	coord.agents[config.AgentCoder] = coderMock

	require.NoError(t, coord.UpdateModels(context.Background()))

	for name, mock := range map[string]*mockSessionAgent{
		"coder":          coderMock,
		"plan":           plan,
		"plan-read-only": planReadOnly,
	} {
		require.Lenf(t, mock.setModelsCalls, 1, "agent %q should have received exactly one SetModels call", name)
		call := mock.setModelsCalls[0]
		require.Equalf(t, "mock", call.large.ModelCfg.Provider, "agent %q large provider", name)
		require.Equalf(t, "mock-model", call.large.ModelCfg.Model, "agent %q large model", name)
		require.Equalf(t, "mock", call.small.ModelCfg.Provider, "agent %q small provider", name)
		require.Equalf(t, "mock-model", call.small.ModelCfg.Model, "agent %q small model", name)
		require.GreaterOrEqualf(t, mock.setToolsCallCount, 1, "agent %q should have received a SetTools call", name)
	}
}
