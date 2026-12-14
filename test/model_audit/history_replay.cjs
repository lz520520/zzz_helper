// Runs against a local test inventory. Pass the ID of a six-disc search with an energy budget.
// The two calculations below intentionally create new reports.
const assert = require('node:assert/strict')
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright')

async function main() {
  const [origin, id] = process.argv.slice(2)
  assert.ok(origin && id, 'Usage: node history_replay.cjs ORIGIN REPORT_ID')
  const browser = await chromium.launch({ executablePath: process.env.CHROME_PATH })
  try {
    const page = await browser.newPage({ locale: 'zh-CN', viewport: {width: 1440, height: 960} })
    const errors = [], calculations = []
    page.on('pageerror', e => errors.push(e.message))
    page.on('request', r => {
      if (/\/api\/op\/(optimize|evaluate)$/.test(r.url())) calculations.push(r)
    })
    const read = async key => {
      const response = await page.request.post(origin + '/api/op/history_read', {data: {id: key}})
      assert.ok(response.ok(), 'cannot read test report')
      return response.json()
    }
    const source = await read(id)
    const input = source.result.input
    assert.ok(source.result.pool && input.rotationEnergy != null)
    await page.addInitScript(() => sessionStorage.removeItem('zzz-active-agent'))
    const open = async title => {
      const summary = page.locator('summary').filter({ hasText: title }).first()
      if (!await summary.evaluate(el => el.parentElement.open)) await summary.click()
    }
    const select = label => page.getByRole('combobox', {name: label, exact: true})
    const budget = page.getByRole('spinbutton', {name: '本段可用能量', exact: true})
    async function calculate(operation, button) {
      const [res] = await Promise.all([
        page.waitForResponse(r => r.url().endsWith('/api/op/' + operation), {timeout: 180000}),
        page.getByRole('button', {name: button}).click(),
      ])
      const result = operation === 'optimize' && res.ok()
        ? JSON.parse((await res.text()).trimEnd().split('\n').at(-1)).result
        : await res.json()
      assert.ok(res.ok(), JSON.stringify(result))
      assert.notEqual(result.reportId, id)
      await page.locator('a[href="#history/'+result.reportId+'"]').waitFor()
      return result
    }

    await page.goto(origin + '/#history/' + id)
    await page.getByRole('button', {name: '继续测试 ↗'}).click()
    await page.waitForURL('**/#analysis/' + id)
    await select('当前代理人').waitFor()
    assert.equal(await select('当前代理人').inputValue(), input.agent)
    for (const [i, member] of (input.team || []).entries()) {
      assert.equal(await select('队友 ' + (member.position || i+1)).inputValue(), member.name)
    }
    assert.equal(await select('最低盘等级').inputValue(), String(input.minLevel || 0))
    assert.equal(await select('稀有度').inputValue(), input.rarity || '')
    assert.equal(await page.getByLabel('允许借用他人装备', {exact: false}).isChecked(), !!input.includeOccupied)
    await open('按套装名或实例 ID 限定搜索')
    const ids = await page.getByLabel('仅搜索指定实例 ID', {exact: false}).inputValue()
    assert.deepEqual(ids.split('，').filter(Boolean), input.ids || [])
    await open('招式伤害占比')
    assert.equal(await budget.inputValue(), String(input.rotationEnergy))
    assert.equal(calculations.length, 0, 'opening the editor ran a calculation')

    const repeated = await calculate('optimize', '搜索六盘最优组合')
    assert.deepEqual(repeated.input.team, input.team)
    assert.deepEqual(repeated.input.fourPieceSets, input.fourPieceSets)
    assert.deepEqual(repeated.input.twoPieceSets, input.twoPieceSets)
    assert.deepEqual(repeated.input.slots, input.slots)
    assert.deepEqual(repeated.input.ids, input.ids)
    assert.equal(repeated.evaluated, source.result.evaluated)
    assert.deepEqual(repeated.alternative.slots, source.result.alternative.slots)
    assert.ok(Math.abs(repeated.alternative.score - source.result.alternative.score) < 1e-6)

    const editedBudget = input.rotationEnergy === 40 ? 0 : 40
    await budget.fill(String(editedBudget))
    await page.waitForResponse(r => r.url().endsWith('/api/op/workspace'))
    assert.equal(await budget.inputValue(), String(editedBudget), 'workspace refresh lost the edit')
    let editedTeam = input.team
    if (input.team?.length === 2) {
      await select('队友 1').fill('')
      await select('队友 1').press('Escape')
      editedTeam = [{...input.team[1], position:2}]
    }
    await open('单盘替换与战斗条件')
    const candidates = select('候选驱动盘')
    const candidate = await candidates.locator('option').nth(1).getAttribute('value')
    assert.ok(candidate)
    await candidates.selectOption(candidate)
    const edited = await calculate('evaluate', /计算词条与换盘收益/)
    assert.equal(edited.input.rotationEnergy, editedBudget)
    assert.equal(edited.input.candidate, candidate)
    assert.deepEqual(edited.input.team, editedTeam)
    assert.deepEqual(edited.input.ids, input.ids)
    assert.deepEqual(edited.input.twoPieceSets, input.twoPieceSets)
    assert.deepEqual(await read(id), source, 'original report changed')

    const saved = await read(edited.reportId)
    const timestamp = await page.evaluate(at => new Date(at).toLocaleString(), saved.at)
    await page.getByRole('navigation').getByRole('button', {name: '计算记录'}).click()
    const row = page.getByRole('row')
      .filter({has: page.getByRole('cell', {name: input.agent, exact:true})})
      .filter({has: page.getByRole('cell', {name: saved.kind, exact:true})})
      .filter({has: page.getByRole('cell', {name: timestamp, exact:true})})
    await row.getByRole('button', {name: '继续测试', exact: true}).click()
    await page.waitForURL('**/#analysis/' + edited.reportId)
    await page.reload()
    await open('招式伤害占比')
    await open('单盘替换与战斗条件')
    assert.equal(await budget.inputValue(), String(editedBudget))
    assert.equal(await candidates.inputValue(), candidate)
    if (input.team?.length === 2) {
      assert.equal(await select('队友 1').inputValue(), '')
      assert.equal(await select('队友 2').inputValue(), input.team[1].name)
    }
    await page.getByRole('link', {name: '← 来源计算记录'}).click()
    await page.waitForURL('**/#history/' + edited.reportId)
    assert.equal(calculations.length, 2)
    assert.deepEqual(errors, [])
    console.log(JSON.stringify({
      agent:input.agent, team: input.team?.map(t=>t.name), search:repeated.reportId, evaluated:repeated.evaluated,
      score:repeated.alternative.score, edited:edited.reportId, editedBudget,
      editedBaseline:edited.baseline.score, candidates:input.ids?.length, originalIntact:true,
    }))
  } finally {
    await browser.close()
  }
}

main().catch(err => {console.error(err); process.exitCode = 1})
