import assert from 'node:assert/strict'
import test from 'node:test'
import { MINIMUM_NPM_CLI, meetsMinimum } from './ensure-npm-cli.mjs'

test('Trusted Publishing npm CLI gate compares semantic versions against the official minimum', () => {
  assert.equal(MINIMUM_NPM_CLI, '11.5.1')
  assert.equal(meetsMinimum('10.9.8'), false)
  assert.equal(meetsMinimum('11.5.0'), false)
  assert.equal(meetsMinimum('11.5.1'), true)
  assert.equal(meetsMinimum('11.5.2'), true)
  assert.equal(meetsMinimum('11.9.0'), true)
  assert.equal(meetsMinimum('12.0.0'), true)
  // 与门槛同号的预发布版不算满足
  assert.equal(meetsMinimum('11.5.1-rc.1'), false)
  assert.equal(meetsMinimum('11.5.0', '11.5.1'), false)
})
