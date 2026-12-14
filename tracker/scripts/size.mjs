import { readFileSync } from 'node:fs'
import { gzipSync } from 'node:zlib'

const BUDGET = 5120
const bundle = readFileSync(new URL('../dist/spur.js', import.meta.url))
const gzipped = gzipSync(bundle, { level: 9 }).length

console.log(`dist/spur.js: ${bundle.length} bytes raw, ${gzipped} bytes gzipped (budget ${BUDGET})`)

if (gzipped > BUDGET) {
  console.error(`Over budget by ${gzipped - BUDGET} bytes.`)
  process.exit(1)
}
