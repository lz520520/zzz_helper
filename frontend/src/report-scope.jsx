import React, { useState } from 'react'
import { num, pct, scanDuration, statText, substatOrder } from './shared'
import { setChoices } from './set-picker'

const slots = [1, 2, 3, 4, 5, 6]
const reasons = {
  missing: '指定实例未找到', slot: '槽位未开放替换', set: '套装不符',
  level: '等级不足', rarity: '稀有度不符', unknown: '属性待校对',
  occupied: '他人已佩戴', team: '本方案队友使用', unverified: '佩戴者待确认',
}
const decisions = { candidate: '参与搜索', pruned: '同槽免算', fixed: '固定沿用', ...reasons }
const selectable = (d) => d.decision === 'candidate' || d.decision === 'pruned'

function SetSummary({ r, four, two }) {
  const { input, pool, baseline } = r
  const types = new Map()
  function entry(name) {
    if (!types.has(name)) types.set(name, {roles: new Set(), ...pool?.bySet?.[name]})
    return types.get(name)
  }
  for (const name of four) entry(name).roles.add('四件候选')
  for (const name of two) entry(name).roles.add('两件候选')
  if (input.matchEquippedSets) {
    for (const [name, count] of Object.entries(baseline.sets || {})) entry(name).roles.add('固定 '+count+' 件')
  }
  for (const name of input.sets || []) entry(name)
  for (const name of Object.keys(pool?.bySet || {})) entry(name)
  const fixed = [...types.values()].some((v) => v.fixed)
  const pairs = [...(r.setComparisons || [])].sort((a,b) => (b.bestScore ?? -Infinity)-(a.bestScore ?? -Infinity))
  const sameStats = pairs.some(row => row.sameStatsScore != null)
  return <div className="set-summary">
    <table><caption>参选套装</caption><thead><tr>
      <th>套装</th><th>用途</th><th>可选</th>{fixed && <th>固定沿用</th>}<th>占用排除</th><th>待确认排除</th>
    </tr></thead><tbody>{[...types].map(([name, v]) => <tr key={name}>
      <th scope="row">{name}</th><td>{[...v.roles].join(' / ') || '自由搭配'}</td><td>{v.candidates ?? '—'}</td>
      {fixed && <td>{v.fixed ?? '—'}</td>}<td>{v.occupied ?? '—'}</td><td>{v.unverified ?? '—'}</td>
    </tr>)}</tbody></table>
    {pairs.length > 0 && <table className="set-scores"><caption>各套装组合的最佳结果</caption>
      <thead><tr><th>四件套</th><th>两件套</th><th>库存最高伤害期望</th><th>相对原装</th>{sameStats && <th>同词条相对原装</th>}</tr></thead>
      <tbody>{pairs.map((v) => <tr key={v.fourPiece+'|'+v.twoPiece} data-best={r.alternative?.sets?.[v.fourPiece]===4 && r.alternative?.sets?.[v.twoPiece]===2}>
        <th scope="row">{v.fourPiece}</th><td>{v.twoPiece}</td><td>{v.bestScore == null ? (v.evaluated ? '未达满暴' : '无可行组合') : num(v.bestScore)}</td>
        <td>{v.bestScore == null ? '—' : pct((v.bestScore/r.baseline.score-1)*100)}</td>
        {sameStats && <td>{v.sameStatsScore == null ? '—' : pct((v.sameStatsScore/r.baseline.score-1)*100)}</td>}
      </tr>)}</tbody></table>}
    {sameStats && <p className="scope-note">同词条比较保留当前六盘的主副词条，只替换套装名称。库存列使用实际可用盘。</p>}
  </div>
}

function SlotCandidates({ pool, stats, baseline, alternative, slot }) {
  const rows = pool.discs.filter((d) => d.slot === slot)
  const order = ['fixed', 'candidate', 'pruned', 'occupied', 'team', 'unverified', 'unknown']
  rows.sort((a, b) => order.indexOf(a.decision) - order.indexOf(b.decision) || a.set.localeCompare(b.set, 'zh-CN'))
  return (
    <div className="scope-list" role="list" aria-label={slot + ' 号位实物明细'}>
      {rows.map((d) => {
        const chosen = alternative?.slots[slot-1] === d.id
        return (
          <div className="scope-piece" key={d.id} role="listitem">
            <div>
              <strong>{d.set}</strong>
              <span>{d.rarity || (d.level > 12 ? 'S' : '')} · Lv.{d.level} · {d.unverified ? '佩戴者待确认' : d.owner || '空闲'}</span>
              <code title={'实物 ID ' + d.id}>{d.id.slice(0, 8)}</code>
            </div>
            <div><b>{statText(d.main, stats)}</b><span>{statText(d.sub, stats, substatOrder(d, stats).keys)}</span></div>
            <div className="scope-piece-state">
              <b data-chosen={chosen}>{chosen ? '推荐选中' : decisions[d.decision]}</b>
              {baseline.slots[slot-1] === d.id && <small>原始配装</small>}
            </div>
          </div>
        )
      })}
      {!rows.length && <p className="hint">此槽位没有通过槽位、套装、等级和稀有度筛选的盘。</p>}
    </div>
  )
}

export function ReportScope({ report: r, stats, recalculate, busy }) {
  const [opened, setOpened] = useState(false)
  const [slot, setSlot] = useState(1)
  const { input, pool, capture } = r
  const allowed = input.slots?.length ? input.slots : slots
  const ids = new Set(input.ids || [])
  const total = pool?.sourceCount ?? (ids.size || null)
  const candidates = pool?.discs.filter(selectable)
  const candidateCount = pool ? candidates.length
    : r.candidates?.reduce((sum, n, i) => sum + (allowed.includes(i+1) ? n : 0), 0)
  const source = capture ? '采集后选取的实例' : ids.size ? '指定库存实例' : '本机库存'
  const fixed = slots.filter((n) => !allowed.includes(n))
  const filters = pool ? Object.entries(reasons).filter(([k]) => pool.filtered[k] > 0) : []
  const four = setChoices(input, 'fourPiece'), two = setChoices(input, 'twoPiece')
  const grouped = !!(input.matchEquippedSets || input.sets?.length || four.length || two.length)
  const required = input.matchEquippedSets
    ? Object.entries(r.baseline.sets || {}).map(([s,n]) => s+' ×'+n).join(' ＋ ')
    : [[four,4],[two,2]].filter(([names]) => names.length).map(([names,n]) => (names.length > 1 ? '（'+names.join(' 或 ')+'）' : names[0])+' ×'+n).join(' ＋ ')
  return (
    <section className="pool-summary" aria-label="候选盘筛选">
      <div className="report-section-title"><h2>候选盘筛选</h2>
        <span>{input.includeOccupied ? '允许借盘' : '保护其他代理人的装备'}</span>
      </div>
      <div className="scope-counts">
        <div><span>{source}</span><b>{total == null ? '—' : num(total)} <small>张</small></b></div>
        <div><span>可替换候选</span><b>{candidateCount == null ? '—' : num(candidateCount)} <small>张</small></b></div>
        <div><span>实际评分</span><b>{num(r.evaluated)} <small>组配装</small></b></div>
      </div>
      <div className="scope-spec">
        <span><small>套装要求</small>{required && !input.matchEquippedSets && !(four.length && two.length) ? '至少 '+required : required || '不限件数'}</span>
        {input.sets?.length > 0 && <span><small>允许套装</small>{input.sets.join('、')}</span>}
        <span><small>盘面</small>{[input.rarity ? input.rarity+' 级' : '全部稀有度',
          input.minLevel === 15 ? '强化 +15' : input.minLevel ? '强化 +'+input.minLevel+' 及以上' : '全部强化等级'].join(' · ')}</span>
        <span><small>可替换</small>{fixed.length ? allowed.join('、')+' 号位' : '全部六个槽位'}</span>
        {fixed.length > 0 && <span><small>固定沿用</small>{fixed.join('、')} 号位</span>}
        <span><small>目标</small>{input.fullCrit ? '每招局内满暴 '+num(r.critCap*100)+'% 后取最高期望' : '最高伤害期望'}</span>
      </div>
      <p className="pool-policy">{input.includeOccupied
        ? '可使用空闲盘、自己或其他代理人已佩戴的盘，以及佩戴者待确认的盘。'
        : '空闲盘和'+input.agent+'自己身上的盘均可入选。跳过其他代理人已佩戴的盘，以及佩戴者待确认的盘。'}</p>
      {pool && !input.includeOccupied && <p className="scope-note">候选中有 {num(candidates.filter((d) => !d.owner).length)} 张空闲盘、{num(candidates.filter((d) => d.owner===input.agent).length)} 张自用盘。
        本次因他人佩戴排除 {num(pool.filtered.occupied || 0)} 张，因佩戴者待确认排除 {num(pool.filtered.unverified || 0)} 张。</p>}
      {!pool && total != null && candidateCount != null && total > candidateCount && <p className="scope-note">指定范围内有 {num(total-candidateCount)} 张未作为可替换候选。</p>}
      {capture && <p className="scope-note">游戏内检查 {num(capture.visited)} 张，打开 {num(capture.opened)} 张详情，跳过 {num(capture.skipped)} 张，确认范围内实物 {num(capture.observed)} 张。</p>}
      {capture?.elapsedMs > 0 && <p className="scope-note">采集耗时 {scanDuration(capture.elapsedMs)}，本次识别 {num(capture.ocrReads)} 张，复用截图识别 {num(capture.cacheHits)} 张。</p>}
      {grouped ? <>
        <SetSummary {...{r, four, two}} />
        {filters.some(([k]) => k !== 'occupied' && k !== 'unverified') && <p className="scope-note">其他筛选排除
          {filters.filter(([k]) => k !== 'occupied' && k !== 'unverified').map(([key, label]) => <span className="filter-reason" key={key}>{label} <b>{num(pool.filtered[key])}</b></span>)}</p>}
        {!pool && <div className="old-pool-note"><p className="scope-note">这份历史报告未保存各套装的可选数量。</p>
          <button disabled={!!busy} onClick={recalculate}>按原条件重算候选数量</button></div>}
      </> : <details className="report-disclosure" onToggle={(e) => setOpened(e.currentTarget.open)}>
        <summary>查看逐槽候选与排除明细</summary>
        {opened && <>
          {pool
            ? <p className="scope-note">{filters.length ? '按首次未通过的条件统计' : '所选范围内的盘全部通过筛选。'}
              {filters.map(([key,label]) => <span className="filter-reason" key={key}>{label} <b>{num(pool.filtered[key])}</b></span>)}</p>
            : <div className="old-pool-note"><p className="scope-note">这份历史记录保留了搜索条件{r.candidates ? '和各槽候选数' : ''}，逐张排除原因未保存。重算会使用当前库存与练度，另存一份报告。</p>
                <button disabled={!!busy} onClick={recalculate}>按原条件重算并查看明细</button></div>}
          {r.candidates && <div className="pool-slots" role="group" aria-label="各槽位候选">
            {slots.map((n) => {
              const label = fixed.includes(n) ? '固定沿用' : r.candidates[n-1]+' 张候选'
              return pool
                ? <button key={n} aria-pressed={slot === n} onClick={() => setSlot(n)}><b>{n} 号位</b><span>{label}</span></button>
                : <div key={n}><b>{n} 号位</b><span>{label}</span></div>
            })}
          </div>}
          {pool && <SlotCandidates {...{pool, stats, slot, baseline:r.baseline, alternative:r.alternative}} />}
          {r.representatives && <p className="scope-note">同套装、同槽位已有等效或确定更优的盘时，搜索只需计算代表盘。1–6 号位实际参与组合的盘数为 {r.representatives.join(' / ')}。</p>}
        </>}
      </details>}
    </section>
  )
}
