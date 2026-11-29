import assert from 'node:assert/strict'
import test from 'node:test'
import { classifyUpstreamError, upstreamLabel, upstreamSummary } from '../src/lib/upstream.ts'

test('上游 / 网络错误按原因归类，摘要带 HTTP 状态码', () => {
  assert.equal(
    classifyUpstreamError('请求模型列表: Get "http://127.0.0.1:9/v1/models": dial tcp 127.0.0.1:9: connectex: No connection could be made'),
    'connect',
  )
  assert.equal(classifyUpstreamError('请求模型列表: Get "http://x/v1/models": context deadline exceeded'), 'timeout')
  assert.equal(classifyUpstreamError('模型列表 GET /v1/models 返回 HTTP 401: {"error":{"message":"Invalid API key"}}'), 'auth')
  assert.equal(classifyUpstreamError('模型列表 GET /v1/models 返回 HTTP 429'), 'rate_limited')
  assert.equal(classifyUpstreamError('net/http: TLS handshake timeout'), 'tls')
  assert.equal(classifyUpstreamError('模型列表 GET /v1/models 返回 HTTP 503: upstream unavailable'), 'server')
  assert.equal(classifyUpstreamError('解析模型列表响应: invalid character'), 'bad_response')
  assert.equal(classifyUpstreamError('something odd happened'), 'unknown')
  assert.equal(upstreamSummary('something odd happened'), null)
  assert.equal(upstreamSummary('模型列表 GET /v1/models 返回 HTTP 401: x'), '上游鉴权失败（HTTP 401）')
  assert.equal(
    upstreamSummary('全部 2 把可用 key 均被上游拒绝：key #1 鉴权失败（HTTP 401）；key #2 限流（HTTP 429）'),
    '上游鉴权失败（HTTP 401）',
  )
})

test('表格单元格：能归类给摘要，否则原文', () => {
  assert.equal(upstreamLabel('Get "http://x": dial tcp x: connection refused'), '无法连接上游')
  assert.equal(upstreamLabel('custom error text'), 'custom error text')
})
