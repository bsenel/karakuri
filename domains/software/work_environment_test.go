package software

import "testing"

// Phase 40 step 14d: delivery says which environment tells whether it has other
// work, so a blocked item is set aside instead of stopping the stream. Every
// software objective observes all the pack's environments, so another one's
// has_work must not answer for it.
func TestDeliveryDeclaresTheEnvironmentThatSaysItHasWork(t *testing.T) {
	const want = "software.env.delivery_work"
	pack := New()

	found := false
	for _, tmpl := range pack.ObjectiveTemplates() {
		if tmpl.ID != roadmapDeliveryTemplateID {
			continue
		}
		found = true
		if tmpl.WorkEnvironment != want {
			t.Errorf("%s WorkEnvironment = %q, want %q", tmpl.ID, tmpl.WorkEnvironment, want)
		}
	}
	if !found {
		t.Fatalf("no template %s", roadmapDeliveryTemplateID)
	}

	for _, f := range pack.EnvironmentFactories() {
		if string(f.EnvID) == want {
			return
		}
	}
	t.Errorf("the pack has no environment factory %q", want)
}
