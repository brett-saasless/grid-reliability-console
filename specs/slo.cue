package specs

// Schema an authored SLO must satisfy (brief R26, R48). Each SLO's CUE
// source is unified with #SLOSpec on every save.
#SLOSpec: {
	service:          "api-gateway" | "authn" | "edge-ingest" | "dispatch-gateway" | "telemetry-bridge" | "customer-data-api"
	name:             string & =~"^[a-z0-9-]+$"
	description:      string & !=""
	objectivePercent: number & >=90 & <100
	windowDays:       int & >=1 & <=90
	indicator: {
		good:  string & !=""
		total: string & !=""
	}
}

// Multiwindow, multi-burn-rate alert pairs (Google SRE Workbook ch. 5).
burnRateAlerts: [
	{severity: "page", long: "1h", short: "5m", factor: 14.4},
	{severity: "page", long: "6h", short: "30m", factor: 6},
	{severity: "ticket", long: "1d", short: "2h", factor: 3},
	{severity: "ticket", long: "3d", short: "6h", factor: 1},
]
