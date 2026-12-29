#!/bin/sh
set -eu

memory_high=$((1024 * 1024 * 1024))
memory_max=$((1536 * 1024 * 1024))
cpu_percent=80
tasks_max=128

refuse() {
    printf 'Native tests not started: %s\n' "$1" >&2
    exit 1
}

if [ "${1:-}" != --inside-scope ]; then
    command -v systemd-run >/dev/null 2>&1 || refuse 'Linux tests require systemd-run and cgroup v2.'
    exec systemd-run --user --scope --quiet --collect --unit="mothx-native-tests-$$" \
        -p MemoryHigh="$memory_high" -p MemoryMax="$memory_max" -p MemorySwapMax=0 -p OOMPolicy=kill \
        -p CPUQuota="$cpu_percent%" -p CPUQuotaPeriodSec=100ms -p TasksMax="$tasks_max" -p RuntimeMaxSec=10min \
        -- sh "$0" --inside-scope "$@"
fi
shift

IFS=: read -r hierarchy controllers scope < /proc/self/cgroup || refuse 'Cannot read the test cgroup.'
[ "$hierarchy:$controllers" = '0:' ] || refuse 'A unified cgroup v2 hierarchy is required.'

require_limit() {
    read -r value < "/sys/fs/cgroup$scope/$1" && [ "$value" = "$2" ] ||
        refuse "Could not verify $1 = $2. Check the user systemd controller delegation."
}

require_limit memory.high "$memory_high"
require_limit memory.max "$memory_max"
require_limit memory.swap.max 0
require_limit memory.oom.group 1
require_limit cpu.max "$((cpu_percent * 1000)) 100000"
require_limit pids.max "$tasks_max"

available_kib=$(awk '$1 == "MemAvailable:" { print $2; exit }' /proc/meminfo)
[ "${available_kib:-0}" -ge "$((2 * memory_max / 1024))" ] ||
    refuse 'Less than 3 GiB of memory available; reserve at least half for the host.'
exec "$@"
