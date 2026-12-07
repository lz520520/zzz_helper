import React, { useEffect, useState } from 'react'
import { artworkPath, fetchArtworkURL } from './artwork'
import { num, substatOrder } from './shared'

export const elements = {
  fire: '火',
  ice: '冰',
  physical: '物理',
  electric: '电',
  ether: '以太',
  wind: '风',
  lumiflux: '流明',
}
export const specialties = {
  attack: '强攻',
  stun: '击破',
  anomaly: '异常',
  support: '支援',
  defense: '防护',
  rupture: '命破',
  armorer: '锋御',
}
export const elementColors = {
  fire: '#ff8455',
  ice: '#75d5e9',
  physical: '#ffc95b',
  electric: '#79b4ff',
  ether: '#cd9cf8',
  wind: '#80dbbe',
  lumiflux: '#f2b1db',
}
export const shortName = (a) => a?.shortName || a?.name || ''
export const tint = (a) => ({
  '--tint': elementColors[a?.element] || '#d6b480',
})

// Assets use the same token as the other local APIs when the host requires one.
export function Artwork({
  src,
  alt = '',
  className = '',
  eager = false,
  fallback = null,
}) {
  const [blob, setBlob] = useState(null),
    [failed, setFailed] = useState('')
  const token = sessionStorage.getItem('zzz-token')
  const profile = sessionStorage.getItem('zzz-profile')
  const local = artworkPath(src)
  useEffect(() => {
    if (!local || !token) return
    const ctl = new AbortController()
    let url
    fetchArtworkURL(local, token, profile, ctl.signal)
      .then((source) => {
        if (ctl.signal.aborted) {
          URL.revokeObjectURL(source)
          return
        }
        url = source
        setBlob({ src: local, url })
      })
      .catch(() => {
        if (!ctl.signal.aborted) setFailed(local)
      })
    return () => {
      ctl.abort()
      if (url) URL.revokeObjectURL(url)
    }
  }, [local, token, profile])
  const url = token ? (blob?.src === local ? blob.url : '') : local
  return url && failed !== local ? (
    <img
      src={url}
      className={className}
      alt={alt}
      loading={eager ? 'eager' : 'lazy'}
      decoding="async"
      onError={() => setFailed(local)}
    />
  ) : (
    fallback
  )
}

export function Rank({ value }) {
  return value ? (
    <span className={'rank rank-' + value} aria-label={value + '级'}>
      {value}
    </span>
  ) : null
}

export function EffectiveAffixes({ plan, hits, historical = false }) {
  if (!hits) {
    const note = plan?.specialOnly ? '此方案仅评价特殊属性' :
      historical ? '本报告暂无米游社词条评价' : '暂无已同步的有效副词条方案'
    return <p className="affix-note">{note}</p>
  }
  return <div className="affix-summary" aria-label="米游社有效副词条">
    <span>有效副词条{hits.incomplete ? '至少命中' : '命中'} <strong>{hits.hits}</strong> 次</span>
    {plan?.properties?.map(name => <small key={name}>{name}</small>)}
    {hits.incomplete && <small>部分词条或强化次数待确认</small>}
  </div>
}

export function DiscAttributes({ disc, stats, headings = false, plan }) {
  const defs = Object.fromEntries(stats.map((d) => [d.key, d]))
  const order = substatOrder(disc, stats)
  const orderLabel = order.source === 'game' ? '游戏内顺序' :
    order.source === 'roster' ? '米游社顺序 · 游戏内待核对' : '游戏内顺序未记录'
  const value = (k, v) => (defs[k]?.percent ? num(v * 100) + '%' : num(v))
  function row([k, v], main) {
    const upgrade = !main && disc.subUpgrades?.[k]
    const effective = !main && !plan?.specialOnly && plan?.substats?.[k] === true
    return (
      <div className={main ? 'gear-main' : 'gear-sub'} data-effective={effective || undefined}
        data-stat={k} key={k} title={effective ? '米游社方案有效副词条' : undefined}>
        <span>
          {effective && <span className="sr-only">有效副词条 </span>}
          {defs[k]?.label || k}{' '}
          {upgrade?.count > 0 && (
            <em title={upgrade.estimated ? '按 S 级词条数值折算的强化次数' : '记录的强化次数'}>+{upgrade.count}</em>
          )}
        </span>
        <strong>{value(k, v)}</strong>
      </div>
    )
  }
  return (
    <>
      {headings && <h3>主属性</h3>}
      {Object.entries(disc.main || {}).map((x) => row(x, true))}
      {headings && <h3 className="sub-heading">副属性{order.keys.length > 1 && <small>{orderLabel}</small>}</h3>}
      <div className="sub-list" aria-label={orderLabel}>
        {order.keys.map(k => row([k, disc.sub[k]], false))}
        {!Object.keys(disc.sub || {}).length && <small>暂无副词条</small>}
      </div>
    </>
  )
}

export function DiscCard({ disc, slot, stats, owner = false, status, plan, children }) {
  if (!disc)
    return (
      <article className="gear-card empty-slot">
        <small>{slot} 号位</small>
        <span className="disc-placeholder" />
        <b>未装备</b>
      </article>
    )
  return (
    <article className="gear-card" data-change={status}>
      <div className="gear-heading">
        <div>
          <small>
            {disc.slot} 号位 <i /> Lv.{disc.level}
            {status && <em className="gear-change">{status}</em>}
          </small>
          <h3>{disc.set}</h3>
        </div>
        <div className="disc-thumb">
          <Artwork
            src={disc.icon}
            alt=""
            fallback={<span className="disc-placeholder" />}
          />
          <Rank value={disc.rarity} />
        </div>
      </div>
      <DiscAttributes disc={disc} stats={stats} plan={plan} />
      {disc.unknown?.length > 0 && (
        <small className="record-warning">{disc.unknown.join(' · ')}</small>
      )}
      {owner && (
        <footer>
          <span>
            {disc.unverified ? '佩戴者待确认' : disc.owner || '未装备'}
          </span>
          {children}
        </footer>
      )}
    </article>
  )
}

export function StatValue({ value, stat, defs }) {
  const def = defs.find((x) => x.key === stat)
  const percent = stat === 'sharp_crit_damage' || def?.percent && !['energy_regen', 'impact'].includes(stat)
  if (value == null) return <>—</>
  return (
    <>
      {percent
        ? num(value * 100) + '%'
        : stat === 'energy_regen'
          ? num(value)
          : num(Math.round(value))}
    </>
  )
}
export const panelFields = {
  hp: '生命值',
  attack: '攻击力',
  defense: '防御力',
  impact: '冲击力',
  critical_rate: '暴击率',
  critical_damage: '暴击伤害',
  sharp_crit_damage: '锐暴伤害',
  anomaly_mastery: '异常掌控',
  anomaly_proficiency: '异常精通',
  penetration_radio: '穿透率',
  energy_regen: '能量自动回复',
  penetration: '穿透值',
  ice_damage_bonus: '冰属性伤害加成',
  fire_damage_bonus: '火属性伤害加成',
  electric_damage_bonus: '电属性伤害加成',
  wind_damage_bonus: '风属性伤害加成',
  lumiflux_damage_bonus: '流明属性伤害加成',
  physical_damage_bonus: '物理属性伤害加成',
  ether_damage_bonus: '以太伤害加成',
  sheer_force: '贯穿力',
}
export const basisLabels = {
  record: '战绩反推',
  manual: '手动基础属性',
  catalog: '角色目录',
  missing: '待补基础属性',
}

export function BasisNote({ basis }) {
  if (!basis) return null
  const desc = {
    record:
      '从同步面板扣除 ' +
      basis.removed +
      ' 张盘的词条和已建模的局外套装加成，保留音擎和常驻角色属性。',
    manual:
      '使用手动填写的角色基础属性，再计入目录中配置的音擎、核心被动和影画。',
    catalog: '使用角色与音擎目录中的局外属性。',
    missing: '同步米游社战绩，或在编辑配置中填写角色基础属性。',
  }
  const measured = basis.source === 'record' && !basis.removed
  return (
    <div className="basis-note">
      <b>{measured ? '零盘实测' : basisLabels[basis.source]}</b>
      <span>
        {measured
          ? '该次同步时六个槽位均为空，直接使用战绩面板。'
          : desc[basis.source]}
        {basis.source === 'record' &&
          !measured &&
          ' 战绩有显示取整，反推值为近似值。'}
      </span>
      {basis.warnings?.map((w) => (
        <small className="record-warning" key={w}>
          {w}
        </small>
      ))}
    </div>
  )
}
