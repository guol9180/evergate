import { spawnSync } from 'node:child_process'
import { existsSync, readFileSync, readdirSync } from 'node:fs'
import { homedir } from 'node:os'
import { resolve } from 'node:path'

const candidates = [
  process.env.PROJECT_DOCS_SCRIPT,
  resolve(homedir(), '.agents/skills/project-docs/scripts/project_docs.py'),
  resolve(homedir(), '.codex/skills/project-docs/scripts/project_docs.py'),
].filter(Boolean)
const script = candidates.find(existsSync)
if (!script) {
  console.error('project_docs.py not found; set PROJECT_DOCS_SCRIPT to the project-docs skill script')
  process.exit(2)
}
const cardPattern = /^####\s+(T\d+[A-Za-z]*)\s*[:：]/gm
const statePattern = /^-\s+状态\s*[:：]\s*([A-Za-z-]+)/m
function readCards(path) {
  const text = readFileSync(path, 'utf8')
  const matches = [...text.matchAll(cardPattern)]
  return matches.map((match, index) => {
    const end = index + 1 < matches.length ? matches[index + 1].index : text.length
    return { id: match[1], state: statePattern.exec(text.slice(match.index, end))?.[1] }
  })
}
const planCards = readCards(resolve('DEVELOP_PLAN.md'))
if (planCards.some((card) => card.state === 'done' || card.state === 'canceled')) {
  console.error('DEVELOP_PLAN.md contains a closed card; archive it first')
  process.exit(1)
}
const archiveDir = resolve('docs/archive')
const archivedCards = readdirSync(archiveDir)
  .filter((name) => name.endsWith('.md'))
  .flatMap((name) => readCards(resolve(archiveDir, name)))
  .filter((card) => card.state === 'done' || card.state === 'canceled')
if (archivedCards.some((card) => !card.id)) {
  console.error('archive contains a card without an id')
  process.exit(1)
}
const args = [script, 'check', '--root', resolve('.'), '--full', ...process.argv.slice(2)]
const result = spawnSync('python', args, { stdio: 'inherit' })
if (result.error) {
  console.error(result.error.message)
  process.exit(2)
}
process.exit(result.status ?? 1)
