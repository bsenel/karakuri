def sub(p, a, b):
    s = open(p).read()
    assert a in s, (p, a)
    open(p, 'w').write(s.replace(a, b, 1))

sub('internal/core/loop/state.go', "	// Nothing sets it yet and storage does not persist it; step 2 wires it.\n",
    "	// Reconcile does not count a pass that set it toward a rung.\n")
p = 'internal/feature/loop/service.go'
sub(p, "	diagnosis string\n	// ended is", """	diagnosis string
	// readThirdParty is set once an observation or an action result of the run
	// carried Trust: TrustThirdParty (Phase 46, ADR 021), persisted so
	// reconcile does not count the pass toward a rung.
	readThirdParty bool
	// ended is""")
sub(p, "// recordPlanRefusal keeps", """// recordThirdParty marks the run as one that read text somebody outside the
// deployment wrote. It is set from the payload's Trust and never cleared:
// material the run has read cannot be un-read.
func (ls *loopState) recordThirdParty() {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	ls.readThirdParty = true
}

// recordPlanRefusal keeps""")
sub(p, "	diagnosis := state.diagnosis\n	stoppedBy", "	diagnosis := state.diagnosis\n	readThirdParty := state.readThirdParty\n	stoppedBy")
sub(p, "		Diagnosis:         diagnosis,\n	}\n	return s.store.SaveLoopState",
    "		Diagnosis:         diagnosis,\n		ReadThirdParty:    readThirdParty,\n	}\n	return s.store.SaveLoopState")
sub('internal/feature/loop/observe.go', "			sc.evidence = sc.evidence.WithSource(string(env.ID()))\n",
    "			sc.evidence = sc.evidence.WithSource(string(env.ID()))\n			sc.state.recordThirdParty()\n")
sub('internal/feature/loop/act.go', "			sc.evidence = sc.evidence.WithSource(envAdapter)\n",
    "			sc.evidence = sc.evidence.WithSource(envAdapter)\n			sc.state.recordThirdParty()\n")
p = 'internal/platform/db/schema/models.go'
sub(p, "	Diagnosis string `gorm:\"column:diagnosis;not null;default:''\"`",
    "	Diagnosis string `gorm:\"column:diagnosis;not null;default:''\"`\n	// ReadThirdParty is whether the run read third-party text (Phase 46).\n	ReadThirdParty bool `gorm:\"column:read_third_party;not null;default:false\"`")
sub(p, "	Ending string `gorm:\"column:ending;not null;default:''\"`\n",
    "	Ending string `gorm:\"column:ending;not null;default:''\"`\n	// ReadThirdParty is whether the pass's run read third-party text (Phase 46).\n	ReadThirdParty bool `gorm:\"column:read_third_party;not null;default:false\"`\n")
p = 'internal/platform/storage/gorm_storage.go'
sub(p, "		Diagnosis:         st.Diagnosis,\n", "		Diagnosis:         st.Diagnosis,\n		ReadThirdParty:    st.ReadThirdParty,\n")
sub(p, "		Diagnosis:         m.Diagnosis,\n", "		Diagnosis:         m.Diagnosis,\n		ReadThirdParty:    m.ReadThirdParty,\n")
p = 'internal/platform/storage/gorm_reconcile.go'
sub(p, "		Ending:       o.Ending,\n", "		Ending:       o.Ending,\n		ReadThirdParty: o.ReadThirdParty,\n")
sub(p, "			Ending:       m.Ending,\n", "			Ending:       m.Ending,\n			ReadThirdParty: m.ReadThirdParty,\n")
sub('internal/core/reconcile/reconcile.go', "	Ending string `json:\"ending,omitempty\"`\n", """	Ending string `json:"ending,omitempty"`

	// ReadThirdParty is true when the pass's run read an observation or an
	// action result carrying Trust: TrustThirdParty (Phase 46, ADR 021). Such a
	// pass is not a clean run: it counts toward no autonomy rung.
	ReadThirdParty bool `json:"read_third_party,omitempty"`
""")
sub('docs/openapi.yaml', "        id:\n          type: string\n        inconclusive:\n          description: The loop ended with a required criterion nobody could settle and none not_met.",
    "        id:\n          type: string\n        inconclusive:\n          description: The loop ended with a required criterion nobody could settle and none not_met.")
