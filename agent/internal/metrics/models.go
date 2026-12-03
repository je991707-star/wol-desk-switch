package metrics

// Snapshot matches the exact JSON contract of the previous .NET /metrics endpoint.
// Note: no omitempty tags so missing fields serialize explicitly as JSON null.
type Snapshot struct {
	Ts        string        `json:"ts"`
	CPU       *CPUMetrics   `json:"cpu"`
	Mem       *MemMetrics   `json:"mem"`
	GPU       *GPUMetrics   `json:"gpu"`
	Disks     []DiskMetrics `json:"disks"`
	Net       *NetMetrics   `json:"net"`
	UptimeSec int64         `json:"uptimeSec"`
}

type CPUMetrics struct {
	Usage *float64 `json:"usage"`
	Name  *string  `json:"name"`
}

type MemMetrics struct {
	UsedMB  int64 `json:"usedMB"`
	TotalMB int64 `json:"totalMB"`
}

type GPUMetrics struct {
	Name        *string  `json:"name"`
	Usage       *float64 `json:"usage"`
	VramUsedMB  *int64   `json:"vramUsedMB"`
	VramTotalMB *int64   `json:"vramTotalMB"`
	TempC       *float64 `json:"tempC"`
}

type DiskMetrics struct {
	Name    string  `json:"name"`
	UsedGB  float64 `json:"usedGB"`
	TotalGB float64 `json:"totalGB"`
}

type NetMetrics struct {
	RxKBps float64 `json:"rxKBps"`
	TxKBps float64 `json:"txKBps"`
}
