import assert from 'node:assert/strict'
import test from 'node:test'
import { shouldReloadAfterUpdate } from '../src/components/updateReload.ts'

test('update reload happens only after a started update reaches the target version', () => {
  assert.equal(shouldReloadAfterUpdate(false, '0.19.2', '0.19.2'), false)
  assert.equal(shouldReloadAfterUpdate(true, '0.19.2', '0.19.2'), true)
  assert.equal(shouldReloadAfterUpdate(true, 'v0.19.2', '0.19.2'), true)
  assert.equal(shouldReloadAfterUpdate(true, '0.19.1', '0.19.2'), false)
  assert.equal(shouldReloadAfterUpdate(true, '', ''), false)
})
