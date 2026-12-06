//go:build windows

package diagnostics

import (
	"context"
	"fmt"
	"log/slog"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"github.com/yusufpapurcu/wmi"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"rouse-host/internal/admin"
	"rouse-host/internal/netinfo"
)

const (
	powerRegKeyPath    = `SYSTEM\CurrentControlSet\Control\Session Manager\Power`
	netClassRegKeyPath = `SYSTEM\CurrentControlSet\Control\Class\{4d36e972-e325-11ce-bfc1-08002be10318}`
	fwRulesRegKeyPath  = `SYSTEM\CurrentControlSet\Services\SharedAccess\Parameters\FirewallPolicy\FirewallRules`
)

var (
	kernel32DLL              = windows.NewLazySystemDLL("kernel32.dll")
	procGetSystemPowerStatus = kernel32DLL.NewProc("GetSystemPowerStatus")
)

type systemPowerStatus struct {
	ACLineStatus        byte
	BatteryFlag         byte
	BatteryLifePercent  byte
	SystemStatusFlag    byte
	BatteryLifeTime     uint32
	BatteryFullLifeTime uint32
}

type wmiNetAdapter struct {
	Name                 string
	InterfaceDescription string
	PermanentAddress     string
	NetworkAddresses     []string
	PNPDeviceID          string
	DeviceID             string
	InterfaceIndex       uint32
	NdisPhysicalMedium   uint32
	HardwareInterface    bool
	Virtual              bool
}

type wmiWakeEnable struct {
	InstanceName string
	Enable       bool
}

type wmiWakeMagicOnly struct {
	InstanceName                string
	EnableWakeOnMagicPacketOnly bool
}

type wmiNetAdvProp struct {
	Name            string
	RegistryKeyword string
	RegistryValue   []string
	DisplayName     string
	DisplayValue    string
}

type wmiNetConnProfile struct {
	Name            string
	InterfaceIndex  uint32
	NetworkCategory uint32
}

type adapterSelection struct {
	primary      *wmiNetAdapter
	target       *wmiNetAdapter // wired physical adapter (equals primary unless primary is Wi-Fi)
	primaryIsWiF bool
	primaryInfo  netinfo.InterfaceInfo
}

type windowsChecker struct {
	configuredMAC string
	logger        *slog.Logger
}

func NewChecker(configuredMAC string, logger *slog.Logger) Checker {
	if logger == nil {
		logger = slog.Default()
	}
	return &windowsChecker{
		configuredMAC: configuredMAC,
		logger:        logger,
	}
}

func (c *windowsChecker) Run(_ context.Context) Report {
	sel, err := selectTargetAdapter(c.configuredMAC, c.logger)
	if err != nil {
		c.logger.Warn("diagnostics: select target adapter failed", "err", err)
	}

	var advProps []AdapterProp
	var advPropsErr error
	if sel.target != nil {
		advProps, advPropsErr = queryAdapterAdvancedProps(sel.target, c.logger)
		if advPropsErr != nil {
			c.logger.Warn("diagnostics: query NIC advanced properties failed", "adapter", sel.target.Name, "err", advPropsErr)
		}
	}

	items := []CheckItem{
		c.checkFastStartup(),
		c.checkWired(sel),
		c.checkMacMatch(sel),
		c.checkWakeEnable(sel.target, IDWakeEnabled, "允許此裝置喚醒電腦", "MSPower_DeviceWakeEnable"),
		c.checkWakeEnable(sel.target, IDMagicOnly, "只允許 Magic 封包喚醒", "MSNdis_DeviceWakeOnMagicPacketOnly"),
		c.checkAdvProp(sel.target, IDWolMagic, advProps, advPropsErr),
		c.checkAdvProp(sel.target, IDWolShutdown, advProps, advPropsErr),
		c.checkAdvProp(sel.target, IDEEE, advProps, advPropsErr),
		c.checkNetProfile(sel),
		c.checkFirewall(),
		c.checkFirewallHTTPS(),
		c.checkACPower(),
		c.checkBIOS(),
	}

	adapterName := ""
	adapterMAC := ""
	if sel.target != nil {
		adapterName = sel.target.InterfaceDescription
		if adapterName == "" {
			adapterName = sel.target.Name
		}
		adapterMAC = normalizeAdapterMAC(sel.target)
	}

	return Report{
		Supported:   true,
		AdapterName: adapterName,
		AdapterMAC:  adapterMAC,
		FailCount:   CountFailures(items),
		CheckedAt:   time.Now().UTC().Format(time.RFC3339),
		Items:       items,
	}
}

func selectTargetAdapter(configuredMAC string, logger *slog.Logger) (adapterSelection, error) {
	var sel adapterSelection
	if info, err := netinfo.ResolvePrimary(configuredMAC); err == nil {
		sel.primaryInfo = info
	}

	var adapters []wmiNetAdapter
	q := "SELECT Name, InterfaceDescription, PermanentAddress, NetworkAddresses, PnPDeviceID, DeviceID, InterfaceIndex, NdisPhysicalMedium, HardwareInterface, Virtual FROM MSFT_NetAdapter"
	if err := wmi.QueryNamespace(q, &adapters, `root\StandardCimv2`); err != nil {
		return sel, fmt.Errorf("query MSFT_NetAdapter: %w", err)
	}

	// Match primary adapter by MAC first, then interface name
	for i := range adapters {
		a := &adapters[i]
		mac := normalizeAdapterMAC(a)
		if sel.primaryInfo.MAC != "" && mac == sel.primaryInfo.MAC {
			sel.primary = a
			break
		}
	}
	if sel.primary == nil && sel.primaryInfo.Name != "" {
		for i := range adapters {
			if strings.EqualFold(adapters[i].Name, sel.primaryInfo.Name) {
				sel.primary = &adapters[i]
				break
			}
		}
	}

	// Pick first physical wired Ethernet adapter as fallback/target
	var firstPhysicalWired *wmiNetAdapter
	for i := range adapters {
		a := &adapters[i]
		if a.HardwareInterface && !a.Virtual && !isWiFiAdapter(a) && normalizeAdapterMAC(a) != "" {
			firstPhysicalWired = a
			break
		}
	}

	if sel.primary != nil {
		sel.primaryIsWiF = isWiFiAdapter(sel.primary)
		if sel.primaryIsWiF {
			sel.target = firstPhysicalWired
			if logger != nil && sel.target != nil {
				logger.Info("diagnostics: primary is Wi-Fi, checking first physical Ethernet adapter",
					"primary", sel.primary.Name, "target", sel.target.Name)
			}
		} else {
			sel.target = sel.primary
		}
	} else {
		sel.target = firstPhysicalWired
	}

	return sel, nil
}

func isWiFiAdapter(a *wmiNetAdapter) bool {
	if a == nil {
		return false
	}
	// NdisPhysicalMedium 9 = Native 802.11 Wireless LAN
	if a.NdisPhysicalMedium == 9 {
		return true
	}
	desc := strings.ToLower(a.InterfaceDescription + " " + a.Name)
	for _, kw := range []string{"wi-fi", "wifi", "wireless", "802.11", "wlan"} {
		if strings.Contains(desc, kw) {
			return true
		}
	}
	return false
}

func normalizeAdapterMAC(a *wmiNetAdapter) string {
	if a == nil {
		return ""
	}
	candidates := make([]string, 0, len(a.NetworkAddresses)+1)
	candidates = append(candidates, a.NetworkAddresses...)
	candidates = append(candidates, a.PermanentAddress)
	for _, raw := range candidates {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if norm, err := netinfo.NormalizeMAC(raw); err == nil {
			return norm
		}
		// Handle 12-char hex without separators (e.g. "020000000001")
		if len(raw) == 12 {
			colonized := fmt.Sprintf("%s:%s:%s:%s:%s:%s",
				raw[0:2], raw[2:4], raw[4:6], raw[6:8], raw[8:10], raw[10:12])
			if norm, err := netinfo.NormalizeMAC(colonized); err == nil {
				return norm
			}
		}
	}
	return ""
}

func (c *windowsChecker) checkFastStartup() CheckItem {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, powerRegKeyPath, registry.QUERY_VALUE)
	if err != nil {
		c.logger.Warn("diagnostics: open Power registry key failed", "err", err)
		return CheckItem{
			ID:          IDFastStartup,
			Title:       "快速啟動",
			Status:      StatusUnknown,
			Current:     "無法讀取",
			Recommended: "關閉",
			Detail:      "無法讀取系統電源登錄檔機碼，請於控制台「電源選項」確認是否已取消勾選快速啟動。",
		}
	}
	defer k.Close()

	hibernateEnabled := true
	if hv, _, err := k.GetIntegerValue("HibernateEnabled"); err == nil {
		hibernateEnabled = hv != 0
	} else if hvDef, _, errDef := k.GetIntegerValue("HibernateEnabledDefault"); errDef == nil {
		hibernateEnabled = hvDef != 0
	}

	hiberboot := uint32(0)
	if hb, _, err := k.GetIntegerValue("HiberbootEnabled"); err == nil {
		hiberboot = uint32(hb)
	}

	return EvaluateFastStartup(hiberboot, hibernateEnabled)
}

func (c *windowsChecker) checkWired(sel adapterSelection) CheckItem {
	item := CheckItem{
		ID:          IDWired,
		Title:       "連線方式",
		Recommended: "有線",
		Fixable:     false,
	}
	if sel.primary == nil {
		if sel.target != nil {
			item.Status = StatusOK
			item.Current = fmt.Sprintf("有線（%s）", sel.target.Name)
			item.Detail = "偵測到實體有線網路卡。"
			return item
		}
		item.Status = StatusUnknown
		item.Current = "無法偵測"
		item.Detail = "無法判斷目前使用中的主要網路介面。"
		return item
	}
	if sel.primaryIsWiF {
		item.Status = StatusWarn
		item.Current = fmt.Sprintf("目前使用 Wi-Fi（%s）", sel.primary.Name)
		if sel.target != nil {
			item.Detail = fmt.Sprintf("目前主要連線為 Wi-Fi，多數無線網卡不支援關機後 WOL；下方已改為檢查系統中的實體有線網卡「%s」。建議接上有線網路。", sel.target.Name)
		} else {
			item.Detail = "目前主要連線為 Wi-Fi 且未找到其他實體有線網卡，關機後可能無法以 WOL 喚醒。"
		}
		return item
	}
	item.Status = StatusOK
	item.Current = fmt.Sprintf("有線（%s）", sel.primary.Name)
	item.Detail = "目前透過有線乙太網路連線，符合 Wake-on-LAN 需求。"
	return item
}

func (c *windowsChecker) checkMacMatch(sel adapterSelection) CheckItem {
	item := CheckItem{
		ID:          IDMacMatch,
		Title:       "配對 MAC",
		Recommended: "一致",
		Fixable:     false,
	}
	if sel.target == nil {
		item.Status = StatusUnknown
		item.Current = "找不到有線網卡"
		item.Detail = "無法取得實體有線網卡 MAC 進行比對。"
		return item
	}

	wiredMAC := normalizeAdapterMAC(sel.target)
	effectiveMAC := sel.primaryInfo.MAC
	if m := strings.TrimSpace(c.configuredMAC); m != "" {
		if norm, err := netinfo.NormalizeMAC(m); err == nil {
			effectiveMAC = norm
		}
	}

	if wiredMAC == "" || effectiveMAC == "" {
		item.Status = StatusUnknown
		item.Current = "無法比對"
		item.Detail = "無法取得設定或有線網卡的 MAC 位址。"
		return item
	}

	item.Recommended = wiredMAC
	if strings.EqualFold(effectiveMAC, wiredMAC) {
		item.Status = StatusOK
		item.Current = fmt.Sprintf("一致（%s）", effectiveMAC)
		item.Detail = "配對使用的 MAC 位址與實體有線網卡一致。"
		return item
	}

	item.Status = StatusFail
	item.Current = fmt.Sprintf("不一致（目前 %s）", effectiveMAC)
	item.Detail = fmt.Sprintf("目前對外配對的 MAC（%s）並非實體有線網卡的 MAC（%s）。若使用 Wi-Fi 配對，請改接有線或於 config.json 指定有線 MAC 後讓手機重新掃描 QR Code。", effectiveMAC, wiredMAC)
	return item
}

func (c *windowsChecker) checkWakeEnable(target *wmiNetAdapter, id, title, wmiClass string) CheckItem {
	item := CheckItem{
		ID:          id,
		Title:       title,
		Recommended: "開啟",
	}
	if target == nil || target.PNPDeviceID == "" {
		item.Status = StatusUnknown
		item.Current = "無目標網卡"
		item.Detail = "找不到對應的有線網卡 PnP 裝置識別碼，無法查詢電源管理設定。"
		return item
	}

	pnpPrefix := strings.ToLower(target.PNPDeviceID)
	found := false
	enabled := false

	if wmiClass == "MSNdis_DeviceWakeOnMagicPacketOnly" {
		var rows []wmiWakeMagicOnly
		q := "SELECT InstanceName, EnableWakeOnMagicPacketOnly FROM MSNdis_DeviceWakeOnMagicPacketOnly"
		if err := wmi.QueryNamespace(q, &rows, `root\wmi`); err != nil {
			// Standard users receive Access Denied on MSNdis_DeviceWakeOnMagicPacketOnly;
			// fall back to reading the NIC Class registry PnPCapabilities bit 0x100.
			if pnpCaps, ok := readAdapterPnPCapabilities(target.DeviceID); ok {
				found = true
				enabled = (pnpCaps & 0x100) != 0
			} else {
				c.logger.Warn("diagnostics: WMI query failed", "class", wmiClass, "err", err)
				item.Status = StatusUnknown
				item.Current = "無法讀取"
				item.Detail = fmt.Sprintf("無法從 WMI（%s）讀取電源管理設定（%v），請於裝置管理員網卡「電源管理」分頁確認。", wmiClass, err)
				return item
			}
		} else {
			for _, r := range rows {
				if strings.HasPrefix(strings.ToLower(r.InstanceName), pnpPrefix) {
					found = true
					enabled = r.EnableWakeOnMagicPacketOnly
					break
				}
			}
		}
	} else {
		var rows []wmiWakeEnable
		q := fmt.Sprintf("SELECT InstanceName, Enable FROM %s", wmiClass)
		if err := wmi.QueryNamespace(q, &rows, `root\wmi`); err != nil {
			c.logger.Warn("diagnostics: WMI query failed", "class", wmiClass, "err", err)
			item.Status = StatusUnknown
			item.Current = "無法讀取"
			item.Detail = fmt.Sprintf("無法從 WMI（%s）讀取電源管理設定（%v），請於裝置管理員網卡「電源管理」分頁確認。", wmiClass, err)
			return item
		}
		for _, r := range rows {
			if strings.HasPrefix(strings.ToLower(r.InstanceName), pnpPrefix) {
				found = true
				enabled = r.Enable
				break
			}
		}
	}

	if found {
		if enabled {
			item.Status = StatusOK
			item.Current = "開啟"
			item.Detail = fmt.Sprintf("網卡「%s」已開啟「%s」。", target.Name, title)
			item.Fixable = false
		} else {
			item.Status = StatusFail
			item.Current = "關閉"
			item.Detail = fmt.Sprintf("網卡「%s」尚未勾選「%s」，可能導致無法接收喚醒封包或發生誤喚醒。", target.Name, title)
			item.Fixable = true
		}
		return item
	}

	item.Status = StatusUnknown
	item.Current = "找不到裝置項目"
	item.Detail = fmt.Sprintf("WMI（%s）中未找到此網卡的電源管理項目，請確認是否已安裝廠商原生網卡驅動。", wmiClass)
	return item
}

func (c *windowsChecker) checkAdvProp(target *wmiNetAdapter, checkID string, props []AdapterProp, queryErr error) CheckItem {
	rule := AdvancedPropertyRules[checkID]
	if target == nil {
		return CheckItem{
			ID:          checkID,
			Title:       rule.Title,
			Status:      StatusUnknown,
			Current:     "無目標網卡",
			Recommended: rule.Recommended,
			Detail:      "找不到目標有線網卡，無法讀取進階屬性。",
		}
	}
	if queryErr != nil && len(props) == 0 {
		return CheckItem{
			ID:          checkID,
			Title:       rule.Title,
			Status:      StatusUnknown,
			Current:     "無法讀取",
			Recommended: rule.Recommended,
			Detail:      fmt.Sprintf("無法讀取網卡進階屬性（%v）。", queryErr),
		}
	}
	return EvaluateAdvancedProperty(checkID, props)
}

func queryAdapterAdvancedProps(target *wmiNetAdapter, logger *slog.Logger) ([]AdapterProp, error) {
	// 1. Try WMI MSFT_NetAdapterAdvancedPropertySettingData first
	var rows []wmiNetAdvProp
	escaped := strings.ReplaceAll(target.Name, `'`, `''`)
	q := fmt.Sprintf("SELECT Name, RegistryKeyword, RegistryValue, DisplayName, DisplayValue FROM MSFT_NetAdapterAdvancedPropertySettingData WHERE Name = '%s'", escaped)
	wmiErr := wmi.QueryNamespace(q, &rows, `root\StandardCimv2`)
	if wmiErr == nil && len(rows) > 0 {
		out := make([]AdapterProp, 0, len(rows))
		for _, r := range rows {
			val := ""
			if len(r.RegistryValue) > 0 {
				val = r.RegistryValue[0]
			}
			out = append(out, AdapterProp{
				Keyword:      r.RegistryKeyword,
				Value:        val,
				DisplayName:  r.DisplayName,
				DisplayValue: r.DisplayValue,
			})
		}
		return out, nil
	}

	// 2. Fallback: read directly from NIC Class registry subkey matching NetCfgInstanceId
	subkeyPath, regErr := findAdapterRegistrySubkey(target.DeviceID)
	if regErr != nil {
		if wmiErr != nil {
			return nil, fmt.Errorf("wmi: %v; registry: %w", wmiErr, regErr)
		}
		return nil, regErr
	}
	props, readErr := readAdapterPropsFromRegistry(subkeyPath)
	if readErr != nil {
		return nil, readErr
	}
	if logger != nil && wmiErr != nil {
		logger.Info("diagnostics: fell back to NIC class registry for advanced props", "subkey", subkeyPath)
	}
	return props, nil
}

func findAdapterRegistrySubkey(deviceID string) (string, error) {
	want := strings.TrimSpace(deviceID)
	if want == "" {
		return "", fmt.Errorf("empty adapter DeviceID")
	}
	parent, err := registry.OpenKey(registry.LOCAL_MACHINE, netClassRegKeyPath, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return "", err
	}
	defer parent.Close()

	names, err := parent.ReadSubKeyNames(-1)
	if err != nil {
		return "", err
	}
	for _, sub := range names {
		subPath := netClassRegKeyPath + `\` + sub
		sk, err := registry.OpenKey(registry.LOCAL_MACHINE, subPath, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		cfgID, _, idErr := sk.GetStringValue("NetCfgInstanceId")
		sk.Close()
		if idErr == nil && strings.EqualFold(strings.TrimSpace(cfgID), want) {
			return subPath, nil
		}
	}
	return "", fmt.Errorf("NIC registry subkey not found for %s", want)
}

func readAdapterPnPCapabilities(deviceID string) (uint64, bool) {
	subkeyPath, err := findAdapterRegistrySubkey(deviceID)
	if err != nil {
		return 0, false
	}
	sk, err := registry.OpenKey(registry.LOCAL_MACHINE, subkeyPath, registry.QUERY_VALUE)
	if err != nil {
		return 0, false
	}
	defer sk.Close()
	val, _, err := sk.GetIntegerValue("PnPCapabilities")
	if err != nil {
		return 0, false
	}
	return val, true
}

func readAdapterPropsFromRegistry(subkeyPath string) ([]AdapterProp, error) {
	sk, err := registry.OpenKey(registry.LOCAL_MACHINE, subkeyPath, registry.QUERY_VALUE|registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return nil, err
	}
	defer sk.Close()

	// Enumerate Ndi\params subkeys so we only inspect properties supported by this NIC driver
	paramsKey, err := registry.OpenKey(registry.LOCAL_MACHINE, subkeyPath+`\Ndi\params`, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return nil, err
	}
	defer paramsKey.Close()

	paramNames, err := paramsKey.ReadSubKeyNames(-1)
	if err != nil {
		return nil, err
	}

	var props []AdapterProp
	for _, kw := range paramNames {
		val, _, vErr := sk.GetStringValue(kw)
		if vErr != nil {
			// Try default value inside Ndi\params\<kw>
			if pk, pErr := registry.OpenKey(registry.LOCAL_MACHINE, subkeyPath+`\Ndi\params\`+kw, registry.QUERY_VALUE); pErr == nil {
				if defVal, _, dErr := pk.GetStringValue("default"); dErr == nil {
					val = defVal
				}
				pk.Close()
			}
		}
		props = append(props, AdapterProp{
			Keyword: kw,
			Value:   val,
		})
	}
	return props, nil
}

func (c *windowsChecker) checkNetProfile(sel adapterSelection) CheckItem {
	var profiles []wmiNetConnProfile
	q := "SELECT Name, InterfaceIndex, NetworkCategory FROM MSFT_NetConnectionProfile"
	if err := wmi.QueryNamespace(q, &profiles, `root\StandardCimv2`); err != nil {
		c.logger.Warn("diagnostics: query MSFT_NetConnectionProfile failed", "err", err)
		return CheckItem{
			ID:          IDNetProfile,
			Title:       "網路設定檔",
			Status:      StatusUnknown,
			Current:     "無法讀取",
			Recommended: "私人",
			Detail:      "無法查詢 Windows 網路設定檔，請於 Windows「設定 → 網路和網際網路」確認已設為私人網路。",
		}
	}

	// Prefer active primary adapter's profile, then target wired adapter's profile, then first profile
	var chosen *wmiNetConnProfile
	if sel.primary != nil {
		for i := range profiles {
			if profiles[i].InterfaceIndex == sel.primary.InterfaceIndex {
				chosen = &profiles[i]
				break
			}
		}
	}
	if chosen == nil && sel.target != nil {
		for i := range profiles {
			if profiles[i].InterfaceIndex == sel.target.InterfaceIndex {
				chosen = &profiles[i]
				break
			}
		}
	}
	if chosen == nil && len(profiles) > 0 {
		chosen = &profiles[0]
	}

	if chosen == nil {
		return CheckItem{
			ID:          IDNetProfile,
			Title:       "網路設定檔",
			Status:      StatusUnknown,
			Current:     "未連線",
			Recommended: "私人",
			Detail:      "目前找不到作用中的網路連線設定檔。",
		}
	}

	return EvaluateNetProfileCategory(chosen.NetworkCategory, chosen.Name)
}

func (c *windowsChecker) checkFirewall() CheckItem {
	item := CheckItem{
		ID:          IDFirewall,
		Title:       "防火牆規則",
		Recommended: "兩條都存在且啟用",
	}

	httpOK, icmpOK, err := queryFirewallRulesCOM()
	if err != nil {
		c.logger.Warn("diagnostics: firewall COM query failed, falling back to registry", "err", err)
		httpOK, icmpOK, err = queryFirewallRulesRegistry()
		if err != nil {
			c.logger.Warn("diagnostics: firewall registry query failed", "err", err)
			item.Status = StatusUnknown
			item.Current = "無法讀取"
			item.Detail = "無法檢查 Windows 防火牆規則，請確認已允許 TCP 47800 與 ICMPv4 Echo 輸入。"
			return item
		}
	}

	switch {
	case httpOK && icmpOK:
		item.Status = StatusOK
		item.Current = "兩條規則皆已啟用"
		item.Detail = fmt.Sprintf("已確認「%s」與「%s」兩條防火牆規則存在且已啟用。", admin.FirewallHTTPRuleName, admin.FirewallICMPRuleName)
		item.Fixable = false
	case httpOK && !icmpOK:
		item.Status = StatusFail
		item.Current = "缺少 Ping 規則"
		item.Detail = fmt.Sprintf("缺少或未啟用「%s」，主機停在登入畫面時手機將無法 ping 通。", admin.FirewallICMPRuleName)
		item.Fixable = true
	case !httpOK && icmpOK:
		item.Status = StatusFail
		item.Current = "缺少 HTTP 47800 規則"
		item.Detail = fmt.Sprintf("缺少或未啟用「%s」，手機將無法連線至 Rouse Host API。", admin.FirewallHTTPRuleName)
		item.Fixable = true
	default:
		item.Status = StatusFail
		item.Current = "兩條規則皆缺少"
		item.Detail = fmt.Sprintf("未找到「%s」與「%s」防火牆規則，請按「修正」自動建立。", admin.FirewallHTTPRuleName, admin.FirewallICMPRuleName)
		item.Fixable = true
	}
	return item
}

func (c *windowsChecker) checkFirewallHTTPS() CheckItem {
	item := CheckItem{
		ID:          IDFirewallHTTPS,
		Title:       "HTTPS port 47801 防火牆規則",
		Recommended: "已啟用",
	}

	httpsOK, err := querySingleFirewallRuleCOM(admin.FirewallHTTPSRuleName)
	if err != nil {
		c.logger.Warn("diagnostics: HTTPS firewall COM query failed, falling back to registry", "err", err)
		httpsOK, err = querySingleFirewallRuleRegistry(admin.FirewallHTTPSRuleName)
		if err != nil {
			c.logger.Warn("diagnostics: HTTPS firewall registry query failed", "err", err)
			item.Status = StatusUnknown
			item.Current = "無法讀取"
			item.Detail = "無法檢查 Windows 防火牆規則，請確認已允許 TCP 47801 輸入。"
			return item
		}
	}

	if httpsOK {
		item.Status = StatusOK
		item.Current = "已啟用"
		item.Detail = fmt.Sprintf("已確認「%s」防火牆規則存在且已啟用。", admin.FirewallHTTPSRuleName)
		item.Fixable = false
	} else {
		item.Status = StatusFail
		item.Current = "缺少或未啟用"
		item.Detail = fmt.Sprintf("缺少或未啟用「%s」，手機將無法透過加密 HTTPS（port 47801）連線至 Rouse Host，請按「修正」自動建立。", admin.FirewallHTTPSRuleName)
		item.Fixable = true
	}
	return item
}

func querySingleFirewallRuleCOM(ruleName string) (bool, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	coErr := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED)
	if coErr == nil {
		defer ole.CoUninitialize()
	}

	unknown, err := oleutil.CreateObject("HNetCfg.FwPolicy2")
	if err != nil {
		return false, err
	}
	defer unknown.Release()

	policy, err := unknown.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return false, err
	}
	defer policy.Release()

	rulesVar, err := oleutil.GetProperty(policy, "Rules")
	if err != nil {
		return false, err
	}
	rulesDisp := rulesVar.ToIDispatch()
	if rulesDisp == nil {
		return false, fmt.Errorf("Rules property is nil")
	}
	defer rulesDisp.Release()

	ruleVar, rErr := oleutil.CallMethod(rulesDisp, "Item", ruleName)
	if rErr != nil {
		return false, nil
	}
	ruleDisp := ruleVar.ToIDispatch()
	if ruleDisp == nil {
		return false, nil
	}
	defer ruleDisp.Release()
	enVar, eErr := oleutil.GetProperty(ruleDisp, "Enabled")
	if eErr != nil {
		return false, nil
	}
	if b, ok := enVar.Value().(bool); ok {
		return b, nil
	}
	return enVar.Val != 0, nil
}

func querySingleFirewallRuleRegistry(ruleName string) (bool, error) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, fwRulesRegKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return false, err
	}
	defer k.Close()

	names, err := k.ReadValueNames(-1)
	if err != nil {
		return false, err
	}
	for _, n := range names {
		val, _, vErr := k.GetStringValue(n)
		if vErr != nil {
			continue
		}
		if !strings.Contains(val, "Active=TRUE") {
			continue
		}
		if strings.Contains(val, "Name="+ruleName) {
			return true, nil
		}
	}
	return false, nil
}

func queryFirewallRulesCOM() (httpOK, icmpOK bool, err error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	coErr := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED)
	if coErr == nil {
		defer ole.CoUninitialize()
	}

	unknown, err := oleutil.CreateObject("HNetCfg.FwPolicy2")
	if err != nil {
		return false, false, err
	}
	defer unknown.Release()

	policy, err := unknown.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return false, false, err
	}
	defer policy.Release()

	rulesVar, err := oleutil.GetProperty(policy, "Rules")
	if err != nil {
		return false, false, err
	}
	rulesDisp := rulesVar.ToIDispatch()
	if rulesDisp == nil {
		return false, false, fmt.Errorf("Rules property is nil")
	}
	defer rulesDisp.Release()

	checkOne := func(name string) bool {
		ruleVar, rErr := oleutil.CallMethod(rulesDisp, "Item", name)
		if rErr != nil {
			return false
		}
		ruleDisp := ruleVar.ToIDispatch()
		if ruleDisp == nil {
			return false
		}
		defer ruleDisp.Release()
		enVar, eErr := oleutil.GetProperty(ruleDisp, "Enabled")
		if eErr != nil {
			return false
		}
		if b, ok := enVar.Value().(bool); ok {
			return b
		}
		return enVar.Val != 0
	}

	return checkOne(admin.FirewallHTTPRuleName), checkOne(admin.FirewallICMPRuleName), nil
}

func queryFirewallRulesRegistry() (httpOK, icmpOK bool, err error) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, fwRulesRegKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return false, false, err
	}
	defer k.Close()

	names, err := k.ReadValueNames(-1)
	if err != nil {
		return false, false, err
	}
	for _, n := range names {
		val, _, vErr := k.GetStringValue(n)
		if vErr != nil {
			continue
		}
		if !strings.Contains(val, "Active=TRUE") {
			continue
		}
		if strings.Contains(val, "Name="+admin.FirewallHTTPRuleName) {
			httpOK = true
		}
		if strings.Contains(val, "Name="+admin.FirewallICMPRuleName) {
			icmpOK = true
		}
	}
	return httpOK, icmpOK, nil
}

func (c *windowsChecker) checkACPower() CheckItem {
	var st systemPowerStatus
	r1, _, err := procGetSystemPowerStatus.Call(uintptr(unsafe.Pointer(&st)))
	if r1 == 0 {
		c.logger.Warn("diagnostics: GetSystemPowerStatus failed", "err", err)
		return CheckItem{
			ID:          IDACPower,
			Title:       "電源",
			Status:      StatusUnknown,
			Current:     "無法偵測",
			Recommended: "接上電源",
			Detail:      "無法取得系統電源狀態。",
		}
	}
	return EvaluateACPower(st.ACLineStatus, st.BatteryFlag)
}

func (c *windowsChecker) checkBIOS() CheckItem {
	return CheckItem{
		ID:          IDBIOS,
		Title:       "BIOS 設定",
		Status:      StatusWarn,
		Current:     "需手動確認",
		Recommended: "開啟 WOL、關閉 ErP",
		Detail:      "請確認 BIOS 已開啟 Wake on LAN，並關閉 ErP／Deep Sleep",
		Fixable:     false,
	}
}
