import assert from 'node:assert/strict'
import test from 'node:test'
import { applyModelSelection, upstreamModelOptions, withCurrentUpstream } from '../src/lib/modelSelection.ts'

test('append merges, de-duplicates and preserves current order', () => {
  assert.deepEqual(applyModelSelection(['manual-a', 'shared'], ['shared', 'upstream-b', 'upstream-b'], 'append'), [
    'manual-a',
    'shared',
    'upstream-b',
  ])
})

test('replace without catalog falls back to the whole selection', () => {
  assert.deepEqual(applyModelSelection(['manual-a', 'old-model'], ['alias-a', 'alias-b', 'alias-a'], 'replace'), ['alias-a', 'alias-b'])
})

test('replace swaps catalog models but keeps models typed outside the catalog', () => {
  assert.deepEqual(
    applyModelSelection(['manual-a', 'old-model', 'kept'], ['alias-a', 'alias-b'], 'replace', ['old-model', 'alias-a', 'alias-b']),
    ['manual-a', 'kept', 'alias-a', 'alias-b'],
  )
})

test('replace with nothing selected only removes catalog models', () => {
  assert.deepEqual(applyModelSelection(['manual-a', 'old-model'], [], 'replace', ['old-model']), ['manual-a'])
})

// T171：渠道已保存的对外模型按 model_mapping 反查为别名绑定可选的上游名
test('upstream options map public names through model_mapping and label mapped entries', () => {
  assert.deepEqual(upstreamModelOptions(['gpt-4o', 'gpt-4o-mini'], { 'gpt-4o': 'openai/gpt-4o' }), [
    { value: 'openai/gpt-4o', label: 'gpt-4o → openai/gpt-4o' },
    { value: 'gpt-4o-mini', label: 'gpt-4o-mini' },
  ])
})

test('upstream options de-duplicate several public names sharing one upstream and skip blanks', () => {
  assert.deepEqual(upstreamModelOptions(['a', 'b', 'c'], { a: 'vendor/x', b: 'vendor/x', c: '   ' }), [
    { value: 'vendor/x', label: 'a → vendor/x' },
    { value: 'c', label: 'c' },
  ])
})

test('upstream options handle null models / mapping', () => {
  assert.deepEqual(upstreamModelOptions(null, null), [])
  assert.deepEqual(upstreamModelOptions(undefined, undefined), [])
  assert.deepEqual(upstreamModelOptions(['m'], null), [{ value: 'm', label: 'm' }])
})

test('current upstream not in the list is appended as a labelled option, in-list or blank values are untouched', () => {
  const options = upstreamModelOptions(['a'], null)
  assert.deepEqual(
    withCurrentUpstream(options, 'manual/x', (model) => model + '!'),
    [
      { value: 'a', label: 'a' },
      { value: 'manual/x', label: 'manual/x!' },
    ],
  )
  assert.equal(
    withCurrentUpstream(options, 'a', (model) => model + '!'),
    options,
  )
  assert.equal(
    withCurrentUpstream(options, '  ', (model) => model + '!'),
    options,
  )
})
