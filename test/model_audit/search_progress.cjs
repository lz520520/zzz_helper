// Use a reproducible search long enough to observe intermediate progress.
// A cancelled run creates no report. The second search saves one new report.
const assert = require('node:assert/strict')
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright')

async function main() {
  const [origin, id] = process.argv.slice(2)
  assert.ok(origin && id, 'Usage: node search_progress.cjs ORIGIN REPORT_ID')
  const browser = await chromium.launch({executablePath: process.env.CHROME_PATH})
  try {
    const page = await browser.newPage({locale:'zh-CN', viewport:{width:1440,height:900}})
    const errors = []
    page.on('pageerror', e => errors.push(e.message))
    const api = async (op, data) => {
      const response = await page.request.post(origin+'/api/op/'+op, {data})
      assert.ok(response.ok(), op+' failed')
      return response.json()
    }
    const history = async () => (await api('workspace', {})).history.map(r => r.id)
    const source = (await api('history_read', {id})).result
    const initialHistory = await history()
    await page.goto(origin+'/#analysis/'+id)
    const footer = page.locator('.analysis-run')
    const button = footer.getByRole('button', {name:'搜索六盘最优组合'})
    await button.waitFor()
    await footer.evaluate(el => {
      window.searchSamples = []
      new MutationObserver(() => {
        const bar = el.querySelector('progress')
        const stage = el.querySelector('.search-progress strong')?.textContent
        const last = window.searchSamples.at(-1)
        if (['正在搜索六盘组合','正在生成配装报告','搜索完成'].includes(stage) && bar?.hasAttribute('value') && bar.value !== last?.done) {
          window.searchSamples.push({done:bar.value, total:bar.max})
        }
      }).observe(el, {attributes:true, childList:true, characterData:true, subtree:true})
    })
    await button.click()
    const partial = await (await page.waitForFunction(() => {
      const card = document.querySelector('.analysis-run .search-progress-live')
      const bar = card?.querySelector('progress')
      if (!bar || !(bar.value > 0 && bar.value < bar.max)) return false
      window.scrollTo(0, 0)
      const rect = bar.getBoundingClientRect()
      const sample = {done:bar.value, total:bar.max, visible:rect.top>=0 && rect.bottom<=innerHeight}
      card.querySelector('button').click()
      return sample
    }, null, {timeout:90000})).jsonValue()
    assert.ok(partial.visible)
    assert.equal(partial.total, source.evaluated)
    await footer.getByText('搜索已取消', {exact:true}).waitFor()
    assert.deepEqual(await history(), initialHistory)

    await page.setViewportSize({width:390, height:844})
    await page.evaluate(() => { window.searchSamples = [] })
    const start = Date.now()
    await button.click()
    const link = footer.getByRole('link', {name:'查看计算报告 ↗'})
    await link.waitFor({timeout:180000})
    await footer.getByText('搜索完成', {exact:true}).waitFor()
    const resultId = (await link.getAttribute('href')).split('/').at(-1)
    const result = (await api('history_read', {id:resultId})).result
    const samples = await page.evaluate(() => window.searchSamples)
    assert.ok(samples.some(s => s.done>0 && s.done<s.total))
    for (let i=1; i<samples.length; i++) assert.ok(samples[i].done >= samples[i-1].done)
    assert.deepEqual(samples.at(-1), {done:result.evaluated, total:result.evaluated})
    assert.deepEqual(result.alternative.slots, source.alternative.slots)
    assert.equal(result.evaluated, source.evaluated)
    assert.ok(Math.abs(result.alternative.score-source.alternative.score)<1e-6)
    assert.deepEqual((await history()).filter(key => !initialHistory.includes(key)), [resultId])
    assert.deepEqual(errors, [])
    console.log(JSON.stringify({cancelledAt:partial.done, total:partial.total, updates:samples.length,
      elapsedMs:Date.now()-start, evaluated:result.evaluated, score:result.alternative.score, reportId:resultId}))
  } finally {
    await browser.close()
  }
}
main().catch(err => {console.error(err); process.exitCode = 1})
