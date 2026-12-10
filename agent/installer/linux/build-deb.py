#!/usr/bin/env python3
"""
Cross-platform packager for Rouse Host Linux (x64 / amd64).
Builds BOTH:
  1. Debian package: dist/rouse-host_<version>_amd64.deb (valid GNU ar + control.tar.gz + data.tar.gz)
  2. Universal x64 tarball: dist/rouse-host-<version>-linux-amd64.tar.gz
Normalizes all text/shell files to Unix LF and sets exact POSIX permissions even on Windows.
"""

import io
import os
import sys
import tarfile
import time
from pathlib import Path


def to_lf(data: bytes) -> bytes:
    return data.replace(b"\r\n", b"\n")


def add_tar_bytes(tf: tarfile.TarFile, arcname: str, data: bytes, mode: int, mtime: int) -> None:
    info = tarfile.TarInfo(name=arcname)
    info.size = len(data)
    info.mode = mode
    info.uid = 0
    info.gid = 0
    info.uname = "root"
    info.gname = "root"
    info.mtime = mtime
    tf.addfile(info, io.BytesIO(data))


def make_tar_gz(entries: list[tuple[str, bytes, int]], mtime: int) -> bytes:
    buf = io.BytesIO()
    with tarfile.open(fileobj=buf, mode="w:gz", format=tarfile.GNU_FORMAT) as tf:
        for arcname, data, mode in entries:
            add_tar_bytes(tf, arcname, data, mode, mtime)
    return buf.getvalue()


def make_ar_member(name: str, data: bytes, mtime: int) -> bytes:
    # Standard Debian .deb uses BSD/GNU ar without trailing slash in member names.
    header = (
        f"{name:<16}"
        f"{mtime:<12d}"
        f"{0:<6d}"
        f"{0:<6d}"
        f"{0o100644:<8o}"
        f"{len(data):<10d}"
        "`\n"
    ).encode("ascii")
    if len(header) != 60:
        raise ValueError(f"invalid ar header length {len(header)} for {name}")
    out = header + data
    if len(data) % 2 == 1:
        out += b"\n"
    return out


def build_packages(repo_root: Path, binary_path: Path, version: str) -> None:
    linux_dir = repo_root / "agent" / "installer" / "linux"
    dist_dir = repo_root / "dist"
    dist_dir.mkdir(parents=True, exist_ok=True)
    mtime = int(time.time())

    bin_bytes = binary_path.read_bytes()
    service_bytes = to_lf((linux_dir / "rouse-host.service").read_bytes())
    polkit_bytes = to_lf((linux_dir / "50-rouse-host.rules").read_bytes())
    desktop_bytes = to_lf((linux_dir / "rouse-host.desktop").read_bytes())
    install_sh = to_lf((linux_dir / "install.sh").read_bytes())
    uninstall_sh = to_lf((linux_dir / "uninstall.sh").read_bytes())

    icon_path = repo_root / "agent" / "cmd" / "rouse-host" / "winres" / "icon.png"
    icon_bytes = icon_path.read_bytes() if icon_path.exists() else None

    # 1. Universal x64 tarball
    tar_prefix = f"rouse-host-{version}-linux-amd64"
    tar_entries: list[tuple[str, bytes, int]] = [
        (f"{tar_prefix}/rouse-host", bin_bytes, 0o755),
        (f"{tar_prefix}/install.sh", install_sh, 0o755),
        (f"{tar_prefix}/uninstall.sh", uninstall_sh, 0o755),
        (f"{tar_prefix}/rouse-host.service", service_bytes, 0o644),
        (f"{tar_prefix}/50-rouse-host.rules", polkit_bytes, 0o644),
        (f"{tar_prefix}/rouse-host.desktop", desktop_bytes, 0o644),
    ]
    tar_out = dist_dir / f"{tar_prefix}.tar.gz"
    tar_out.write_bytes(make_tar_gz(tar_entries, mtime))
    print(f"Built universal tarball: {tar_out} ({tar_out.stat().st_size} bytes)")

    # 2. Debian .deb package
    data_entries: list[tuple[str, bytes, int]] = [
        ("./usr/bin/rouse-host", bin_bytes, 0o755),
        ("./lib/systemd/system/rouse-host.service", service_bytes, 0o644),
        ("./etc/polkit-1/rules.d/50-rouse-host.rules", polkit_bytes, 0o644),
        ("./usr/share/applications/rouse-host.desktop", desktop_bytes, 0o644),
    ]
    if icon_bytes is not None:
        data_entries.append(("./usr/share/icons/hicolor/256x256/apps/rouse-host.png", icon_bytes, 0o644))

    installed_kb = max(1, sum(len(d) for _, d, _ in data_entries) // 1024)
    control_text = (
        f"Package: rouse-host\n"
        f"Version: {version}\n"
        f"Section: net\n"
        f"Priority: optional\n"
        f"Architecture: amd64\n"
        f"Installed-Size: {installed_kb}\n"
        f"Recommends: ethtool\n"
        f"Maintainer: Rouse <https://github.com/je991707-star/wol-desk-switch>\n"
        f"Description: Rouse Host passive LAN monitor and power control daemon\n"
        f" Provides passive HTTPS/HTTP LAN endpoints for the Rouse Android app,\n"
        f" including hardware metrics, remote shutdown, and WOL diagnostics.\n"
    ).encode("utf-8")

    postinst_text = to_lf(b"""#!/bin/sh
set -e

if [ "$1" = "configure" ]; then
    if ! id -u rouse >/dev/null 2>&1; then
        useradd --system --no-create-home --shell /usr/sbin/nologin rouse 2>/dev/null || \
        useradd --system --no-create-home --shell /sbin/nologin rouse
    fi
    for grp in video render; do
        if getent group "$grp" >/dev/null 2>&1; then
            usermod -aG "$grp" rouse 2>/dev/null || true
        fi
    done

    mkdir -p /etc/rouse-host /var/log/rouse-host
    /usr/bin/rouse-host --init-config --config /etc/rouse-host/config.json
    chown -R rouse:rouse /etc/rouse-host /var/log/rouse-host
    chmod 0750 /etc/rouse-host /var/log/rouse-host
    chmod 0640 /etc/rouse-host/config.json
    chmod 0644 /etc/rouse-host/server.crt
    chmod 0600 /etc/rouse-host/server.key

    /usr/bin/rouse-host --firewall add || true

    if [ -d /run/systemd/system ]; then
        systemctl daemon-reload || true
        systemctl enable rouse-host.service || true
        systemctl restart rouse-host.service || true
    fi

    echo "Rouse Host installed. Run 'sudo rouse-host --pair-qr' to display the pairing QR code."
fi
exit 0
""")

    prerm_text = to_lf(b"""#!/bin/sh
set -e

if [ "$1" = "remove" ] || [ "$1" = "purge" ]; then
    if [ -d /run/systemd/system ]; then
        systemctl disable --now rouse-host.service 2>/dev/null || true
        systemctl disable --now rouse-wol.service 2>/dev/null || true
    fi
    if [ -x /usr/bin/rouse-host ]; then
        /usr/bin/rouse-host --firewall remove || true
    fi
fi
exit 0
""")

    postrm_text = to_lf(b"""#!/bin/sh
set -e

if [ -d /run/systemd/system ]; then
    systemctl daemon-reload 2>/dev/null || true
fi

if [ "$1" = "purge" ]; then
    rm -rf /etc/rouse-host /var/log/rouse-host /etc/systemd/system/rouse-wol.service
fi
exit 0
""")

    control_tar = make_tar_gz(
        [
            ("./control", control_text, 0o644),
            ("./postinst", postinst_text, 0o755),
            ("./prerm", prerm_text, 0o755),
            ("./postrm", postrm_text, 0o755),
        ],
        mtime,
    )
    data_tar = make_tar_gz(data_entries, mtime)
    debian_binary = b"2.0\n"

    deb_bytes = (
        b"!<arch>\n"
        + make_ar_member("debian-binary", debian_binary, mtime)
        + make_ar_member("control.tar.gz", control_tar, mtime)
        + make_ar_member("data.tar.gz", data_tar, mtime)
    )
    deb_out = dist_dir / f"rouse-host_{version}_amd64.deb"
    deb_out.write_bytes(deb_bytes)
    print(f"Built Debian package:    {deb_out} ({deb_out.stat().st_size} bytes)")


if __name__ == "__main__":
    if len(sys.argv) != 4:
        print("Usage: build-deb.py <repo_root> <linux_binary_path> <version>", file=sys.stderr)
        sys.exit(2)
    build_packages(Path(sys.argv[1]), Path(sys.argv[2]), sys.argv[3])
