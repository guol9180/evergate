import assert from 'node:assert/strict'
import test from 'node:test'
import { modelFacetOptions } from '../src/lib/logModels.ts'

test('模型候选跳过空模型名，当前值不在候选里时补一项', () => {
  const options = modelFacetOptions(
    [
      { model: '', requests: 4 },
      { model: 'gpt-4o', requests: 3 },
    ],
    '',
  )
  assert.deepEqual(
    options.map((option) => option.value),
    ['gpt-4o'],
  )
  assert.equal(options[0].label, 'gpt-4o（3 次）')
  const withCurrent = modelFacetOptions([{ model: 'gpt-4o', requests: 3 }], 'custom-model')
  assert.deepEqual(
    withCurrent.map((option) => option.value),
    ['custom-model', 'gpt-4o'],
  )
})
