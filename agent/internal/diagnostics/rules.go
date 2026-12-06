package diagnostics

import (
	"fmt"
	"strings"
)

// AdapterProp represents one NIC advanced property read from WMI or registry.
type AdapterProp struct {
	Keyword      string
	Value        string
	DisplayName  string
	DisplayValue string
}

// PropertyRule centralizes vendor keyword matching and desired values for NIC advanced properties.
// Both detection and --fix share this table.
type PropertyRule struct {
	CheckID       string
	Title         string
	Keywords      []string // Case-insensitive match order
	MatchAll      bool     // True to evaluate/fix every matching keyword (e.g. EEE + Green Ethernet)
	WantEnabled   bool     // True => desired "1", False => desired "0"
	DesiredValue  string
	Recommended   string
	MissingDetail string
}

// AdvancedPropertyRules is the single source of truth for NIC advanced property detection and fixing.
var AdvancedPropertyRules = map[string]PropertyRule{
	IDWolMagic: {
		CheckID:       IDWolMagic,
		Title:         "Wake on Magic Packet",
		Keywords:      []string{"*WakeOnMagicPacket"},
		MatchAll:      false,
		WantEnabled:   true,
		DesiredValue:  "1",
		Recommended:   "開啟",
		MissingDetail: "找不到 *WakeOnMagicPacket 屬性，請於裝置管理員的網卡「進階」分頁確認。",
	},
	IDWolShutdown: {
		CheckID: IDWolShutdown,
		Title:   "關機後 WOL",
		Keywords: []string{
			"S5WakeOnLan",       // Realtek
			"ShutdownWakeOnLan", // Realtek / Killer
			"WakeFromS5",        // Realtek / Marvell / Aquantia
			"EnablePME",         // Intel
			"WakeOnPowerOff",    // Intel / Broadcom
		},
		MatchAll:      false,
		WantEnabled:   true,
		DesiredValue:  "1",
		Recommended:   "開啟",
		MissingDetail: "此網卡驅動未提供獨立的關機後 WOL 選項，通常由 Wake on Magic Packet 控制即可。",
	},
	IDEEE: {
		CheckID: IDEEE,
		Title:   "節能乙太網路",
		Keywords: []string{
			"*EEE",                 // Standard IEEE 802.3az EEE
			"EnableGreenEthernet",  // Realtek Green Ethernet
			"EEELinkAdvertisement", // Intel EEE
			"EEE",                  // Generic
		},
		MatchAll:      true,
		WantEnabled:   false,
		DesiredValue:  "0",
		Recommended:   "關閉",
		MissingDetail: "此網卡無節能乙太網路（EEE／Green Ethernet）選項，無須調整。",
	},
}

var fixableIDs = map[string]bool{
	IDFastStartup:   true,
	IDWakeEnabled:   true,
	IDMagicOnly:     true,
	IDWolMagic:      true,
	IDWolShutdown:   true,
	IDEEE:           true,
	IDNetProfile:    true,
	IDFirewall:      true,
	IDFirewallHTTPS: true,
}

var disruptiveFixIDs = map[string]bool{
	IDWolMagic:    true,
	IDWolShutdown: true,
	IDEEE:         true,
}

// IsValidFixID reports whether id is a supported --fix target (individual fixable item or "all").
func IsValidFixID(id string) bool {
	if id == "all" {
		return true
	}
	return fixableIDs[id]
}

// IsDisruptiveFix reports whether applying the fix restarts the network adapter briefly.
func IsDisruptiveFix(id string) bool {
	return disruptiveFixIDs[id]
}

// MatchProperties finds NIC advanced properties matching rule.Keywords.
func MatchProperties(rule PropertyRule, props []AdapterProp) []AdapterProp {
	var matched []AdapterProp
	for _, kw := range rule.Keywords {
		for _, p := range props {
			if strings.EqualFold(strings.TrimSpace(p.Keyword), kw) {
				matched = append(matched, p)
				if !rule.MatchAll {
					return matched
				}
			}
		}
	}
	return matched
}

// IsPropEnabled interprets common Windows NIC registry values ("0" = disabled, non-zero = enabled).
func IsPropEnabled(val string) bool {
	v := strings.ToLower(strings.TrimSpace(val))
	switch v {
	case "", "0", "false", "disabled", "off":
		return false
	default:
		return true
	}
}

// EvaluateAdvancedProperty evaluates one NIC advanced property check using AdvancedPropertyRules.
func EvaluateAdvancedProperty(checkID string, props []AdapterProp) CheckItem {
	rule, ok := AdvancedPropertyRules[checkID]
	if !ok {
		return CheckItem{
			ID:      checkID,
			Title:   checkID,
			Status:  StatusUnknown,
			Current: "未知",
		}
	}

	matched := MatchProperties(rule, props)
	if len(matched) == 0 {
		// Per spec: wol_shutdown and eee are optional per NIC vendor; missing is NOT an error.
		if checkID == IDWolShutdown || checkID == IDEEE {
			return CheckItem{
				ID:          checkID,
				Title:       rule.Title,
				Status:      StatusOK,
				Current:     "此網卡無此選項",
				Recommended: rule.Recommended,
				Detail:      rule.MissingDetail,
				Fixable:     false,
			}
		}
		return CheckItem{
			ID:          checkID,
			Title:       rule.Title,
			Status:      StatusUnknown,
			Current:     "找不到屬性",
			Recommended: rule.Recommended,
			Detail:      rule.MissingDetail,
			Fixable:     false,
		}
	}

	allOK := true
	var parts []string
	for _, p := range matched {
		enabled := IsPropEnabled(p.Value)
		if enabled != rule.WantEnabled {
			allOK = false
		}
		stateLabel := "關閉"
		if enabled {
			stateLabel = "開啟"
		}
		if len(matched) > 1 {
			parts = append(parts, fmt.Sprintf("%s=%s", p.Keyword, stateLabel))
		} else {
			parts = append(parts, stateLabel)
		}
	}

	status := StatusOK
	fixable := false
	detail := fmt.Sprintf("屬性 %s 已符合建議設定（%s）。", joinKeywords(matched), rule.Recommended)
	if !allOK {
		status = StatusFail
		fixable = true
		detail = fmt.Sprintf("屬性 %s 目前與建議值不符，建議改為「%s」以避免關機後無法喚醒。修正時網卡將短暫中斷連線數秒。", joinKeywords(matched), rule.Recommended)
	}

	return CheckItem{
		ID:          checkID,
		Title:       rule.Title,
		Status:      status,
		Current:     strings.Join(parts, "、"),
		Recommended: rule.Recommended,
		Detail:      detail,
		Fixable:     fixable,
		Disruptive:  IsDisruptiveFix(checkID),
	}
}

func joinKeywords(props []AdapterProp) string {
	names := make([]string, 0, len(props))
	for _, p := range props {
		names = append(names, p.Keyword)
	}
	return strings.Join(names, ", ")
}

// EvaluateFastStartup evaluates HiberbootEnabled together with HibernateEnabled.
// When hibernation is disabled, Windows Fast Startup is effectively disabled.
func EvaluateFastStartup(hiberbootEnabled uint32, hibernateEnabled bool) CheckItem {
	item := CheckItem{
		ID:          IDFastStartup,
		Title:       "快速啟動",
		Recommended: "關閉",
	}
	if !hibernateEnabled {
		item.Status = StatusOK
		item.Current = "關閉（休眠已停用）"
		item.Detail = "系統休眠已停用，快速啟動等同關閉，不會影響關機後的 Wake-on-LAN。"
		item.Fixable = false
		return item
	}
	if hiberbootEnabled == 0 {
		item.Status = StatusOK
		item.Current = "關閉"
		item.Detail = "Windows 快速啟動已關閉，關機時會正常進入 S5 狀態以支援 WOL。"
		item.Fixable = false
		return item
	}
	item.Status = StatusFail
	item.Current = "開啟"
	item.Detail = "開啟快速啟動會使關機進入混合休眠（S4），許多主機板在此狀態下無法透過 Magic Packet 喚醒，建議關閉。"
	item.Fixable = true
	return item
}

// EvaluateNetProfileCategory evaluates MSFT_NetConnectionProfile.NetworkCategory (0=Public, 1=Private, 2=Domain).
func EvaluateNetProfileCategory(category uint32, profileName string) CheckItem {
	item := CheckItem{
		ID:          IDNetProfile,
		Title:       "網路設定檔",
		Recommended: "私人",
	}
	nameSuffix := ""
	if strings.TrimSpace(profileName) != "" {
		nameSuffix = fmt.Sprintf("（%s）", strings.TrimSpace(profileName))
	}
	switch category {
	case 1:
		item.Status = StatusOK
		item.Current = "私人" + nameSuffix
		item.Detail = "目前網路設定檔為「私人」，Rouse Host 的區網防火牆規則可正常生效。"
		item.Fixable = false
	case 0:
		item.Status = StatusFail
		item.Current = "公用" + nameSuffix
		item.Detail = "Rouse Host 防火牆規則僅允許「私人」網路。在「公用」網路下手機將無法連線至 port 47800 或 ping 通主機。"
		item.Fixable = true
	case 2:
		item.Status = StatusWarn
		item.Current = "網域" + nameSuffix
		item.Detail = "目前為網域網路設定檔（由 AD 管理）；Rouse Host 防火牆規則預設僅套用至「私人」設定檔，請確認手機可否連線。"
		item.Fixable = false
	default:
		item.Status = StatusUnknown
		item.Current = fmt.Sprintf("未知（%d）", category)
		item.Detail = "無法辨識目前的網路設定檔類型。"
		item.Fixable = false
	}
	return item
}

// EvaluateACPower evaluates GetSystemPowerStatus fields.
// BatteryFlag bit 128 (0x80) indicates no system battery (desktop PC).
func EvaluateACPower(acLineStatus byte, batteryFlag byte) CheckItem {
	item := CheckItem{
		ID:          IDACPower,
		Title:       "電源",
		Recommended: "接上電源",
		Fixable:     false,
	}
	if batteryFlag&0x80 != 0 {
		item.Status = StatusOK
		item.Current = "桌機（無電池）"
		item.Detail = "偵測為無電池之桌上型主機，直接通過電源檢查。"
		return item
	}
	switch acLineStatus {
	case 1:
		item.Status = StatusOK
		item.Current = "已接上電源"
		item.Detail = "已連接外部電源，關機時網卡可維持待機供電。"
	case 0:
		item.Status = StatusWarn
		item.Current = "使用電池中"
		item.Detail = "目前僅使用電池供電，多數筆電在未接電源時無法透過 WOL 喚醒，建議插上變壓器。"
	default:
		item.Status = StatusUnknown
		item.Current = "無法偵測"
		item.Detail = "系統未回報明確的電源狀態。"
	}
	return item
}
