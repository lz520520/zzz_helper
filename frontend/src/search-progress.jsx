import React, { useCallback, useEffect, useRef, useState } from 'react'
import { api, num } from './shared'

export const searchBusyLabel = '搜索六个槽位'

export function useDiscCalculation() {
  const [progress, setProgress] = useState(null)
  const active = useRef(null)
  useEffect(() => () => {
    active.current?.abort()
    active.current = null
  }, [])
  const reset = useCallback(() => {
    active.current?.abort()
    active.current = null
    setProgress(null)
  }, [])

  async function run(search, input) {
    const controller = new AbortController()
    active.current?.abort()
    active.current = controller
    setProgress(search ? {stage:'preparing', evaluated:0} : null)
    const receive = value => {
      if (active.current === controller && !controller.signal.aborted) setProgress(value)
    }
    try {
      const result = await api(search ? 'optimize' : 'evaluate', input, controller.signal, search ? receive : undefined)
      controller.signal.throwIfAborted()
      if (search) receive({stage:'complete', evaluated:result.evaluated, total:result.evaluated})
      return result
    } catch (err) {
      if (search && active.current === controller) {
        setProgress(p => ({...p, stage:controller.signal.aborted ? 'cancelled' : 'failed', error:err.message}))
      }
      throw err
    } finally {
      if (active.current === controller) active.current = null
    }
  }
  return {progress, run, reset, cancel: () => active.current?.abort()}
}

const stages = {
  preparing:'正在筛选候选盘', searching:'正在搜索六盘组合', finalizing:'正在生成配装报告',
  complete:'搜索完成', cancelled:'搜索已取消', failed:'搜索失败',
}

export function SearchProgress({progress, cancel}) {
  if (!progress) return null
  const {stage, evaluated = 0, total = 0} = progress
  const running = ['preparing','searching','finalizing'].includes(stage)
  const percent = total > 0 ? Math.floor(evaluated / total * 100) : null
  return <section className={'search-progress'+(running && cancel ? ' search-progress-live' : '')} aria-label="六盘搜索进度">
    <div><strong role="status">{stages[stage]}</strong>
      {percent != null && <b>{percent}%</b>}
      {running && cancel && <button type="button" onClick={cancel}>取消搜索</button>}
    </div>
    <progress aria-label="六盘搜索进度" max={total || 1} value={total ? evaluated : running ? undefined : 0} />
    {stage !== 'preparing' && <small>已评估 {num(evaluated)}{total > 0 && ' / '+num(total)} 种组合</small>}
    {stage === 'failed' && progress.error && <p>{progress.error}</p>}
  </section>
}
