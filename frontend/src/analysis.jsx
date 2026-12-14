import { Artwork, DiscAttributes, EffectiveAffixes } from './records'
import { AgentOverview, useAgentOverview } from './agent-overview'
import React, { useEffect, useMemo, useRef, useState } from 'react'
import { ReportView } from './report'
import { AgentPicker, TeamConfig, useTeamPreview } from './team-config'
import { searchBusyLabel, SearchProgress, useDiscCalculation } from './search-progress'
import { ExtraStats } from './phase-stats'
import { Training } from './training'
import './analysis.css'
import { SetFilterSummary, SetPicker, setChoices } from './set-picker'
import { EquipmentTriggerField, SetComparisonPanel, useSetPreview } from './set-triggers'
import { MainStatComparisonPanel } from './main-stat-comparison'
import { RuleEditor } from './rules'
import {
  api,
  Field,
  Select,
  Panel,
  PhysicalDisc,
  num,
  scanDuration,
  discName,
  statText,
  moves,
  sources,
  weightsFor,
} from './shared'

export function WeightEditor({ ws, agent, scenario, act, busy, notify, collapsible = false,
  current = weightsFor(ws.weights, agent, scenario), apply, children }) {
  return (
    <Panel title="招式伤害占比" collapsible={collapsible} side={<small>{[current?.forReference || current?.reference, sources[current?.source || 'default']].filter(Boolean).join(' · ')}</small>}>
      {children}
      <WeightForm key={JSON.stringify([agent, scenario.trim(), current])}
        {...{ ws, agent, scenario, act, busy, notify, current, apply }} />
    </Panel>
  )
}

function WeightForm({ ws, agent, scenario, act, busy, notify, current, apply }) {
  const variants = ws.moveVariants?.[agent] || []
  const availableMoves = [...ws.moves, ...variants]
  const [shares, setShares] = useState(() => {
    const initial = current?.shares || { other: 1 }
    return Object.fromEntries(availableMoves.map(move => [move, Number(((initial[move] || 0) * 100).toFixed(4))]))
  })
  const [reason, setReason] = useState(current?.source === 'user' ? current.reason : '')
  const reference = current?.forReference || current?.reference || current?.matchedReference
  const [onlyThisHand, setOnlyThisHand] = useState(current?.source === 'user' ? !!current.forReference : !!reference)
  const total = Object.values(shares).reduce((a, b) => a + Number(b), 0)
  const fractions = () => Object.fromEntries(Object.entries(shares).map(([k, v]) => [k, Number(v) / 100]))
  return (
    <>
      <p className="hint">
        {current?.reason || '此场景尚未估算。填写各类招式的基础伤害占比后，限定招式的套装增伤将按此加权。'}
        {current?.updated && ' · ' + new Date(current.updated).toLocaleString()}
      </p>
      <div className="share-grid">
        {availableMoves.map((k) => (
          <Field key={k} title={k === 'basic' && variants.length ? '其余普通攻击' : moves[k]}>
            <div className="unit">
              <input
                type="number"
                min="0"
                max="100"
                step="0.01"
                value={shares[k] ?? 0}
                onChange={(e) => setShares({ ...shares, [k]: e.target.value })}
              />
              <span>%</span>
            </div>
          </Field>
        ))}
      </div>
      <Field title="人工设置依据">
        <input
          value={reason}
          onChange={(e) => setReason(e.target.value)}
          placeholder="例如：冰队常用循环，普攻约占六成"
        />
      </Field>
      {reference && <label className="check"><input type="checkbox" checked={onlyThisHand} onChange={e=>setOnlyThisHand(e.target.checked)} />
        仅在「{reference}」手法下使用此人工占比</label>}
      <div className="actions">
        <span className={Math.abs(total - 100) > 0.0001 ? 'negative' : 'muted'}>
          合计 {num(total)}%
        </span>
        {apply && <button type="button" disabled={!agent || busy || Math.abs(total - 100) > 0.0001}
          onClick={() => apply(fractions())}>仅用于本次计算</button>}
        <button
          disabled={!agent || busy || !reason.trim() || Math.abs(total - 100) > 0.0001}
          onClick={() =>
            act('保存占比', async () => {
              await api('weights_save', {
                agent,
                scenario,
                ...(onlyThisHand && reference && {forReference:reference}),
                reason,
                shares: fractions(),
              })
              notify('已保存人工占比')
            })
          }
        >
          保存人工占比
        </button>
        {current?.source === 'user' && <button disabled={!!busy} onClick={() =>
          act('撤销人工占比', async () => {
            await api('weights_reset', { agent, scenario, ...(current.forReference && {forReference:current.forReference}) })
            notify('已撤销当前场景的人工占比')
          })}
        >撤销人工占比</button>}
      </div>
    </>
  )
}

function CurrentDiscs({ equipped, ws, agent }) {
  return (
    <Panel collapsible defaultOpen className="loadout-overview" title="已装备驱动盘" side={<small>{equipped.length} / 6 槽</small>}>
      <EffectiveAffixes plan={agent.effectivePlan} hits={agent.effectiveHits} />
      <div className="slots">
        {[1, 2, 3, 4, 5, 6].map((slot) => {
          const d = equipped.find((x) => x.slot === slot)
          return (
            <div key={slot} className={d ? 'filled' : ''}>
              <small>槽位 {String(slot).padStart(2, '0')}</small>
              {d && <Artwork className="build-slot-icon" src={d.icon || ws.discs.find((x) => x.set === d.set && x.icon)?.icon} />}
              <b>{d?.set || '未装备'}</b>
              {d && (
                <details>
                  <summary>{statText(d.main, ws.stats)}</summary>
                  <DiscAttributes disc={d} stats={ws.stats} plan={agent.effectivePlan} />
                </details>
              )}
            </div>
          )
        })}
      </div>
    </Panel>
  )
}

function analysisForm(i = {minLevel: 15}) {
  const team = Array.from({length: 2}, () => ({name: '', mode: 'imported'}))
  for (const [index, {position, ...member}] of (i.team || []).entries()) {
    team[(position || index + 1) - 1] = member
  }
  return {
    training: i.training || {}, coreActive: i.coreActive ?? null,
    role: {combatWindows: i.combatWindows || {}, combatStacks: i.combatStacks || {}},
    candidate: i.candidate || '', include: !!i.includeOccupied,
    scenario: i.scenario || '默认', referenceRotation: i.referenceRotation || '',
    rotationEnergy: i.rotationEnergy ?? '', moveShares: i.moveShares || null,
    actionSequence: i.actionSequence || [], model: i.model || '',
    four: setChoices(i, 'fourPiece'), two: setChoices(i, 'twoPiece'),
    sets: (i.sets || []).join('，'), ids: (i.ids || []).join('，'),
    keepSets: !!i.matchEquippedSets, minLevel: i.minLevel ?? 0, rarity: i.rarity || '',
    slots: i.slots ?? [1, 2, 3, 4, 5, 6], fullCrit: !!i.fullCrit,
    team, buff: i.buff || {}, outside: i.outGameBuff || {},
    stun: !!i.stun, setTriggers: i.setTriggers || {}, engineStacks: i.engineStacks ?? null,
    engineConditions: i.engineConditions || {}, monsterLevel: i.monsterLevel || 60,
    enemy: i.monsterDefense || 60, reaction: i.anomalyReaction || '',
    reactionEvent: i.reactionEvent || '',
    reactionCoefficient: i.reactionCoefficient == null ? '' : String(i.reactionCoefficient * 100),
  }
}

export function Analysis({ ws, agent, setAgent, go, act, busy, notify, initialInput, sourceReport }) {
  const activeAgent = ws.agents.find((a) => a.name === agent)
  const overview = useAgentOverview(activeAgent, ws.rules)
  const [form, setForm] = useState(() => analysisForm(initialInput))
  const {training, coreActive, role, candidate, include, scenario, referenceRotation, rotationEnergy,
    moveShares, actionSequence, model, four, two, sets, ids, buff, outside, team, keepSets,
    minLevel, rarity, slots, fullCrit, stun, setTriggers, engineStacks, engineConditions,
    monsterLevel, reaction, reactionEvent, reactionCoefficient, enemy} = form
  const change = patch => setForm(prev => ({...prev, ...patch}))
  const setTeam = update => setForm(prev => ({...prev, team: update(prev.team)}))
  const [discQuery, setDiscQuery] = useState(''),
    [setComparison, setSetComparison] = useState({}),
    [mainStatComparison, setMainStatComparison] = useState({slot:5}),
    [result, setResult] = useState(null),
    [resultConfig, setResultConfig] = useState(null)
  const [planName, setPlanName] = useState('毕业配装'),
    [planID, setPlanID] = useState(''),
    [pollVersion, setPollVersion] = useState(0),
    [progress, setProgress] = useState(null)
  const plans = (ws.plans || []).filter((p) => p.input.agent === agent)
  // Workspace polling also refreshes history, account status and capture progress.
  // Only inventory and calculation data can change these two previews. The agent
  // revision changes when synced skills or recorded stats omitted from this view change.
  const previewRevision = useMemo(() => JSON.stringify([
    ws.profileId, ws.agents.map(a => [a.name, a.updated]), ws.discs, ws.rules,
    ws.weights, ws.triggerSettings, ws.setDescriptions, ws.setTriggers, ws.engineRules,
  ]), [ws])
  const equipped=ws.discs.filter(d=>d.owner===agent && agent)
  const scene = scenario.trim() || '默认'
  const weights = ws.weights.filter(w => w.agent === agent)
  const presets = weights.filter(w => w.source === 'preset')
  const triggerSettings = (ws.triggerSettings || []).filter(s => s.agent === agent)
  const selectedEngine=training.engine?.name ?? activeAgent?.engine
  const stackRule = ws.engineRules?.find(e => e.name === selectedEngine && (!e.specialty || e.specialty===activeAgent?.specialty))?.stars?.find(s => s.rank === (training.engine?.rank ?? activeAgent?.engineRank ?? 1))?.stacks
  const wornSetCounts = Object.entries(equipped.reduce((counts, disc) => {
    counts[disc.set] = (counts[disc.set] || 0) + 1
    return counts
  }, {})).map(([name, count]) => `${name} × ${count}`).join('、')
  const config=JSON.stringify([agent, form, weights, triggerSettings])
  const {progress: searchStatus, run: runCalculation, cancel: cancelSearch, reset: resetSearch} = useDiscCalculation()
  const previousAgent = useRef(agent)
  useEffect(() => {
    if (previousAgent.current === agent) return
    previousAgent.current = agent
    setForm(prev => ({...prev, candidate: '', training: {}, reactionEvent: '', coreActive: null,
      role: {}, engineStacks: null, engineConditions: {}, referenceRotation: '', rotationEnergy: '',
      moveShares: null, actionSequence: [], setTriggers: {},
      team: prev.team.map(t => t.name === agent ? {name:'', mode:'imported'} : t)}))
    setResult(null)
    setPlanID('')
    setSetComparison({})
    setMainStatComparison({slot:5})
    setProgress(null)
    resetSearch()
  }, [agent, resetSearch])
  const selectedTeam = []
  team.forEach((member, index) => {
    if (!member.name && member.mode) return
    selectedTeam.push(index === selectedTeam.length ? member : {...member, position: index + 1})
  })
  const combatOptions = {
      agent,
      ...role,
      ...(Object.keys(training).length ? {training}:{}),
      ...(coreActive!=null ? {coreActive}:{}),
      scenario: scene,
      ...(referenceRotation && {referenceRotation}),
      ...(rotationEnergy !== '' && {rotationEnergy:Number(rotationEnergy)}),
      ...(actionSequence.length ? {actionSequence} : moveShares && {moveShares}),
      model,
      includeOccupied: include,
      stun,
      monsterDefense: Number(enemy),
      monsterLevel: Number(monsterLevel),
      anomalyReaction: reaction,
      reactionEvent: reactionEvent || undefined,
      reactionCoefficient: reactionCoefficient === '' ? undefined : Number(reactionCoefficient)/100,
      team: selectedTeam,
      buff,
      outGameBuff: outside,
      setTriggers,
      engineConditions: Object.fromEntries(Object.entries(engineConditions).filter(([key])=>key.startsWith(selectedEngine+'/'))),
      ...(stackRule && engineStacks != null ? {engineStacks} : {}),
  }
  const splitNames = text => text.split(/[，,]/).map(s => s.trim()).filter(Boolean)
  const preview=useTeamPreview(previewRevision,combatOptions)
  const reserved=new Set(preview?.members?.flatMap(m=>m.discs.filter(Boolean).map(d=>d.id)))
  const available=ws.discs.filter(d=>!reserved.has(d.id) && (include || !d.unverified && (!d.owner || d.owner===agent ||
    preview?.members?.some(m=>m.name===d.owner && !m.discs.some(x=>x?.id===d.id)))))
  const singleDiscs = available.filter(d => d.owner !== agent && [d.set, d.owner, d.id, d.slot+'号位'].some(s => s?.includes(discQuery.trim())))
  const missingCandidate = candidate && !singleDiscs.some(d => d.id === candidate)
  const filterOptions = {matchEquippedSets: keepSets, fourPieceSets: four, twoPieceSets: two, sets: splitNames(sets), ids: splitNames(ids)}
  const setPreview = useSetPreview({...combatOptions, ...filterOptions, candidate, comparison:setComparison, mainStatComparison}, ws.profileId, previewRevision)
  const reactionChoices = Object.entries(setPreview.data?.reactionChoices || {}).filter(([,kind])=>kind===(reaction || 'elemental'))
  const setCandidates = setPreview.data?.agent === agent ? setPreview.data.candidates : null
  function changeTrigger(name, value) {
    setForm(previous => {
      const next = {...previous.setTriggers}
      if (value == null) delete next[name]
      else next[name] = value
      return {...previous, setTriggers: next}
    })
  }
  function options(opt) {
    if (opt && !slots.length) throw new Error('请至少勾选一个可替换槽位')
    return {...combatOptions, ...filterOptions, candidate, minLevel: Number(minLevel), rarity, slots, fullCrit}
  }
  function loadPlan(p) {
    resetSearch()
    setPlanID(p.id)
    setPlanName(p.name)
    setForm(analysisForm(p.input))
    setDiscQuery('')
    setSetComparison({})
    setMainStatComparison({slot:5})
    setProgress(null)
    setResultConfig(null)
    setResult(null)
  }
  useEffect(() => {
    if (!planID) return
    const ctl = new AbortController()
    let timer
    async function poll() {
      try {
        const v = await api('plan_status', { id: planID }, ctl.signal)
        setProgress(v)
        if (v.state === 'complete' && v.reportId) {
          const saved = await api('history_read', { id: v.reportId }, ctl.signal)
          setResult(saved.result)
        } else if (v.state === 'running') timer = setTimeout(poll, 1200)
      } catch (err) {
        if (err.name !== 'AbortError') timer = setTimeout(poll, 3500)
      }
    }
    poll()
    return () => {
      clearTimeout(timer)
      ctl.abort()
    }
  }, [planID, pollVersion])
  function runPlan(mode) {
    act('运行配装方案', async () => {
      resetSearch()
      const id = mode === 'resume' ? planID : (await api('plan_save', { name: planName, input: options(true) })).id
      const v = await api('plan_start', { id, mode })
      setPlanID(id)
      setProgress(v)
      setResultConfig({config,revision:previewRevision})
      setResult(null)
      setPollVersion((version) => version + 1)
      if (v.state === 'complete') setResult((await api('history_read', { id: v.reportId })).result)
    })
  }
  function calculate(opt) {
    act(opt ? searchBusyLabel : '计算边际收益', async () => {
      const opts = options(opt)
      try {
        const r = await runCalculation(opt, opts)
        setResult(r)
        setResultConfig({config,revision:previewRevision})
        notify('本次结果已存入计算记录')
      } catch (error) {
        if (error.name !== 'AbortError') throw error
        notify('计算已取消')
      }
    })
  }
  return (
    <>
      <div className="page-title analysis-heading">
        <h1>配装分析</h1>
        {activeAgent && (
          <AgentPicker agents={ws.agents} value={agent} label="当前代理人" onChange={setAgent} />
        )}
        <button onClick={() => go('capture')}>⌖　采集驱动盘</button>
      </div>
      {sourceReport && <p className="analysis-origin"><a href={'#history/'+encodeURIComponent(sourceReport.id)}>← 来源计算记录</a>
        <span>{sourceReport.agent} · {new Date(sourceReport.at).toLocaleString()}</span></p>}
      {activeAgent ? (
        <>
          <AgentOverview agent={activeAgent} overview={overview} stats={ws.stats} />
          <CurrentDiscs key={activeAgent.name} equipped={equipped} ws={ws} agent={activeAgent} />
          <Training key={'training-'+activeAgent.name} agent={activeAgent} rules={ws.engineRules || []} training={training} change={v=>change({training:v})} coreActive={coreActive} setCoreActive={v=>change({coreActive:v})} role={role} setRole={v=>change({role:v})}
            windowSteps={setPreview.data?.weights?.windowSteps} sequence={actionSequence} changeSequence={v=>change({actionSequence:v,moveShares:null})}/>
        </>
      ) : (
        <section className="hero analysis-empty">
          <div>
            <h2>选择你的代理人</h2>
            <p>导入代理人及驱动盘，比较换盘与强化收益。</p>
            <button className="primary" onClick={() => go('agents')}>添加代理人　↗</button>
          </div>
          <PhysicalDisc />
        </section>
      )}
      <TeamConfig {...{ws,agent,team,setTeam,include,preview,stun}} rank={training.rank ?? activeAgent?.rank} weights={setPreview.data?.weights} />
      <Panel collapsible defaultOpen title="驱动盘过滤" side={<small className="disc-filter-summary">
        <SetFilterSummary four={four} two={two} keepSets={keepSets} worn={wornSetCounts} />
        <span>{minLevel === 15 ? '仅 15 级' : minLevel ? `${minLevel} 级及以上` : '全部等级'} · {include ? '可借盘' : '不借盘'} · 可换 {slots.length} / 6 槽</span>
      </small>}>
        <label className="check">
          <input
            type="checkbox"
            checked={include}
            onChange={e => change({include: e.target.checked, candidate: ''})}
          />
          允许借用他人装备及佩戴状态待确认的驱动盘
        </label>
        <div className="form-grid">
          <Field title="最低盘等级"><Select aria-label="最低盘等级" value={String(minLevel)}
            onChange={e => change({minLevel: Number(e.target.value)})}
            items={Array.from({ length: 16 }, (_, i) => [String(i), i === 0 ? '全部等级' : '+' + i + (i === 15 ? '（满级 S 盘）' : ' 及以上')])} /></Field>
          <Field title="稀有度"><Select aria-label="稀有度" blank="全部" value={rarity} onChange={e => change({rarity:e.target.value})} items={['S','A','B']} /></Field>
        </div>
        <fieldset className="scope-slots"><legend>可替换槽位</legend>
          {[1,2,3,4,5,6].map((n) => <label className="check" key={n}><input type="checkbox" checked={slots.includes(n)}
            onChange={e => change({slots: e.target.checked ? [...slots,n].sort() : slots.filter(v => v !== n)})} />{n} 号</label>)}
          <small>未勾选的槽位使用身上的盘。</small>
        </fieldset>
        <label className="check"><input type="checkbox" checked={fullCrit} onChange={e => change({fullCrit:e.target.checked})} />
          要求局内满暴{activeAgent?.specialty === 'armorer' ? '（锋御 200%）' : ''} <small>每一招都要达到上限</small></label>
        {setPreview.data?.sets.map(({name, trigger, additionalTriggers}) => {
          const perStack = ws.setTriggers?.[name]?.inGame?.critical_rate
          if (!perStack || !(trigger?.max > 1) || ['unknown','ineligible'].includes(trigger.source)) return null
          const full = Math.abs(trigger.value-trigger.max) < 1e-9
          const linked = additionalTriggers?.find(t => ws.setTriggers?.[t.name]?.atMaxStacks)
          return <p className="crit-stacks" key={name}>
            <b>{name}四件套</b>
            <span>{full ? '全程 ' : '平均 '}{num(trigger.value)} / {trigger.max} 层</span>
            <span>{!full && '平均'}暴击率 +{num(perStack*trigger.value*100)}%</span>
            {linked && <span>{ws.setTriggers[linked.name].key}覆盖 {linked.source==='unknown' ? '待估算' : num(linked.value*100)+'%'}</span>}
          </p>
        })}
        <label className="check">
          <input
            type="checkbox"
            checked={keepSets}
            onChange={e => change({keepSets:e.target.checked})}
          />
          搜索保持当前套装与件数 {wornSetCounts}
        </label>
        <div className="form-grid set-pickers">
          <SetPicker label="四件套候选" choices={ws.sets} selected={four} onChange={four => change({four})} />
          <SetPicker label="两件套候选" choices={ws.sets} selected={two} onChange={two => change({two})} />
        </div>
        {setCandidates && <div className="actions">
          <button type="button" onClick={() => change({
            four: setCandidates.four.filter(name => ws.sets.includes(name)),
            two: setCandidates.two.filter(name => ws.sets.includes(name)), keepSets: false,
          })}>使用角色参考套装</button>
          <small>{setCandidates.basis}　<a href={setCandidates.source} target="_blank" rel="noreferrer">依据</a></small>
        </div>}
        <p className="hint">每组可多选。两组都选时，每套配装从两组各取一种不同套装，按四件＋两件比较。</p>
        <details className="disc-scope-extra">
          <summary>按套装名或实例 ID 限定搜索{(sets.trim() || ids.trim()) && ' · 已设置'}</summary>
          <div className="form-grid">
            <Field title="允许的套装（逗号分隔）">
              <input value={sets} onChange={e => change({sets:e.target.value})} />
            </Field>
            <Field title="仅搜索指定实例 ID（逗号分隔）">
              <input value={ids} onChange={e => change({ids:e.target.value})} />
            </Field>
          </div>
        </details>
      </Panel>
      <SetComparisonPanel preview={setPreview} onCompare={setSetComparison} overrides={setTriggers} change={changeTrigger} {...{agent, scene, act, busy, notify}} />
      {activeAgent && <MainStatComparisonPanel key={agent} preview={setPreview} stats={ws.stats} actor={activeAgent}
        simulatingRank={training.rank != null} options={mainStatComparison} onCompare={setMainStatComparison} />}
      <ExtraStats actor={activeAgent} outside={outside} combat={buff} setOutside={outside => change({outside})} setCombat={buff => change({buff})} />
      <Panel collapsible title="单盘替换与战斗条件" side={<small>{candidate ? '已选单盘' : '当前配装'} · {scenario.trim() || '默认'}</small>}>
        <div className="form-grid">
          <Field title="搜索候选盘">
            <input
              type="search"
              aria-label="搜索候选盘"
              placeholder="套装、槽位、佩戴者或盘 ID"
              value={discQuery}
              onChange={(e) => {
                setDiscQuery(e.target.value)
                change({candidate:''})
              }}
            />
          </Field>
          <Field title="候选驱动盘">
            <Select
              aria-label="候选驱动盘"
              items={[...(missingCandidate ? [[candidate, '当前不可选 · '+candidate]] : []),
                ...singleDiscs.map((d) => [
                  d.id,
                  discName(d) +
                    ' · ' +
                    statText(d.main, ws.stats) +
                    (d.owner ? ' · ' + d.owner : ''),
                ])]}
              blank="仅评估当前配装"
              value={candidate}
              onChange={e => change({candidate:e.target.value})}
            />
          </Field>
          <Field title="战斗场景">
            <input
              value={scenario}
              onChange={e => {
                const scenario = e.target.value
                change((scenario.trim() || '默认') === scene ? {scenario} :
                  {scenario, setTriggers:{}, engineStacks:null, engineConditions:{}})
              }}
            />
          </Field>
          <Field title="伤害模型">
            <Select
              items={[
                ['direct', '直伤期望'],
                ['anomaly', '异常伤害'],
                ['rupture', '贯穿伤害'],
                ['sharp', '锋御锐化伤害'],
              ]}
              blank="跟随代理人"
              value={model}
              onChange={e => change({model:e.target.value, reactionEvent:''})}
            />
          </Field>
          <Field title="怪物基础防御">
            <input type="number" min="1" value={enemy} onChange={e => change({enemy:e.target.value})} />
          </Field>
          <Field title="敌人等级"><input type="number" min="1" max="60" value={monsterLevel} onChange={e=>change({monsterLevel:e.target.value})} /></Field>
          {(model==='anomaly' || !model && activeAgent?.specialty==='anomaly') && <>
            <Field title="异常反应"><Select value={reaction}
              items={[['','常规属性异常'],['disorder','紊乱'],['abloom','异放'],['turbulence','乱流'],['weathering','风化'],['wind','共通风异常加成']]} onChange={e=>change({reaction:e.target.value, reactionEvent:''})} /></Field>
            {(reactionChoices.length>0 || reactionEvent) && <Field title="本人施加同属性异常后的单次结算">
              <Select value={reactionEvent} blank="按原异常倍率" items={reactionChoices.map(([name])=>[name,name])} onChange={e=>change({reactionEvent:e.target.value})} /></Field>}
            <Field title="反应基础倍率（%）"><input type="number" min="0" step="any" placeholder="留空按单位倍率比较" value={reactionCoefficient} onChange={e=>change({reactionCoefficient:e.target.value})} /></Field>
          </>}
        </div>
        {setPreview.data?.engine && <fieldset className="scope-slots trigger-settings"><legend>音擎触发条件</legend>
          <EquipmentTriggerField engine rule={setPreview.data.engine} override={engineStacks} change={engineStacks=>change({engineStacks})} {...{agent, scene, act, busy, notify}} />
        </fieldset>}
        {!!setPreview.data?.engineConditions?.length && <fieldset className="scope-slots trigger-settings"><legend>音擎触发条件</legend>
          {setPreview.data.engineConditions.map(rule=><EquipmentTriggerField key={rule.name} engine rule={rule}
            override={engineConditions[rule.name]} change={value=>change({engineConditions:{...engineConditions,[rule.name]:value}})}
            {...{agent,scene,act,busy,notify}} />)}
        </fieldset>}
        <label className="check">
          <input type="checkbox" checked={stun} onChange={e => change({stun:e.target.checked})} />
          敌人处于失衡
        </label>
      </Panel>
      <WeightEditor collapsible {...{ ws, agent, scenario, act, notify }} busy={busy || setPreview.pending || !!setPreview.error} current={setPreview.data?.weights || null} apply={moveShares=>change({actionSequence:[],moveShares})}>
        {presets.length > 0 && <div className="form-grid"><Field title="参考手法"><Select aria-label="参考手法" value={referenceRotation} blank="自动匹配影画、队友与战斗场景"
          items={[...presets.map(p=>[p.reference, p.reference]), ['none', '仅用本场景设置']]}
          onChange={e => change({referenceRotation:e.target.value, actionSequence:[], moveShares:null})} /></Field>
          {presets.some(p=>p.energyCost>0) && <Field title="本段可用能量"><input type="number" min="0" step="1" placeholder="按参考手法假设" value={rotationEnergy} onChange={e=>change({rotationEnergy:e.target.value})} /></Field>}
        </div>}
        {actionSequence.length>0 && <p className="hint">使用「模拟练度」中的 {actionSequence.length} 步手法。</p>}
        {moveShares && <button type="button" className="link" onClick={() => change({moveShares:null})}>撤销本次招式占比</button>}
      </WeightEditor>
      <RuleEditor {...{ ws, act, busy, notify }} />
      <Panel collapsible title="已保存方案与自动采集" side={<small>
        {progress && ['running', 'review'].includes(progress.state) ? progress.message || progress.stage : plans.find(p => p.id === planID)?.name || `${plans.length} 个已存方案`}
      </small>}>
        <div className="form-grid">
          <Field title="已保存方案"><Select aria-label="已保存方案" value={planID} blank="选择方案" items={plans.map((p) => [p.id, p.name])}
            onChange={(e) => { const p = plans.find((v) => v.id === e.target.value); if (p) loadPlan(p) }} /></Field>
          <Field title="方案名称"><input value={planName} maxLength={80} onChange={(e) => setPlanName(e.target.value)} /></Field>
        </div>
        <p className="hint">在游戏主菜单、代理人装备或驱动盘替换界面启动。程序自动筛选套装，只打开 15 级盘，用本次采集的候选盘计算。</p>
        <div className="actions">
          <button disabled={!agent || busy || progress?.state === 'running'} onClick={() => runPlan('inventory')}>保存并用现有库存计算</button>
          <button className="primary" disabled={!agent || busy || progress?.state === 'running'} onClick={() => runPlan('capture')}>保存并自动采集、计算</button>
        </div>
        {progress && progress.state !== 'idle' && <div role="status" className="hint">
          {progress.message || progress.stage}
          {progress.state === 'running' && progress.slot > 0 && ' · '+progress.slot+' 号位 '+(progress.position || 0)+' / '+(progress.pageEnd || '…')}
          {progress.visited > 0 && ' · 已检查 '+progress.visited+' 张，范围外 '+progress.skipped+' 张'}
          {progress.opened > 0 && ' · 读取 15 级盘详情 '+progress.opened+' 张'}
          {progress.elapsedMs > 0 && ' · 采集 '+scanDuration(progress.elapsedMs)+'，复用截图识别 '+progress.cacheHits+' 张'}
          {progress.state === 'review' && <div className="actions">
            {[...new Set(progress.reviews)].map((image, i) => <button key={image} onClick={() => go('capture', image)}>核对截图 {i + 1}</button>)}
            <button onClick={() => runPlan('resume')}>复核后继续计算</button></div>}
          {progress.reportId && <button onClick={() => go('history', progress.reportId)}>查看本次报告</button>}
        </div>}
        {progress?.search && <SearchProgress progress={progress.state === 'failed' || progress.state === 'interrupted'
          ? {...progress.search, stage:'failed', error:progress.message} : progress.search} />}
      </Panel>
      <footer className="analysis-run" aria-label="配装分析操作">
        <SearchProgress progress={searchStatus} cancel={cancelSearch} />
        <div className="actions">
          <button className="primary" disabled={!agent || busy} onClick={() => calculate(false)}>
            计算词条与换盘收益　→
          </button>
          <button disabled={!agent || busy} onClick={() => calculate(true)}>搜索六盘最优组合</button>
          {result?.reportId && <a className="report-permalink" href={'#history/'+result.reportId}>查看计算报告 ↗</a>}
        </div>
      </footer>
      {result && <section aria-label="本次分析结果">
        {!resultConfig && planID && <p className="hint" role="status">下方是此方案上次保存的结果。重新计算可使用当前库存。</p>}
        {resultConfig && (resultConfig.config !== config || resultConfig.revision !== previewRevision) && <p className="hint" role="status">配置或库存已更新。下方是上次计算的快照，重新计算可查看最新结果。</p>}
        <ReportView key={result.reportId} result={result} {...{ ws, go, act, busy }} />
      </section>}
    </>
  )
}
