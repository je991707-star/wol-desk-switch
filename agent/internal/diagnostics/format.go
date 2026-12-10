package diagnostics

import (
	"fmt"
	"strings"
)

// FormatTerminalReport formats a diagnostics Report for SSH / CLI output (`rouse-host --check`).
func FormatTerminalReport(rep Report) string {
	var b strings.Builder
	b.WriteString("========================================\n")
	b.WriteString("  Rouse Host 系統與 WOL 設定檢查\n")
	b.WriteString("========================================\n")
	if rep.AdapterName != "" || rep.AdapterMAC != "" {
		b.WriteString(fmt.Sprintf("主要網卡：%s", rep.AdapterName))
		if rep.AdapterMAC != "" {
			b.WriteString(fmt.Sprintf("（%s）", rep.AdapterMAC))
		}
		b.WriteString("\n")
	}
	if !rep.Supported {
		b.WriteString(fmt.Sprintf("狀態：%s\n", rep.Message))
		return b.String()
	}

	b.WriteString("\n")
	fixableFails := 0
	for _, it := range rep.Items {
		tag := "[?]"
		switch it.Status {
		case StatusOK:
			tag = "[OK]  "
		case StatusFail:
			tag = "[FAIL]"
		case StatusWarn:
			tag = "[WARN]"
		default:
			tag = "[?]   "
		}
		b.WriteString(fmt.Sprintf("%s %s：%s", tag, it.Title, it.Current))
		if it.Status != StatusOK && it.Recommended != "" {
			b.WriteString(fmt.Sprintf("（建議：%s）", it.Recommended))
		}
		b.WriteString("\n")
		if it.Status != StatusOK && it.Detail != "" {
			b.WriteString(fmt.Sprintf("       %s\n", it.Detail))
		}
		if it.Fixable && it.Status != StatusOK {
			fixableFails++
			b.WriteString(fmt.Sprintf("       -> 可修正：sudo rouse-host --fix %s\n", it.ID))
		}
	}

	b.WriteString("\n----------------------------------------\n")
	if rep.FailCount == 0 {
		b.WriteString("摘要：必要設定皆已通過（無失敗項目）\n")
	} else {
		b.WriteString(fmt.Sprintf("摘要：%d 項設定失敗", rep.FailCount))
		if fixableFails > 0 {
			b.WriteString("（可執行 sudo rouse-host --fix all 一鍵修正）")
		}
		b.WriteString("\n")
	}
	return b.String()
}
