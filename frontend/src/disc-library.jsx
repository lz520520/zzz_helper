import React, {
  useCallback,
  useDeferredValue,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from 'react'
import { createArtworkCache } from './artwork'
import { DiscAttributes, Rank, shortName } from './records'
import { api, Field, Select } from './shared'
import './library.css'

const pageSize = 30
const emptyFilters = {
  query: '',
  slot: 0,
  status: '',
  owner: '',
  set: '',
  rarity: '',
  main: '',
  sub: '',
  minLevel: '',
  maxLevel: '',
}
const slots = [1, 2, 3, 4, 5, 6]

function DiscImage({ image, fallback = null }) {
  return image ? <img src={image.src} alt="" decoding="sync" /> : fallback
}

function Sleeve({ disc, cover }) {
  return (
    <span className={'disc-sleeve grade-' + (disc.rarity || 'unknown')}>
      <span className="sleeve-art">
        <DiscImage
          image={cover}
          fallback={<span className="vinyl-fallback" />}
        />
      </span>
      <span className="sleeve-slot">{String(disc.slot).padStart(2, '0')}</span>
      {disc.rarity && <b className="sleeve-grade">{disc.rarity}</b>}
    </span>
  )
}

function Detail({ item, ws, onManage }) {
  if (!item) return <p className="empty">选择一张驱动盘查看详情。</p>
  const { disc, wearer, cover, portrait } = item
  const desc = ws.setDescriptions?.[disc.set]
  const count =
    disc.owner && !disc.unverified
      ? ws.discs.filter(
          (d) => d.owner === disc.owner && d.set === disc.set && !d.unverified,
        ).length
      : 0
  const status = disc.unverified
    ? '佩戴者待确认'
    : disc.owner
      ? shortName(wearer) || disc.owner
      : '未装备'
  return (
    <>
      <div className="disc-inspect-head">
        <div>
          <small>{disc.slot} 号位</small>
          <h2>
            {disc.set}
            <span> [{disc.slot}]</span>
          </h2>
          <div className="inspect-level">
            <Rank value={disc.rarity} /> 等级 {disc.level}
            {disc.rarity === 'S'
              ? ' / 15'
              : disc.rarity === 'A'
                ? ' / 12'
                : disc.rarity === 'B'
                  ? ' / 9'
                  : ''}
          </div>
        </div>
        <div className="inspect-art">
          <DiscImage
            image={cover}
            fallback={<span className="vinyl-fallback" />}
          />
        </div>
      </div>
      <div className="inspect-wearer">
        <DiscImage image={portrait} />
        <span>
          {disc.owner && !disc.unverified ? '已装备 · ' : ''}
          {status}
        </span>
      </div>
      <div className="inspect-stats">
        <DiscAttributes disc={disc} stats={ws.stats} headings />
      </div>
      <section className="inspect-effects">
        <h3>套装效果</h3>
        {[2, 4].map((n) => (
          <div key={n} className={count >= n ? 'effect-on' : ''}>
            <span>{n} 件套</span>
            <p>{(n === 2 ? desc?.two : desc?.four) || '暂无套装说明'}</p>
            <small>
              {count >= n ? '已激活' : count > 0 ? count + ' / ' + n : '未激活'}
            </small>
          </div>
        ))}
      </section>
      {disc.unknown?.length > 0 && (
        <p className="record-warning">{disc.unknown.join(' / ')}</p>
      )}
      <button className="inspect-manage" onClick={() => onManage(disc)}>
        管理这张驱动盘
      </button>
    </>
  )
}

export function DiscLibrary({ ws, agent, onManage }) {
  const [filters, setFilters] = useState(emptyFilters)
  const [expanded, setExpanded] = useState(false)
  const [offset, setOffset] = useState(0)
  const [selectedID, select] = useState('')
  const [result, setResult] = useState(null)
  const [error, setError] = useState('')
  const [retryCount, setRetryCount] = useState(0)
  const dialog = useRef(null)
  const grid = useRef(null)
  const resultsArea = useRef(null)
  const artwork = useRef(null)
  const token = sessionStorage.getItem('zzz-token') || ''
  const inventorySnapshot = useMemo(() => JSON.stringify(ws.discs), [ws.discs])
  // Workspace polls replace the agents array. Keep the lookup stable unless
  // a name or portrait used by the inventory actually changes.
  const ownerSnapshot = useMemo(
    () =>
      JSON.stringify(
        ws.agents.map(({ name, shortName, portrait }) => ({
          name,
          shortName,
          portrait,
        })),
      ),
    [ws.agents],
  )
  const deferredQuery = useDeferredValue(filters.query.trim())
  const agents = useMemo(
    () =>
      new Map(JSON.parse(ownerSnapshot).map((owner) => [owner.name, owner])),
    [ownerSnapshot],
  )
  const availableSets = useMemo(
    () =>
      [...new Set(ws.discs.map((d) => d.set))].sort((a, b) =>
        a.localeCompare(b, 'zh-CN'),
      ),
    [ws.discs],
  )
  const request = JSON.stringify({
    query: deferredQuery,
    set: filters.set,
    slot: filters.slot,
    owner: filters.owner,
    rarity: filters.rarity,
    main: filters.main,
    sub: filters.sub,
    status:
      filters.status === 'usable' ? (agent ? '' : 'free') : filters.status,
    agent: filters.status === 'usable' ? agent : '',
    minLevel: filters.minLevel === '' ? undefined : Number(filters.minLevel),
    maxLevel: filters.maxLevel === '' ? undefined : Number(filters.maxLevel),
    limit: pageSize,
    offset,
  })
  function applyFilters(next) {
    // Even an empty result must extend to the bottom of the current viewport,
    // or the browser will clamp the document's scroll position.
    const area = resultsArea.current
    area.style.minBlockSize =
      window.scrollY > 0
        ? `max(0px, calc(100dvh - ${area.getBoundingClientRect().top}px))`
        : ''
    setOffset(0)
    setFilters(next)
  }
  function change(key, value) {
    if (filters[key] === value) return
    applyFilters((prev) => ({ ...prev, [key]: value }))
  }
  useEffect(() => {
    const cache = createArtworkCache(token, ws.profileId)
    artwork.current = cache
    setResult(null)
    return () => cache.dispose()
  }, [token, ws.profileId])
  useEffect(() => {
    const ctl = new AbortController()
    const cache = artwork.current
    setError('')
    api('disc_page', JSON.parse(request), ctl.signal)
      .then(async (data) => {
        if (ctl.signal.aborted) return
        if (offset && offset >= data.total) {
          setOffset(
            Math.max(0, Math.floor((data.total - 1) / pageSize) * pageSize),
          )
          return
        }
        const items = await Promise.all(
          data.discs.map(async (disc) => {
            const wearer = agents.get(disc.owner)
            const [cover, portrait] = await Promise.all([
              cache.get(disc.icon),
              cache.get(wearer?.portrait),
            ])
            return { disc, wearer, cover, portrait }
          }),
        )
        if (!ctl.signal.aborted) {
          setResult({ request, total: data.total, offset: data.offset, items })
        }
      })
      .catch((e) => {
        if (!ctl.signal.aborted) setError(e.message)
      })
    return () => ctl.abort()
  }, [
    request,
    inventorySnapshot,
    agents,
    offset,
    retryCount,
    token,
    ws.profileId,
  ])
  const updating = result?.request !== request
  const items = result?.items || []
  const total = result?.total ?? 0
  const displayedOffset = result?.offset ?? 0
  const paginated = total > pageSize

  // Keep the pager at the same position on short final pages. Size the page
  // from the rendered tiles so it follows the grid's column count and zoom.
  useLayoutEffect(() => {
    if (!paginated) return
    const list = grid.current
    const frame = list.parentElement
    function sizePage() {
      const style = getComputedStyle(list)
      const columns = style.gridTemplateColumns.split(' ').length
      const rows = Math.ceil(pageSize / columns)
      const tileHeight = list.firstElementChild.getBoundingClientRect().height
      const gap = parseFloat(style.rowGap)
      frame.style.minBlockSize = rows * tileHeight + (rows - 1) * gap + 'px'
    }
    sizePage()
    const observer = new ResizeObserver(sizePage)
    observer.observe(list)
    return () => {
      observer.disconnect()
      frame.style.removeProperty('min-block-size')
    }
  }, [paginated])
  const selected = items.find(({ disc }) => disc.id === selectedID) || items[0]
  const active = Object.keys(emptyFilters).filter(
    (k) => filters[k] !== emptyFilters[k],
  ).length
  const statItems = ws.stats.map((s) => [s.key, s.label])
  function field(key, title, items, blank = '全部') {
    return (
      <Field title={title}>
        <Select
          aria-label={title}
          blank={blank}
          items={items}
          value={filters[key]}
          onChange={(e) => change(key, e.target.value)}
        />
      </Field>
    )
  }
  const closeDialog = useCallback(() => dialog.current?.close(), [])
  function choose(d) {
    select(d.id)
    if (window.matchMedia('(max-width: 760px)').matches)
      dialog.current?.showModal()
  }
  const inspect = (
    <Detail
      item={selected}
      ws={ws}
      onManage={(d) => {
        closeDialog()
        onManage(d)
      }}
    />
  )
  return (
    <div className="disc-library">
      <section className="library-controls" aria-label="库存筛选">
        <div className="library-filter-bar">
          <div className="slot-selector" aria-label="槽位">
            {[0, ...slots].map((slot) => (
              <button
                key={slot}
                aria-pressed={filters.slot === slot}
                onClick={() => change('slot', slot)}
              >
                {slot || '全部槽位'}
              </button>
            ))}
          </div>
          <button
            className="expand-filter"
            aria-label={active ? '筛选，已启用 ' + active + ' 项' : '筛选'}
            aria-expanded={expanded}
            onClick={() => setExpanded(!expanded)}
          >
            筛选 {expanded ? '▴' : '▾'}
            {active > 0 && (
              <span className="filter-count" aria-hidden="true">
                {active}
              </span>
            )}
          </button>
        </div>
        <div className="filter-search">
          <input
            type="search"
            aria-label="搜索驱动盘"
            placeholder="搜索套装、佩戴者或实例 ID"
            value={filters.query}
            onChange={(e) => change('query', e.target.value)}
          />
          <Select
            aria-label="佩戴状态"
            blank="全部佩戴状态"
            items={[
              ['equipped', '已装备'],
              ['free', '未装备'],
              [
                'usable',
                agent
                  ? '可供' + (shortName(agents.get(agent)) || agent) + '使用'
                  : '可供配装',
              ],
              ['unverified', '佩戴者待确认'],
            ]}
            value={filters.status}
            onChange={(e) => change('status', e.target.value)}
          />
        </div>
        {expanded && (
          <div className="library-advanced">
            {field('set', '套装', availableSets)}
            {field(
              'owner',
              '佩戴者',
              ws.agents.map((a) => [a.name, shortName(a)]),
            )}
            {field('rarity', '稀有度', [
              ['S', 'S 级'],
              ['A', 'A 级'],
              ['B', 'B 级'],
              ['unknown', '未记录'],
            ])}
            {field('main', '主属性', statItems)}
            {field(
              'sub',
              '副属性',
              ws.stats.filter((s) => s.roll).map((s) => [s.key, s.label]),
            )}
            <div className="field">
              <span>等级范围</span>
              <div className="filter-level">
                <input
                  aria-label="最低等级"
                  type="number"
                  min="0"
                  max="15"
                  value={filters.minLevel}
                  placeholder="0"
                  onChange={(e) => change('minLevel', e.target.value)}
                />
                <span>–</span>
                <input
                  aria-label="最高等级"
                  type="number"
                  min="0"
                  max="15"
                  value={filters.maxLevel}
                  placeholder="15"
                  onChange={(e) => change('maxLevel', e.target.value)}
                />
              </div>
            </div>
          </div>
        )}
      </section>
      <div className="vault-layout" ref={resultsArea}>
        <section
          className="vault-results"
          aria-label="库存盘列表"
          aria-busy={updating && !error}
        >
          <header className="vault-count">
            <h2>{active ? '筛选结果' : '全部驱动盘'}</h2>
            <span aria-live="polite">
              {error ? '筛选未完成' : result ? total + ' 张' : '读取中…'}
            </span>
            {active > 0 && (
              <button
                className="quiet"
                onClick={() => applyFilters(emptyFilters)}
              >
                清空筛选
              </button>
            )}
          </header>
          {error && (
            <p className="empty" role="alert">
              {error}{' '}
              <button onClick={() => setRetryCount((n) => n + 1)}>重试</button>
            </p>
          )}
          {result && !items.length && !error && (
            <p className="empty">
              {ws.discs.length
                ? '没有符合这些条件的驱动盘。'
                : '库存为空，可录入驱动盘或同步战绩。'}
            </p>
          )}
          {items.length > 0 && (
            <div
              className={paginated ? 'sleeve-page paginated' : 'sleeve-page'}
            >
              <div className="sleeve-grid" ref={grid}>
                {items.map(({ disc: d, wearer, cover, portrait }) => (
                  <button
                    key={d.id}
                    className="sleeve-tile"
                    aria-label={
                      d.set +
                      ' ' +
                      d.slot +
                      ' 号位，等级 ' +
                      d.level +
                      '，' +
                      (d.unverified ? '佩戴者待确认' : d.owner || '未装备')
                    }
                    aria-pressed={selected?.disc.id === d.id}
                    onClick={() => choose(d)}
                  >
                    <Sleeve disc={d} cover={cover} />
                    {d.owner && (
                      <span className="sleeve-owner" title={d.owner}>
                        <DiscImage
                          image={portrait}
                          fallback={(shortName(wearer) || d.owner).slice(0, 1)}
                        />
                      </span>
                    )}
                    <span className="sleeve-name">{d.set}</span>
                    <span className="sleeve-level">
                      等级 <b>{d.level}</b>
                    </span>
                  </button>
                ))}
              </div>
            </div>
          )}
          {paginated && (
            <div className="pagination">
              <button
                disabled={!displayedOffset}
                aria-disabled={updating || !displayedOffset}
                onClick={() => {
                  if (!updating) setOffset(displayedOffset - pageSize)
                }}
              >
                上一页
              </button>
              <span>
                {Math.floor(displayedOffset / pageSize) + 1} /{' '}
                {Math.ceil(total / pageSize)}
              </span>
              <button
                disabled={displayedOffset + pageSize >= total}
                aria-disabled={updating || displayedOffset + pageSize >= total}
                onClick={() => {
                  if (!updating) setOffset(displayedOffset + pageSize)
                }}
              >
                下一页
              </button>
            </div>
          )}
        </section>
        <section className="disc-inspector" aria-label="选中驱动盘详情">
          {inspect}
        </section>
      </div>
      <dialog ref={dialog} className="disc-sheet" aria-label="驱动盘详情">
        <button className="sheet-close" onClick={closeDialog}>
          关闭
        </button>
        {inspect}
      </dialog>
    </div>
  )
}
