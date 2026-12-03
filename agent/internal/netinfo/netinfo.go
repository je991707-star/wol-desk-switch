package netinfo

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
)

type InterfaceInfo struct {
	Name string
	MAC  string
	IP   string
}

var ErrInvalidMAC = errors.New("invalid MAC address")

// NormalizeMAC validates and normalizes a MAC address (accepting ':' or '-', 1-2 hex digits per octet)
// into uppercase colon-separated 2-digit octets (e.g. "0A:0B:CC:DD:EE:FF").
func NormalizeMAC(input string) (string, error) {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return "", ErrInvalidMAC
	}

	hasColon := strings.Contains(trimmed, ":")
	hasHyphen := strings.Contains(trimmed, "-")
	if hasColon == hasHyphen {
		return "", ErrInvalidMAC
	}

	sep := ":"
	if hasHyphen {
		sep = "-"
	}

	parts := strings.Split(trimmed, sep)
	if len(parts) != 6 {
		return "", ErrInvalidMAC
	}

	var out [6]string
	for i, part := range parts {
		if len(part) < 1 || len(part) > 2 {
			return "", ErrInvalidMAC
		}
		v, err := strconv.ParseUint(part, 16, 8)
		if err != nil {
			return "", ErrInvalidMAC
		}
		out[i] = fmt.Sprintf("%02X", v)
	}
	return strings.Join(out[:], ":"), nil
}

// ResolvePrimary finds the primary outbound network interface using net.Dial("udp", "8.8.8.8:53")
// (no packets are transmitted) and matches it against net.Interfaces().
// If configuredMAC is non-empty and valid, it overrides the returned MAC and prefers the matching adapter.
func ResolvePrimary(configuredMAC string) (InterfaceInfo, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return InterfaceInfo{}, fmt.Errorf("list network interfaces: %w", err)
	}

	if m := strings.TrimSpace(configuredMAC); m != "" {
		norm, err := NormalizeMAC(m)
		if err == nil {
			for _, iface := range ifaces {
				if formatHardwareAddr(iface.HardwareAddr) == norm {
					return InterfaceInfo{
						Name: iface.Name,
						MAC:  norm,
						IP:   firstIPv4(iface),
					}, nil
				}
			}
			// Manual MAC configured even if adapter name not matched locally
			outbound := findOutboundInterface(ifaces)
			outbound.MAC = norm
			return outbound, nil
		}
	}

	if info := findOutboundInterface(ifaces); info.MAC != "" {
		return info, nil
	}

	// Fallback if machine has no default route yet: first Up non-loopback interface with a 6-byte MAC
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		mac := formatHardwareAddr(iface.HardwareAddr)
		if mac != "" {
			return InterfaceInfo{
				Name: iface.Name,
				MAC:  mac,
				IP:   firstIPv4(iface),
			}, nil
		}
	}

	return InterfaceInfo{}, errors.New("no active network interface with MAC found")
}

func findOutboundInterface(ifaces []net.Interface) InterfaceInfo {
	conn, err := net.Dial("udp", "8.8.8.8:53")
	if err != nil {
		return InterfaceInfo{}
	}
	defer conn.Close()

	udpAddr, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok || udpAddr.IP == nil {
		return InterfaceInfo{}
	}
	localIP := udpAddr.IP.To4()
	if localIP == nil {
		localIP = udpAddr.IP
	}

	for _, iface := range ifaces {
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil {
				continue
			}
			if ip.Equal(localIP) {
				return InterfaceInfo{
					Name: iface.Name,
					MAC:  formatHardwareAddr(iface.HardwareAddr),
					IP:   localIP.String(),
				}
			}
		}
	}
	return InterfaceInfo{IP: localIP.String()}
}

func formatHardwareAddr(hw net.HardwareAddr) string {
	if len(hw) != 6 {
		return ""
	}
	allZero := true
	for _, b := range hw {
		if b != 0 {
			allZero = false
			break
		}
	}
	if allZero {
		return ""
	}
	return fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X", hw[0], hw[1], hw[2], hw[3], hw[4], hw[5])
}

func firstIPv4(iface net.Interface) string {
	addrs, err := iface.Addrs()
	if err != nil {
		return ""
	}
	for _, a := range addrs {
		if ipNet, ok := a.(*net.IPNet); ok {
			if ip4 := ipNet.IP.To4(); ip4 != nil {
				return ip4.String()
			}
		}
	}
	return ""
}
