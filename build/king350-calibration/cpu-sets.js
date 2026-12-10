const { readFileSync } = require('node:fs')

function parseCpuList(list) {
  return list.trim().split(',').flatMap(range => {
    const [first, last = first] = range.split('-').map(Number)
    return Array.from({ length: last - first + 1 }, (_, index) => first + index)
  })
}

function selectCpuSets(requested = process.env.CAL_WORKERS ?? '1') {
  const status = readFileSync('/proc/self/status', 'utf8')
  const cpuList = status.match(/^Cpus_allowed_list:\s*([\d,-]+)/m)
  if (!cpuList) throw new Error('Could not read the CPUs available to Docker')
  const allowed = parseCpuList(cpuList[1])
  const assigned = new Set()
  const sets = []
  let hasMissingTopology = false

  for (const cpu of allowed) {
    if (assigned.has(cpu)) continue
    let siblings = [cpu]
    try {
      const path = `/sys/devices/system/cpu/cpu${cpu}/topology/thread_siblings_list`
      siblings = parseCpuList(readFileSync(path, 'utf8')).filter(id => allowed.includes(id))
    } catch {
      hasMissingTopology = true
    }
    for (const sibling of siblings) assigned.add(sibling)
    sets.push(siblings.slice(0, 2))
  }

  if (hasMissingTopology) {
    console.error('Some CPU topology is unavailable. Counting those logical CPUs individually.')
  }

  const count = requested === 'all' ? sets.length : Number(requested)
  if (!Number.isSafeInteger(count) || count < 1) {
    throw new Error('CAL_WORKERS must be a positive integer or all')
  }
  if (count > sets.length) {
    throw new Error(`CAL_WORKERS=${count} exceeds the ${sets.length} CPU sets available to Docker`)
  }
  return sets.sort((a, b) => b.length - a.length).slice(0, count).map(cpus => cpus.join(','))
}

module.exports = { selectCpuSets }

if (require.main === module) {
  try {
    console.log(selectCpuSets().join(':'))
  } catch (error) {
    console.error(error.message)
    process.exitCode = 1
  }
}
