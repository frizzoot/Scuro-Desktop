import test from 'node:test'
import assert from 'node:assert/strict'
import { desktop } from './fixture.mjs'

const files = { error: '', cancelled: false, ref: 'pick-1', names: ['notes.txt', '<b>plan</b>.pdf'], more: 0, folder: false, files: 2, bytes: 5 * 1024 * 1024, online: 0, path: 'C:\\Users\\dev\\Documents' }
const place = { error: '', cancelled: false, ref: 'place-1', names: ['Downloads'], more: 0, folder: true, files: 0, bytes: 0, online: 0, path: 'C:\\Users\\dev\\Downloads' }
const outcome = (status, message, more = {}) => ({ status, message, name: 'dev', plan: null, removal: null, comparison: null, deletion: null, project: null, pick: null, received: false, ...more })

async function open(t, answers = {}, extra = {}) {
  const { page, errors } = await desktop(t, 'windows', extra)
  await page.evaluate(({ files, place, answers }) => {
    window.requests = []
    Object.assign(window.answers, {
      PickCopyFiles: () => files, PickCopyFolder: () => ({ ...files, folder: true, names: ['project'], files: 1, bytes: 1 }), PickCopyPlace: () => place,
      CopyFiles: request => { window.requests.push(request); return new Promise(resolve => { window.finish = resolve }) },
      CancelCopy: () => {}, OpenReceived: () => '',
    }, Object.fromEntries(Object.entries(answers).map(([name, value]) => [name, () => value])))
  }, { files, place, answers })
  await page.locator('nav').getByRole('button', { name: 'Machines' }).click()
  await page.getByRole('button', { name: 'Development', exact: true }).click()
  await page.getByRole('button', { name: 'Copy Files' }).click()
  return { page, errors, form: page.locator('form.copy'), finish: value => page.evaluate(v => window.finish(v), value) }
}

test('files go to a machine, and other changes go on', async t => {
  const { page, errors, form, finish } = await open(t)
  const send = form.getByRole('button', { name: 'Copy Files' })
  assert.equal(await send.isDisabled(), true)
  assert.equal(await form.getByLabel('Directory', { exact: true }).inputValue(), '~/')
  await form.getByRole('button', { name: 'Choose Files' }).click()
  await form.getByText('notes.txt, <b>plan</b>.pdf').waitFor()
  await form.getByText('2 files, 5 MiB').waitFor()
  await form.getByText('A file with the same name in this directory is replaced.').waitFor()
  await form.getByLabel('Directory', { exact: true }).fill('~/work')
  await send.click()
  const notice = page.locator('dialog .operation')
  await notice.getByText('Copying 2 files, 5 MiB to Development…').waitFor()
  assert.deepEqual(await page.evaluate(() => window.requests), [{ ref: 'dev-1', from: false, path: '~/work', pick: 'pick-1' }])
  assert.equal(await send.isDisabled(), true)

  // The form can close. The copy goes on, and its machine says so.
  await form.getByRole('button', { name: 'Back to Details' }).click()
  await page.getByRole('button', { name: 'Stop', exact: true }).click()
  await page.getByText('The copy that is running ends.').waitFor()
  await page.getByRole('button', { name: 'Close Details' }).click()
  const footer = page.locator('.notifications')
  await footer.getByText('Copying 2 files').waitFor()

  // Another machine starts during the copy.
  await page.evaluate(result => { window.answers.StartMachine = () => result }, outcome('done', 'Web Server is running.', { name: 'web' }))
  await page.getByRole('button', { name: 'Web Server', exact: true }).click()
  await page.getByRole('button', { name: 'Start', exact: true }).click()
  await page.getByText('Web Server is running.').waitFor()
  await page.getByRole('button', { name: 'Close Details' }).click()

  // The bottom bar shows only the newest message. A copy that still runs comes
  // back after it.
  const shown = async () => (await footer.locator('.notice p').allInnerTexts()).join('|')
  await footer.getByText('Web Server is running.').waitFor()
  assert.equal(await shown(), 'Web Server is running.')
  await footer.getByRole('button', { name: 'Dismiss' }).click()
  assert.equal(await shown(), 'Copying 2 files, 5 MiB to Development…')
  await footer.getByRole('button', { name: 'Cancel Copy' }).waitFor()
  await page.getByRole('button', { name: 'Activity' }).click()
  await page.getByRole('heading', { name: 'In Progress' }).waitFor()
  await page.locator('.activity .attempt').first().getByText('Copy Files to dev').waitFor()
  await page.getByRole('dialog').getByRole('button', { name: 'Close', exact: true }).click()

  await finish(outcome('done', '2 files were copied to ~/work/ in Development.'))
  await footer.getByText('2 files were copied to ~/work/ in Development.').waitFor()
  assert.equal(await shown(), '2 files were copied to ~/work/ in Development.')

  // A result that was replaced does not come back.
  await page.evaluate(result => { window.answers.PauseMachine = () => result }, outcome('done', 'Development is paused.'))
  await page.getByRole('button', { name: 'Development', exact: true }).click()
  await page.getByRole('button', { name: 'Pause', exact: true }).click()
  await page.getByText('Development is paused.').waitFor()
  await page.getByRole('button', { name: 'Close Details' }).click()
  await footer.getByText('Development is paused.').waitFor()
  assert.equal(await shown(), 'Development is paused.')
  await footer.getByRole('button', { name: 'Dismiss' }).click()
  await footer.getByText('No notifications').waitFor()
  await page.getByRole('button', { name: 'Activity' }).click()
  await page.getByText('Scuro copied all files.').waitFor()
  assert.equal(await page.locator('.activity .attempt').count(), 3)
  assert.deepEqual(errors, [])
})

test('a copy can be cancelled and corrected', async t => {
  const { page, errors, form, finish } = await open(t)
  await form.getByRole('button', { name: 'Choose Folder' }).click()
  await form.getByText('1 file, 1 byte').waitFor()
  await form.getByRole('button', { name: 'Copy Files' }).click()
  await page.getByRole('button', { name: 'Cancel Copy' }).click()
  assert.equal(await page.getByRole('button', { name: 'Cancelling…' }).isDisabled(), true)
  assert.ok((await page.evaluate(() => window.calls)).includes('CancelCopy'))
  await finish(outcome('cancelled', 'The copy was cancelled.'))
  await page.locator('dialog').getByText('The copy was cancelled.').waitFor()

  // The form keeps what was entered. Files that changed are shown again.
  await form.getByRole('button', { name: 'Copy Files' }).click()
  await finish(outcome('changed', 'The files changed.', { pick: { ...files, ref: 'pick-2', files: 3 } }))
  await form.getByText('3 files, 5 MiB').waitFor()
  await form.getByRole('button', { name: 'Copy Files' }).click()
  assert.equal(await page.evaluate(() => window.requests.at(-1).pick), 'pick-2')
  await finish(outcome('done', '3 files were copied.'))
  await form.waitFor({ state: 'detached' })
  assert.equal(await page.evaluate(() => document.activeElement.textContent.trim()), 'Copy Files')
  assert.deepEqual(errors, [])
})

test('files come from a machine into a new folder', async t => {
  const { page, errors, form, finish } = await open(t)
  await form.getByRole('button', { name: 'From the Machine' }).click()
  await form.getByText('nothing on this PC is replaced').waitFor()
  await form.getByRole('button', { name: 'Choose Folder' }).click()
  await form.getByText(place.path).waitFor()
  const send = form.getByRole('button', { name: 'Copy Files' })
  assert.equal(await send.isDisabled(), true)
  await form.getByLabel('File or Directory').fill('/var/log/syslog')
  await send.click()
  assert.deepEqual(await page.evaluate(() => window.requests), [{ ref: 'dev-1', from: true, path: '/var/log/syslog', pick: 'place-1' }])
  await finish(outcome('done', 'The log was copied.', { received: true }))
  await page.getByRole('button', { name: 'Open Folder' }).click()
  assert.ok((await page.evaluate(() => window.calls)).includes('OpenReceived'))
  assert.deepEqual(errors, [])
})

test('a selection that fails or is cancelled changes nothing', async t => {
  const { page, errors, form } = await open(t)
  await form.getByRole('button', { name: 'Choose Files' }).click()
  await form.getByText('2 files, 5 MiB').waitFor()
  await page.evaluate(() => { window.answers.PickCopyFiles = () => ({ error: '', cancelled: true }); window.answers.PickCopyFolder = () => ({ error: 'src is a link.' }) })
  await form.getByRole('button', { name: 'Choose Files' }).click()
  await form.getByRole('button', { name: 'Choose Folder' }).click()
  await form.getByText('src is a link.').waitFor()
  await form.getByText('2 files, 5 MiB').waitFor()
  assert.deepEqual(errors, [])
})

test('the policy decides if a machine takes copies', async t => {
  const { page, errors } = await desktop(t)
  await page.evaluate(() => { window.details.copy = '' })
  await page.locator('nav').getByRole('button', { name: 'Machines' }).click()
  await page.getByRole('button', { name: 'Development', exact: true }).click()
  await page.getByText('Access and Protections').waitFor()
  const button = page.getByRole('button', { name: 'Copy Files' })
  await page.locator('[aria-disabled=true]').waitFor()
  await button.click({ force: true })
  await page.getByRole('alert').getByText('The policy allows no copies.').waitFor()
  assert.equal(await page.locator('form.copy').count(), 0)
  await page.getByRole('button', { name: 'Close Details' }).click()

  // Without SSH, there is no home directory to start from.
  await page.evaluate(() => { window.details.copy = 'agent' })
  await page.getByRole('button', { name: 'Development', exact: true }).click()
  await button.click()
  assert.equal(await page.getByLabel('Directory', { exact: true }).inputValue(), '')
  await page.getByText('In a Debian machine, that is root.').waitFor()
  assert.deepEqual(errors, [])
})
