const assert = require('node:assert/strict')
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright')

const base = new URL(process.argv[2] || 'http://127.0.0.1:34119')
const agent = process.argv[3] || '菲欧妮·蕾法爱菈'

async function openPanel(page, title) {
  const summary = page.locator('summary').filter({ hasText: title })
  if (!await summary.evaluate(el => el.parentElement.open)) await summary.click()
}

async function previewAfter(page, operation, matches, action) {
  const [response] = await Promise.all([
    page.waitForResponse(r => r.url().endsWith('/api/op/' + operation) &&
      matches(r.request().postDataJSON())),
    action(),
  ])
  assert.equal(response.status(), 200, operation + ' HTTP ' + response.status())
  return response.json()
}

async function check(page) {
  const failures = []
  page.on('pageerror', e => failures.push(e.message))
  page.on('response', r => {
    if (r.url().includes('/api/op/') && !r.ok()) failures.push(r.status() + ' ' + new URL(r.url()).pathname)
  })
  await page.goto(new URL('/#agents/' + encodeURIComponent(agent), base).href)
  await page.getByRole('button', { name: '配装分析 ↗' }).click()
  const filter = page.locator('summary.panel-head').filter({ hasText: /^驱动盘过滤/ })
  const comparison = page.locator('summary.panel-head').filter({ hasText: /^套装属性对比/ })
  await comparison.waitFor()
  assert.ok(await comparison.evaluate(summary => {
    const panel = summary.parentElement
    return !panel.open && panel.previousElementSibling?.querySelector(':scope > summary h2')?.textContent === '驱动盘过滤'
  }), '套装对比应独立位于驱动盘过滤下方，默认收起')
  const sets = page.getByRole('region', { name: '套装收益预览' })
  const training = await previewAfter(page, 'training_preview', x => x.agent === agent,
    () => openPanel(page, /^模拟练度/))
  const labels = { basic_attack: '普通攻击', dodge: '闪避', assist: '支援技', special_attack: '特殊技', chain_attack: '连携与终结' }
  for (const [skill, label] of Object.entries(labels)) {
    const level = training.skills[skill]
    assert.ok(level > 0, agent + ' 的库存需要记录' + label + '等级')
    await page.locator('input[aria-label="' + label + '等级"][placeholder="' + level + '"]').waitFor()
  }
  const basic = page.getByRole('spinbutton', { name: '普通攻击等级' })
  const override = training.skills.basic_attack === 1 ? 2 : training.skills.basic_attack - 1
  const changed = await previewAfter(page, 'training_preview', x => x.training?.skills?.basic_attack === override,
    () => basic.fill(String(override)))
  assert.equal(changed.skills.basic_attack, override)
  const restored = await previewAfter(page, 'training_preview', x => x.agent === agent && !x.training?.skills,
    () => basic.fill(''))
  assert.equal(restored.skills.basic_attack, training.skills.basic_attack)

  for (const [picker, set] of [['四件套候选', '自由蓝调'], ['两件套候选', '法厄同之歌']]) {
    await openPanel(page, new RegExp('^' + picker))
    await page.getByRole('group', { name: picker }).getByRole('checkbox', { name: set, exact: true }).check()
  }
  await comparison.filter({ hasText: '固定自由蓝调四件套' }).waitFor()
  assert.equal(await comparison.evaluate(el => el.parentElement.open), false)
  await filter.click()
  await comparison.click()
  await sets.getByRole('table', { name: '两件套属性对比' }).waitFor()
  assert.equal(await filter.evaluate(el => el.parentElement.open), false)
  await sets.getByRole('button', { name: '局内面板', exact: true }).click()
  await comparison.press('Enter')
  await comparison.press('Enter')
  assert.equal(await sets.getByRole('button', { name: '局内面板', exact: true }).getAttribute('aria-pressed'), 'true')
  await openPanel(page, /^单套独立收益与触发设置/)
  const four = sets.getByRole('article', { name: '自由蓝调收益' })
  const two = sets.getByRole('article', { name: '法厄同之歌收益' })
  await four.getByText('四件合计', { exact: true }).waitFor()
  await two.getByText('两件收益', { exact: true }).waitFor()
  const main = page.locator('.main-stat-panel')
  assert.equal(await main.evaluate(el => el.open), false)
  await openPanel(page, /^主属性对比/)
  const reference = main.getByRole('combobox', { name: '参照主属性' })
  const target = main.getByRole('combobox', { name: '对比主属性' })
  const currentKey = await reference.inputValue(), otherKey = await target.inputValue()
  assert.notEqual(currentKey, otherKey)
  if (currentKey !== 'penetration_radio') assert.equal(otherKey, 'penetration_radio')
  const gains = main.locator('.main-stat-gain strong')
  const initialGain = await gains.innerText()
  const rank = page.getByRole('spinbutton', { name: '影画', exact: true })
  const alternateRank = training.rank === 2 ? 0 : 2
  const simulated = await previewAfter(page, 'set_preview', x => x.training?.rank === alternateRank,
    () => rank.fill(String(alternateRank)))
  assert.equal(simulated.rank, alternateRank)
  await main.locator('summary').filter({hasText: '模拟 ' + alternateRank + ' 影 · 单人'}).waitFor()
  await main.getByRole('button', {name:'局内面板'}).click()
  await main.getByRole('checkbox', {name:'显示相同属性'}).check()
  assert.ok(await main.getByRole('cell', {name:'相同', exact:true}).count() > 0)
  const reset = await previewAfter(page, 'set_preview', x => x.training?.rank == null, () => rank.fill(''))
  assert.equal(reset.rank, training.rank)
  await main.locator('summary').filter({hasText: '战绩 ' + training.rank + ' 影 · 单人'}).waitFor()
  assert.equal(await gains.innerText(), initialGain)
  const reversed = await previewAfter(page, 'set_preview', x => x.mainStatComparison?.reference === otherKey,
    () => reference.selectOption(otherKey))
  const current = reversed.mainStatComparison.rows.find(row => row.key === currentKey)
  const other = reversed.mainStatComparison.rows.find(row => row.key === otherKey)
  assert.equal(reversed.mainStatComparison.equipped, currentKey)
  assert.equal(Number.parseFloat(initialGain), Number(((other.score / current.score - 1) * 100).toFixed(2)))
  await main.locator('section[aria-busy="false"]').waitFor()
  assert.equal(await target.inputValue(), currentKey)
  assert.equal(Number.parseFloat(await gains.innerText()), Number(current.relativeGain.toFixed(2)))
  for (const slot of [4, 6, 5]) {
    const preview = await previewAfter(page, 'set_preview', x => x.mainStatComparison?.slot === slot,
      () => main.getByRole('button', { name: slot + ' 号位', exact: true }).click())
    assert.equal(preview.mainStatComparison.reference, preview.mainStatComparison.equipped)
    assert.equal(preview.mainStatComparison.rows.length, slot === 5 ? 10 : 6)
    await main.locator('section[aria-busy="false"]').waitFor()
  }
  assert.equal(await gains.innerText(), initialGain)
  assert.equal(await sets.getByRole('button', { name: '局内面板', exact: true }).getAttribute('aria-pressed'), 'true')
  await openPanel(page, /^单盘替换与战斗条件/)
  const enemy = page.getByRole('spinbutton', { name: '敌人等级' })
  const estimates = await previewAfter(page, 'set_preview', x => x.monsterLevel === 50 &&
    x.fourPieceSets?.includes('自由蓝调') && x.twoPieceSets?.includes('法厄同之歌'), () => enemy.fill('50'))
  assert.ok(estimates.sets.some(x => x.name === '自由蓝调' && x.pieces === 4 && Number.isFinite(x.fourGain)))
  assert.ok(estimates.sets.some(x => x.name === '法厄同之歌' && Number.isFinite(x.twoGain)))
  await previewAfter(page, 'set_preview', x => x.agent === agent && x.monsterLevel === 60, () => enemy.fill('60'))
  await page.locator('section[aria-label="套装收益预览"][aria-busy="false"]').waitFor()
  assert.equal(await page.getByRole('alert').count(), 0)
  assert.deepEqual(failures, [])
  console.log(base.origin, agent, '技能', Object.keys(labels).map(k => training.skills[k]).join('/'),
    '普攻', training.skills.basic_attack, '→', override, '→', restored.skills.basic_attack,
    '四件与两件预览可见，主属性双向对比，槽位 5 → 4 → 6 → 5，敌人等级 60 → 50 → 60')
}

async function main() {
  const browser = await chromium.launch({ executablePath: process.env.CHROME_PATH })
  try {
    await check(await browser.newPage({ viewport: { width: 1440, height: 960 }, locale: 'zh-CN' }))
  } finally {
    await browser.close()
  }
}
main().catch(error => { console.error(error); process.exitCode = 1 })
