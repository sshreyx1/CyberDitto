package collect

// All returns every collector this build knows about, in a fixed order (so
// manifest/dry-run output is stable run to run).
func All() []Collector {
	reg := RegExeReader{}
	ps := SystemPowerShell{}
	collectors := []Collector{
		OSVersionCollector{Reader: reg},
		ServicesCollector{Runner: ps},
		FirewallCollector{Runner: ps},
		DefenderCollector{Runner: ps},
	}
	collectors = append(collectors, registryPolicyCollectors(reg)...)
	collectors = append(collectors, powershellCategoryCollectors(ps)...)
	// registry.tree is the full policy surface the twin is built from; the
	// named registry categories above are what the compliance checks read.
	collectors = append(collectors, RegistryTreeCollector{Reader: reg, Roots: TreeRoots})
	collectors = append(collectors, extendedCollectors(ps)...)
	return collectors
}
