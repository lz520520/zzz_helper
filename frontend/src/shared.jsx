import React, { useEffect, useState } from 'react'
import webApiVersion from '../../res/web_api_version.txt?raw'

export const moves = {
  basic: '普通攻击',
  'basic.slaughter': '落华·重戮（普攻）',
  'basic.downfall': '落华·崩坠（普攻）',
  dash: '冲刺攻击',
  dodge: '闪避反击',
  special: '特殊技',
  'special.ex': '强化特殊技',
  'assist.followup': '支援突击',
  chain: '连携技',
  ultimate: '终结技',
  assist: '支援技',
  follow_up: '追加攻击',
  other: '其他',
}
export const sources = {
  input: '本次配置',
  default: '尚未估算',
  preset: '角色预设（估算）',
  user: '人工设定',
  agent: 'Agent 估算',
}
export const triggerSources = {
  ...sources,
  preset: '角色参考循环',
  generic: '装备通用估算',
  input: '本次配置',
  unknown: '尚未估算',
  ineligible: '特性不符',
}
export function weightsFor(profiles, agent, scenario) {
  const scene = scenario.trim() || '默认'
  const mine = profiles.filter(w => w.agent === agent)
  return mine.find(w => w.source !== 'preset' && !w.forReference && w.scenario === scene)
    || mine.find(w => w.source === 'preset' && w.reference === scene)
    || (scene === '默认' && mine.find(w => w.source === 'preset' && !w.optIn && !w.teammates?.length && !w.attackAlly && !w.stun && w.sequence))
}
export const num = (n) =>
  Number(n).toLocaleString('zh-CN', { maximumFractionDigits: 2 })
export const pct = (n) => (n > 0 ? '+' : '') + Number(n).toFixed(2) + '%'
export function scanDuration(ms) {
  const seconds = Math.round(ms / 1000)
  return seconds < 60 ? seconds + ' 秒' : Math.floor(seconds / 60) + ' 分 ' + seconds % 60 + ' 秒'
}
export const discName = (d) =>
  d ? d.set + ' [' + d.slot + '] · ' + (d.id || '').slice(0, 6) : '空槽'
export function substatOrder(disc, defs) {
  const sub = disc.sub || {}
  const keys = Object.keys(sub)
  for (const source of ['game', 'roster']) {
    const order = disc.subOrder?.[source]
    if (Array.isArray(order) && order.length && order.length === keys.length &&
        new Set(order).size === keys.length && order.every(k => Object.hasOwn(sub, k))) {
      return { source, keys: order }
    }
  }
  const known = defs.map(d => d.key).filter(k => Object.hasOwn(sub, k))
  return { source: '', keys: [...known, ...keys.filter(k => !known.includes(k)).sort()] }
}

export function statText(stats, defs, keys = Object.keys(stats || {})) {
  return keys
    .map(k => {
      const d = defs.find((s) => s.key === k)
      const v = stats[k]
      return (d?.label || k) + ' ' + (d?.percent ? num(v * 100) + '%' : num(v))
    })
    .join(' / ')
}
function accessHeaders() {
  const token = sessionStorage.getItem('zzz-token')
  return token ? { Authorization: 'Bearer ' + token } : {}
}
function apiError(status, message) {
  return Object.assign(new Error(message), { status })
}
async function readSearchStream(response, onProgress) {
  const reader = response.body.pipeThrough(new TextDecoderStream()).getReader()
  let fragments = []
  try {
    while (true) {
      const {value, done} = await reader.read()
      if (done) throw new Error('搜索连接已中断，未收到完整的计算报告')
      let start = 0
      for (let end = value.indexOf('\n'); end !== -1; end = value.indexOf('\n', start)) {
        fragments.push(value.slice(start, end))
        const event = JSON.parse(fragments.join(''))
        fragments = []
        if (event.error) throw new Error(event.error)
        if (event.result) return event.result
        if (event.progress) onProgress(event.progress)
        start = end + 1
      }
      if (start < value.length) fragments.push(value.slice(start))
    }
  } catch (err) {
    reader.cancel().catch(() => {})
    throw err
  } finally {
    reader.releaseLock()
  }
}

export async function api(op, data = {}, signal, onProgress) {
  const res = await fetch('/api/op/' + op, {
    method: 'POST',
    signal,
    headers: {
      'Content-Type': 'application/json',
      'X-ZZZ-Web-API': webApiVersion.trim(),
      ...(onProgress && {Accept: 'application/x-ndjson'}),
      ...(op !== 'workspace' && sessionStorage.getItem('zzz-profile')
        ? { 'X-ZZZ-Profile': sessionStorage.getItem('zzz-profile') }
        : {}),
      ...accessHeaders(),
    },
    body: JSON.stringify(data),
  })
  if (res.ok && onProgress) {
    if (!res.headers.get('Content-Type')?.startsWith('application/x-ndjson')) {
      throw apiError(res.status, '服务未返回搜索进度，请刷新页面核对版本')
    }
    return readSearchStream(res, onProgress)
  }
  if (!res.headers.get('Content-Type')?.toLowerCase().includes('application/json')) {
    throw apiError(res.status, `接口 ${op} 返回了非 JSON 响应（HTTP ${res.status}）。请核对研究室地址和服务版本。`)
  }
  if (op === 'workspace' && res.ok && res.headers.get('X-ZZZ-Web-API') !== webApiVersion.trim()) {
    throw apiError(412, '网页与 Go 服务的接口版本不一致，请从同一发布目录启动服务后刷新页面。')
  }
  let body
  try {
    body = await res.json()
  } catch (error) {
    if (!(error instanceof SyntaxError)) throw error
    throw apiError(res.status, `接口 ${op} 的 JSON 响应格式有误（HTTP ${res.status}）。`)
  }
  if (!res.ok) throw apiError(res.status, body?.error || `接口 ${op} 请求失败（HTTP ${res.status}）。`)
  return body
}
export function Field({ title, children }) {
  return (
    <label className="field">
      <span>{title}</span>
      {children}
    </label>
  )
}
export function Select({ items, blank, ...props }) {
  return (
    <select {...props}>
      {blank !== undefined && <option value="">{blank}</option>}
      {items.map((v) => {
        const [id, name] = Array.isArray(v) ? v : [v, v]
        return (
          <option key={id} value={id}>
            {name}
          </option>
        )
      })}
    </select>
  )
}
export function Panel({ title, side, children, className = '', collapsible = false, defaultOpen = false }) {
  const heading = <><h2>{title}</h2>{side}</>
  if (collapsible) {
    return (
      <details className={'panel fold-panel ' + className} open={defaultOpen}>
        <summary className="panel-head">{heading}</summary>
        <div className="fold-content">{children}</div>
      </details>
    )
  }
  return (
    <section className={'panel ' + className}>
      <header className="panel-head">{heading}</header>
      {children}
    </section>
  )
}
export function JsonEditor({ value, onChange, rows = 5, label }) {
  return (
    <textarea
      aria-label={label}
      className="code"
      rows={rows}
      value={value}
      onChange={(e) => onChange(e.target.value)}
      spellCheck={false}
    />
  )
}
export function readObject(text) {
  const value = JSON.parse(text || '{}')
  if (!value || Array.isArray(value) || typeof value !== 'object')
    throw Error('需要 JSON 对象')
  return value
}
export function PhysicalDisc({ filled = 0 }) {
  return (
    <div className="disc-visual" aria-label={'已装备 ' + filled + ' 个槽位'}>
      <div className="record">
        <div className="grooves" />
        <div className="record-label">
          <div className="record-hole" />
        </div>
      </div>
      <div className="record-scale">
        {Array.from({ length: 6 }, (_, i) => (
          <i key={i} className={i < filled ? 'on' : ''} />
        ))}
      </div>
    </div>
  )
}
export function Original({ id, onPoint }) {
  const [src, setSrc] = useState('')
  useEffect(() => {
    if (!id) return
    let url
    const abort = new AbortController()
    setSrc('')
    fetch('/api/image/' + id, {
      signal: abort.signal,
      headers: accessHeaders(),
    })
      .then((r) => {
        if (!r.ok) throw Error()
        return r.blob()
      })
      .then((b) => {
        url = URL.createObjectURL(b)
        setSrc(url)
      })
      .catch(() => {})
    return () => {
      abort.abort()
      if (url) URL.revokeObjectURL(url)
    }
  }, [id])
  return src ? (
    <img
      className="original"
      src={src}
      alt="原始游戏截图"
      style={onPoint ? { cursor: 'crosshair' } : undefined}
      onClick={
        onPoint
          ? (e) => {
              const box = e.currentTarget.getBoundingClientRect()
              onPoint(
                (e.clientX - box.left) / box.width,
                (e.clientY - box.top) / box.height,
              )
            }
          : undefined
      }
    />
  ) : null
}
