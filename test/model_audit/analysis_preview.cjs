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
    '四件与两件预览可见，敌人等级 60 → 50 → 60')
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
