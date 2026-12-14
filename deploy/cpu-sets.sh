#!/bin/sh

# List the host CPU sets to pin King350 workers to, using Linux affinity and sibling topology
# Print one colon-separated list for the King350 Compose generator

set -eu

awk -v workers="${WORKERS:-1}" '
function expand_cpu_list(list, cpus,    ranges, bounds, range_count, i, cpu, last, count) {
  range_count = split(list, ranges, ",")
  for (i = 1; i <= range_count; i++) {
    last = split(ranges[i], bounds, "-") == 2 ? bounds[2] : bounds[1]
    for (cpu = bounds[1] + 0; cpu <= last; cpu++) {
      cpus[++count] = cpu
    }
  }
  return count
}

/^Cpus_allowed_list:/ {
  cpu_count = expand_cpu_list($2, cpus)
  exit
}

END {
  if (!cpu_count) {
    print "Could not read the CPU affinity of the Linux host." > "/dev/stderr"
    exit 1
  }

  for (i = 1; i <= cpu_count; i++) {
    allowed[cpus[i]] = 1
  }

  for (i = 1; i <= cpu_count; i++) {
    cpu = cpus[i]
    if (cpu in assigned) continue

    path = "/sys/devices/system/cpu/cpu" cpu "/topology/thread_siblings_list"
    sibling_count = 0
    if ((getline list < path) > 0) {
      sibling_count = expand_cpu_list(list, siblings)
    }
    close(path)

    # Keep at most two threads per core and reserve the full sibling set.
    width = 0
    pool = ""
    for (j = 1; j <= sibling_count; j++) {
      sibling = siblings[j]
      if (!(sibling in allowed)) continue
      assigned[sibling] = 1
      if (width == 0) pool = sibling
      if (width == 1) pool = pool "," sibling
      if (width < 2) width++
    }
    if (!width) {
      missing_topology = 1
      width = 1
      pool = cpu
    }
    sets[width, ++counts[width]] = pool
  }

  if (missing_topology) {
    print "Some CPU topology is unavailable. Counting those logical CPUs individually." > "/dev/stderr"
  }

  available = counts[1] + counts[2]
  if (workers == "all") {
    workers = available
  }
  if (workers !~ /^[0-9]+$/ || workers < 1) {
    print "WORKERS must be a positive integer or all." > "/dev/stderr"
    exit 1
  }
  if (workers > available) {
    print "WORKERS=" workers " exceeds the " available " CPU sets available on this host." > "/dev/stderr"
    exit 1
  }

  # Prefer full sibling pairs when fewer than all workers are requested.
  for (width = 2; width >= 1; width--) {
    for (i = 1; i <= counts[width] && written < workers; i++) {
      printf "%s%s", (written++ ? ":" : ""), sets[width, i]
    }
  }
  printf "\n"
}
' /proc/self/status
