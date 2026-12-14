#!/bin/sh

# Enable or disable CPU turbo on the Linux host for King350 calibration and deployment
# Install a systemd service to reapply the chosen setting at boot

set -eu

case "${1:-}" in
  on) boost=1; no_turbo=0 ;;
  off) boost=0; no_turbo=1 ;;
  *) echo "Usage: sudo sh $0 on|off" >&2; exit 2 ;;
esac

if [ "$(id -u)" -ne 0 ]; then
  echo "Run this script with sudo on the Linux host." >&2
  exit 1
fi

cpu_root=/sys/devices/system/cpu
helper=/usr/local/sbin/yowking-cpu-turbo
unit_dir=/etc/systemd/system
unit=yowking-cpu-turbo.service

write_boost_controls() {
  value=$1
  shift
  is_present=false
  has_failed=false
  for control in "$@"; do
    [ -f "$control" ] || continue
    is_present=true
    (printf '%s\n' "$value" > "$control") 2>/dev/null || true
    if [ "$(cat "$control" 2>/dev/null)" != "$value" ]; then
      echo "Could not set $control to $value." >&2
      has_failed=true
    fi
  done
  [ "$is_present" = true ] && [ "$has_failed" = false ]
}

apply_turbo() {
  if write_boost_controls "$no_turbo" "$cpu_root/intel_pstate/no_turbo" ||
    write_boost_controls "$boost" "$cpu_root/cpufreq/boost" ||
    write_boost_controls "$boost" "$cpu_root"/cpufreq/policy*/boost ||
    write_boost_controls "$boost" "$cpu_root"/cpu[0-9]*/cpufreq/boost ||
    write_boost_controls "$boost" "$cpu_root"/cpufreq/policy*/cpb; then
    return 0
  fi
  if command -v cpupower >/dev/null 2>&1 && cpupower set --turbo-boost "$boost"; then
    return 0
  fi
  echo "No usable Linux turbo control was found. Check host firmware settings." >&2
  return 1
}

if [ "${2:-}" = --apply ]; then
  apply_turbo
  exit
fi

if ! command -v systemctl >/dev/null 2>&1 || [ ! -d /run/systemd/system ]; then
  echo "A running systemd instance is required to save the turbo setting at boot." >&2
  exit 1
fi

apply_turbo
if [ "$0" != "$helper" ]; then
  install -D -m 0755 "$0" "$helper"
fi
unit_file=$(mktemp "$unit_dir/.$unit.XXXXXX")
trap 'rm -f "$unit_file"' EXIT
cat > "$unit_file" <<EOF
[Unit]
Description=Set the YowKing host CPU turbo policy
After=systemd-modules-load.service
Before=docker.service

[Service]
Type=oneshot
ExecStart=$helper $1 --apply

[Install]
WantedBy=multi-user.target
EOF
chmod 0644 "$unit_file"
mv "$unit_file" "$unit_dir/$unit"
systemctl daemon-reload
systemctl enable "$unit"
echo "CPU turbo is $1. $unit will reapply it at boot."
