package specs

// Hard safety rules (brief R10). They sit outside the design of record and
// are read-only for every persona; no insight, edit or import changes them.
hardRules: [
	{
		id:     "R10.thermal-runaway"
		text:   "A loss scenario that could induce thermal runaway or defeat BESS fire protection is simulation-only, forever. It can never be confirmed as GameDay or software chaos, and its experiments run only in the twin."
		source: "NFPA 855 (2026 ed.) and UL 9540A (6th ed., 2026-03-13)"
	},
	{
		id:     "R10.ot-zone"
		text:   "No injector may target an OT zone. A software-chaos injector can only target IT-zone nodes, and a scenario that reaches an OT zone cannot be confirmed as software chaos. Only the twin stands in for the plant."
		source: "IEC 62443 zones and conduits"
	},
]
