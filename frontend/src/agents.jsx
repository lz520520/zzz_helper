import React, { useEffect, useMemo, useState } from 'react'
import { SearchField } from './search-field'
import { Panel, Select, moves, sources, weightsFor, num } from './shared'
import { AgentOverview, PotentialBadge, useAgentOverview } from './agent-overview'
import {
  Artwork,
  Rank,
  DiscCard,
  EffectiveAffixes,
  shortName,
  elements,
  specialties,
  tint,
} from './records'
import { AgentEditor } from './inventory'
import { agentEngine, EngineCard } from './engine-card'
import { WeightEditor } from './analysis'

const skillNames = {
  basic_attack: '普通攻击',
  dodge: '闪避',
  assist: '支援技',
  special_attack: '特殊技',
  chain_attack: '连携与终结',
  core_skill: '核心技',
}
const skillOrder = Object.keys(skillNames)
function SkillLine({ text }) {
  return text.split(/(〔[^〕]+〕|\[[^\]]+\])/).map((t, i) =>
    t.startsWith('〔') ? <kbd key={i}>{t.slice(1, -1)}</kbd>
      : t.startsWith('[') ? <strong key={i}>{t.slice(1, -1)}</strong> : t,
  )
}
function SkillText({ text }) {
  return (text || '')
    .split(/\n+/)
    .filter(Boolean)
    .map((p, i) => <p key={i}><SkillLine text={p} /></p>)
}
function Skills({ a, ws, act, busy, notify }) {
  const skills = [...(a.skills || [])].sort(
    (x, y) => skillOrder.indexOf(x.kind) - skillOrder.indexOf(y.kind),
  )
  const [selected, select] = useState(''),
    [scenario, setScenario] = useState('默认'),
    [editing, setEditing] = useState(false)
  const skill = skills.find((s) => s.kind === selected) || skills[0]
  const profiles = ws.weights.filter((w) => w.agent === a.name)
  const saved = weightsFor(profiles, a.name, scenario)
  return (
    <div className="skill-layout">
      <Panel
        title="招式说明"
        side={
          <a
            className="wiki-link"
            href="https://baike.mihoyo.com/zzz/wiki/"
            target="_blank"
            rel="noreferrer"
          >
            绳网情报站 ↗
          </a>
        }
      >
        {skill ? (
          <>
            <div className="skill-tabs" aria-label="技能分类">
              {skills.map((s) => (
                <button
                  key={s.kind}
                  aria-pressed={skill.kind === s.kind}
                  onClick={() => select(s.kind)}
                >
                  <b>{skillNames[s.kind] || '其他技能'}</b>
                  <small>Lv.{s.level}</small>
                </button>
              ))}
            </div>
            <div className="moves-list" key={skill.kind}>
              {skill.items?.map((it, i) => (
                <details key={i} open={i === 0}>
                  <summary>{it.title || skillNames[skill.kind]}</summary>
                  <SkillText text={it.text} />
                </details>
              ))}
            </div>
          </>
        ) : (
          <p className="empty">同步战绩后可查看已解锁的技能。</p>
        )}
      </Panel>
      <div>
        <Panel
          title="循环参考"
          side={<small>{sources[saved?.source || 'default']}</small>}
        >
          <SearchField label="战斗场景" options={[...new Set(['默认', ...profiles.map((w) => w.reference || w.scenario).filter(Boolean)])]}
            value={scenario} onChange={setScenario} />
          {saved ? (
            <>
              <div className="share-bars">
                {Object.entries(saved.shares || {})
                  .filter(([, n]) => n > 0)
                  .sort((a, b) => b[1] - a[1])
                  .map(([k, n]) => (
                    <div key={k}>
                      <span>{moves[k]}</span>
                      <i>
                        <b style={{ width: n * 100 + '%' }} />
                      </i>
                      <strong>{num(n * 100)}%</strong>
                    </div>
                  ))}
              </div>
              <p className="rationale">{saved.reason}</p>
            </>
          ) : (
            <p className="hint">
              此场景还没有保存招式占比。可按常用循环填写，也可由 Agent 通过 MCP
              估算并保存。
            </p>
          )}
          <button onClick={() => setEditing(!editing)}>
            {editing ? '收起编辑' : saved ? '调整招式占比' : '设置招式占比'}
          </button>
        </Panel>
        {editing && (
          <WeightEditor
            {...{ ws, agent: a.name, scenario, act, busy, notify }}
          />
        )}
      </div>
    </div>
  )
}

function PotentialEffect({ skill, expanded }) {
  const items = skill.items || []
  const title = skill.summary || items[0]?.title || '强化说明'
  const heading = <><span className="potential-kind">{skillNames[skill.kind] || '技能'}</span>
    <SkillLine text={title} /></>
  if (!items.length) return <p className="potential-skill">{heading}</p>
  return <details className="potential-skill" open={expanded}>
    <summary>{heading}</summary>
    {items.map((item, i) => <div key={i} className="potential-item">
      {item.title && (items.length > 1 || !title.includes(item.title)) && <h3>{item.title}</h3>}
      <SkillText text={item.text} />
    </div>)}
  </details>
}

function PotentialPanel({ agent }) {
  const [preview, setPreview] = useState('')
  const current = agent.potential
  const stages = agent.potentialStages || []
  if (current == null && !stages.length && !agent.potentialMax) return null

  const level = preview === '' ? current : Number(preview)
  const stage = stages.find(s => s.level === level)
  let skills = (stage?.skills || []).filter(s => s.summary || s.items?.length)
  if (!skills.length && level > 0 && level === current) {
    // The equipped skill sheet also carries the passive text at the observed level.
    skills = (agent.skills || []).map(s => ({
      kind: s.kind, items: (s.items || []).filter(it => /^潜能觉醒[：:]/.test(it.title)),
    })).filter(s => s.items.length)
  }
  const state = n => current == null ? '激活状态未记录'
    : n === current ? '当前档位' : n < current ? '已解锁' : '未解锁'

  return <Panel title="潜能觉醒" className="agent-potential" side={<small>米游社战绩</small>}>
    {(stage || stages.length > 0) && <div className="potential-stage-head">
      {stage && <strong>{stage.name || `第 ${level} 阶`} <small>{state(level)}</small></strong>}
      {stages.some(s => s.level !== current) && <label>查看档位
        <select value={preview} onChange={e => setPreview(e.target.value)}>
          <option value="">当前战绩{current > 0 ? ` · ${current} 阶` : ''}</option>
          {stages.filter(s => s.level !== current).map(s =>
            <option key={s.level} value={s.level}>第 {s.level} 阶 · {state(s.level)}</option>
          )}
        </select>
      </label>}
    </div>}
    {skills.length ? skills.map((skill, i) =>
      <PotentialEffect key={level + '-' + skill.kind + i} skill={skill} expanded={i === 0} />
    ) : <p className="hint">{level === 0 ? '当前战绩尚未觉醒。'
      : level == null ? '战绩尚未记录潜能档位。'
      : '当前缓存缺少这一档的强化说明。可在米游社账号页刷新战绩。'}</p>}
  </Panel>
}

function AgentDetail({ a, ws, go, act, busy, notify, edit }) {
  const [tab, setTab] = useState('gear')
  const overview = useAgentOverview(a, ws.rules)
  const detail = overview.record.data || a
  const equipped = ws.discs.filter(d => d.owner === a.name)
  const counts = Object.entries(
    equipped.reduce((m, d) => ({ ...m, [d.set]: (m[d.set] || 0) + 1 }), {}),
  ).sort((a, b) => b[1] - a[1])
  return (
    <div className="detail-view" style={tint(a)}>
      <div className="detail-tools">
        <button className="quiet" onClick={() => go('agents')}>
          ← 返回代理人
        </button>
        <div className="actions">
          <button onClick={() => go('models', a.name)}>查看建模状态</button>
          <button onClick={() => edit(detail)}>编辑配置</button>
          <button className="primary" onClick={() => go('analysis')}>
            配装分析 ↗
          </button>
        </div>
      </div>
      <AgentOverview agent={a} overview={overview} stats={ws.stats} nameHeading="h1" />
      {overview.record.data && <PotentialPanel agent={detail} />}
      <EngineCard engine={agentEngine(detail)} rules={ws.engineRules} />
      <div className="detail-tabs">
        <button aria-pressed={tab === 'gear'} onClick={() => setTab('gear')}>
          装备详情
        </button>
        <button
          aria-pressed={tab === 'skills'}
          onClick={() => setTab('skills')}
        >
          技能与循环
        </button>
      </div>
      {tab === 'gear' ? (
        <>
          <div className="loadout-line">
            <div className="sets">
              <small>驱动盘套装</small>
              <div>
                {counts.length
                  ? counts.map(([name, n]) => (
                      <b key={name}>
                        {name} <em>×{n}</em>
                      </b>
                    ))
                  : '未装备驱动盘'}
              </div>
            </div>
            <EffectiveAffixes plan={a.effectivePlan} hits={a.effectiveHits} />
          </div>
          <div className="section-heading">
            <h2>已装备驱动盘</h2>
            <small>{equipped.length} / 6 槽</small>
          </div>
          <div className="gear-grid">
            {[1, 2, 3, 4, 5, 6].map((slot) => (
              <DiscCard
                key={slot}
                slot={slot}
                disc={equipped.find((d) => d.slot === slot)}
                stats={ws.stats}
                plan={a.effectivePlan}
              />
            ))}
          </div>
          {counts.some(([name]) => ws.setDescriptions?.[name]) && (
            <details className="set-info">
              <summary>查看套装效果</summary>
              {counts.map(([name, n]) => {
                const d = ws.setDescriptions?.[name]
                return (
                  d && (
                    <div key={name}>
                      <h3>{name}</h3>
                      <p>
                        <b>2 件{n >= 2 ? ' · 已激活' : ''}</b> {d.two}
                      </p>
                      <p>
                        <b>4 件{n >= 4 ? ' · 已激活' : ''}</b> {d.four}
                      </p>
                    </div>
                  )
                )
              })}
            </details>
          )}
        </>
      ) : (
        <Skills {...{ a: detail, ws, act, busy, notify }} />
      )}
    </div>
  )
}

export function Agents(props) {
  const { ws, go, item, setAgent, act, busy, notify } = props
  const [edit, setEdit] = useState(null),
    [q, setQ] = useState(''),
    [element, setElement] = useState(''),
    [rank, setRank] = useState(''),
    [spec, setSpec] = useState('')
  const all = useMemo(
    () =>
      [...ws.agents].sort(
        (a, b) =>
          (b.level || 0) - (a.level || 0) ||
          (b.rarity || '').localeCompare(a.rarity || '') ||
          (b.gameId || 0) - (a.gameId || 0) ||
          a.name.localeCompare(b.name, 'zh-CN'),
      ),
    [ws.agents],
  )
  const featured = all.find((a) => a.banner) || all[0]
  const list = all.filter(
    (a) =>
      (!element || a.element === element) &&
      (!rank || a.rarity === rank) &&
      (!spec || a.specialty === spec) &&
      [a.name, a.shortName, a.faction].some((s) => s?.includes(q.trim())),
  )
  const selected = item && ws.agents.find((a) => a.name === item)
  const open = (a) => {
    setAgent(a.name)
    go('agents', a.name)
    setEdit(null)
  }
  useEffect(() => {
    if (selected) setAgent(selected.name)
  }, [selected?.name])
  const counts = useMemo(() => {
    const m = {}
    for (const d of ws.discs) if (d.owner) m[d.owner] = (m[d.owner] || 0) + 1
    return m
  }, [ws.discs])
  return (
    <>
      {edit && (
        <Panel
          title={edit.name ? '编辑代理人' : '添加代理人'}
          side={<button onClick={() => setEdit(null)}>关闭</button>}
        >
          <AgentEditor
            key={edit.name || 'new'}
            initial={edit}
            {...{ ws, act, busy }}
            onDone={(name) => {
              setEdit(null)
              setAgent(name)
              go('agents', name)
              notify('代理人已保存')
            }}
          />
        </Panel>
      )}
      {selected ? (
        <AgentDetail
          key={selected.name}
          a={selected}
          {...props}
          edit={(d) => {
            setEdit(d)
            window.scrollTo(0, 0)
          }}
        />
      ) : (
        <>
          <section className="collection-hero" style={tint(featured)}>
            <div className="collection-copy">
              <h1>代理人档案</h1>
              <p>
                <span>
                  已收录 <b>{all.length}</b> 位代理人
                </span>
                <i />
                <span>
                  <b>{ws.discs.filter((d) => d.owner).length}</b> 张已装备驱动盘
                </span>
              </p>
              <button
                onClick={() => {
                  setEdit({})
                  window.scrollTo(0, 0)
                }}
              >
                ＋ 手动添加
              </button>
            </div>
            {featured && (
              <button
                className="feature-art"
                onClick={() => open(featured)}
                aria-label={'查看' + shortName(featured) + '档案'}
              >
                <Artwork
                  src={featured.banner || featured.portrait}
                  className="feature-img"
                  eager
                />
                <span>{shortName(featured)} ↗</span>
              </button>
            )}
          </section>
          <div className="roster-account-link">
            <span>
              {ws.account.lastSync?.updated
                ? '上次同步 ' +
                  new Date(ws.account.lastSync.updated).toLocaleString()
                : '米游社账号可导入代理人与装备'}
            </span>
            <button className="quiet" onClick={() => go('accounts')}>
              账号与同步 ↗
            </button>
          </div>
          <div className="collection-bar">
            <div className="section-heading">
              <h2>我的代理人</h2>
              <small>{list.length} 位</small>
            </div>
            <div className="filters">
              <input
                type="search"
                aria-label="搜索代理人"
                placeholder="搜索名字或阵营"
                value={q}
                onChange={(e) => setQ(e.target.value)}
              />
              <Select
                aria-label="筛选属性"
                blank="全部属性"
                items={Object.entries(elements)}
                value={element}
                onChange={(e) => setElement(e.target.value)}
              />
              <Select
                aria-label="筛选特性"
                blank="全部特性"
                items={Object.entries(specialties)}
                value={spec}
                onChange={(e) => setSpec(e.target.value)}
              />
              <Select
                aria-label="筛选稀有度"
                blank="全部评级"
                items={['S', 'A']}
                value={rank}
                onChange={(e) => setRank(e.target.value)}
              />
            </div>
          </div>
          <div className="roster-grid">
            {list.map((a, i) => (
              <button
                className="agent-card"
                key={a.name}
                style={tint(a)}
                onClick={() => open(a)}
                aria-label={'查看' + shortName(a) + '档案'}
              >
                <div className="card-image">
                  <Artwork
                    src={a.portrait || a.banner}
                    eager={i < 12}
                    alt={shortName(a)}
                    fallback={
                      <span className="cover-letter">
                        {shortName(a)
                          .replace(/[「」]/g, '')
                          .slice(0, 1)}
                      </span>
                    }
                  />
                  <Rank value={a.rarity} />
                  <PotentialBadge agent={a} compact />
                  <span className="card-level">Lv.{a.level || '—'}</span>
                </div>
                <div className="card-copy">
                  <b>{shortName(a)}</b>
                  {a.engine && <small className="card-engine" title={a.engine+' · '+a.engineRank+' 阶'}>音擎 · {a.engine}</small>}
                  <span>
                    {elements[a.element] && <i />}
                    {[elements[a.element], specialties[a.specialty]]
                      .filter(Boolean)
                      .join(' · ')}
                  </span>
                  <small>
                    影画 {a.rank} <i /> 盘 {counts[a.name] || 0}/6
                  </small>
                </div>
              </button>
            ))}
          </div>
          {!list.length && (
            <p className="empty">
              {all.length
                ? '没有符合筛选条件的代理人。'
                : '从米游社同步，或手动添加第一位代理人。'}
            </p>
          )}
        </>
      )}
    </>
  )
}
