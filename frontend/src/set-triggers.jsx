import React, { useEffect, useState } from 'react'
import { api, Field, Panel, moves, pct, triggerSources } from './shared'
import { specialties } from './records'
import { comparisonSummary, SetComparisonTable } from './set-comparison'

export function useSetPreview(input, profileId, revision) {
  const request = JSON.stringify(input)
  const scope = JSON.stringify([profileId, input.agent, input.scenario])
  const [last, setLast] = useState(null)
  const [attempt, setAttempt] = useState(0)
  useEffect(() => {
    if (!input.agent) return
    const controller = new AbortController()
    const timer = setTimeout(async () => {
      try {
        const data = await api('set_preview', JSON.parse(request), controller.signal)
        if (!controller.signal.aborted) setLast({scope, request, revision, attempt, data})
      } catch (err) {
        if (!controller.signal.aborted) setLast(prev => ({
          scope, request, revision, attempt, error: err.message,
          data: prev?.scope === scope ? prev.data : null,
        }))
      }
    }, 140)
    return () => { clearTimeout(timer); controller.abort() }
  }, [input.agent, request, scope, revision, attempt])
  const current = last?.scope === scope ? last : null
  const settled = current?.request === request && current.revision === revision && current.attempt === attempt
  return {data: current?.data, pending: !settled, error: settled ? current.error : null, retry: () => setAttempt(n => n + 1)}
}

export function EquipmentTriggerField({ agent, scene, rule, engine = false, override, change, act, busy, notify }) {
  const [reason, setReason] = useState('')
  const [draft, setDraft] = useState(null)
  const kind = engine ? '音擎' : '套装'
  const source = override != null && rule.source !== 'ineligible' ? 'input' : rule.source
  const scale = !rule.discrete && rule.max === 1 ? 100 : 1
  const unit = scale === 100 ? '%' : '层'
  const amount = override ?? (rule.source === 'unknown' ? null : rule.value)
  const display = amount == null ? '' : String(Number((amount * scale).toFixed(4)))
  const key = {agent, scenario: scene, [engine ? 'engine' : 'set']: rule.name}
  const op = engine ? 'engine_trigger_' : 'set_trigger_'
  const quantity = scale === 100 ? '受益覆盖率' : rule.discrete ? '已触发层数' : '有效平均层数'
  const title = engine ? rule.name.replace('/',' · ')+' · '+quantity : quantity
  if (source === 'ineligible') return <p className="hint">{rule.label} · {rule.specialty ? '需要'+(specialties[rule.specialty] || rule.specialty)+'特性' : rule.reason}</p>
  function edit(raw) {
    setDraft(raw)
    if (raw === '') return change(undefined)
    const value = Number(raw) / scale
    if (value >= 0 && value <= rule.max && (!rule.discrete || Number.isInteger(value))) change(value)
  }
  return <div className="trigger-field">
    <Field title={title}><div className="unit">
      <input type="number" min="0" max={rule.max * scale} step={rule.discrete ? 1 : 'any'} aria-label={rule.name+'触发值'}
        value={draft ?? display} placeholder="尚未估算" onChange={e => edit(e.target.value)} onBlur={() => setDraft(null)} />
      <span>{unit}</span>
    </div></Field>
    <small>{rule.label}{rule.specialty && ' · '+(specialties[rule.specialty] || rule.specialty)}</small>
    <small className="trigger-basis"><b>{source === 'generic' ? kind+'通用估算' : triggerSources[source]}</b>
      {source !== 'input' && rule.reason && ' · '+rule.reason}</small>
    {override != null && <>
      <input aria-label={rule.name+'触发估算依据'} placeholder="保存到此场景时填写依据" value={reason} onChange={e => setReason(e.target.value)} />
      <div className="actions">
        <button type="button" disabled={!!busy || !reason.trim()} onClick={() => act('保存'+kind+'触发估算', async () => {
          await api(op+'save', {...key, value: override, reason})
          change(undefined); setReason(''); notify('已保存到'+agent+' · '+scene)
        })}>保存到此场景</button>
        <button type="button" className="link" onClick={() => change(undefined)}>撤销本次修改</button>
      </div>
    </>}
    {override == null && source === 'user' && <button className="link" type="button" disabled={!!busy} onClick={() => act('撤销人工触发估算', async () => {
      await api(op+'reset', key)
      notify('已撤销该场景的人工估算')
    })}>撤销人工估算</button>}
  </div>
}

export function SetComparisonPanel({ preview, onCompare, overrides, change, ...editor }) {
  const {data, pending, error, retry} = preview
  if (!editor.agent) return null
  const status = error ? (data ? '更新失败，显示上次结果' : '预览失败') : pending ? '正在更新' : ''
  return <Panel collapsible title="套装属性对比" side={<small className="set-preview-summary">
    {data?.comparison && <span>{comparisonSummary(data.comparison)}</span>}
    {status && <span role="status">{status}</span>}
  </small>}>
    <section className="set-estimates" aria-label="套装收益预览" aria-busy={pending}>
      {error && <p role="alert">{error} <button type="button" className="link" onClick={retry}>重试预览</button></p>}
      {data?.comparison && <SetComparisonTable data={data} scene={editor.scene} onCompare={onCompare} />}
      {!!data?.sets.length && <details className="single-set-details">
        <summary>单套独立收益与触发设置</summary>
        <p className="hint">以下收益以关闭佩戴者全部套装效果为基准。四件合计包含同套两件效果。</p>
        <div className="set-estimate-grid">{data.sets.map(row =>
          <article className="set-estimate" key={row.name} aria-label={row.name+'收益'}>
            <h4>{row.name}</h4>
            <dl>{[[2,'两件收益',row.twoGain],[4,'四件合计',row.fourGain]].filter(([n]) => n <= row.pieces).map(([n,label,value]) =>
              <div key={n}><dt>{label}</dt><dd>{value == null ? '待估算' : pct(value)}</dd></div>
            )}</dl>
            {row.note && <small>{row.note}</small>}
            {row.buffSpecialty && <small>四件套队伍加成要求佩戴者为{specialties[row.buffSpecialty] || row.buffSpecialty}。</small>}
            {row.mechanicNote && <small>{row.mechanicNote}</small>}
            {row.daze?.map(d => <small key={d.moves.join('-')}>{d.moves.map(m=>moves[m] || m).join('、')}对主要目标造成的失衡值 +{Number((d.bonus*100).toFixed(2))}%</small>)}
            {[row.trigger, ...(row.additionalTriggers || [])].filter(Boolean).map(rule =>
              <EquipmentTriggerField key={rule.name} {...editor} rule={rule} override={overrides[rule.name]} change={value => change(rule.name, value)} />)}
            {row.triggerGain != null && <p className="trigger-gain">与同套四件未触发时相比 <strong>{pct(row.triggerGain)}</strong></p>}
            {row.description && <details><summary>套装说明</summary>
              {row.description.two && <p>两件套　{row.description.two}</p>}
              {row.pieces === 4 && row.description.four && <p>四件套　{row.description.four}</p>}
            </details>}
            {row.source?.includes('https://baike.mihoyo.com/zzz/wiki/content/') && <small><a href={row.source.slice(row.source.indexOf('https://baike.mihoyo.com/zzz/wiki/content/'))} target="_blank" rel="noreferrer">绳网情报站 · 套装机制</a></small>}
          </article>)}</div>
      </details>}
      {!data && pending && !error && <p className="hint">正在计算套装收益…</p>}
      {!!data?.warnings?.length && <details><summary>本次计算的假设与缺失项</summary>{data.warnings.map(w => <p key={w}>{w}</p>)}</details>}
    </section>
  </Panel>
}
