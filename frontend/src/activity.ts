import type { Outcome, Page } from './desktop'

export type ActivityAction =
  | 'create-start' | 'save-stopped' | 'start' | 'stop' | 'restart' | 'pause' | 'resume'
  | 'block' | 'restore' | 'pause-all' | 'resume-all' | 'block-network' | 'restore-network'
  | 'apply-policy' | 'edit-label' | 'clone' | 'remove-machine' | 'delete-vault' | 'delete-disk' | 'delete-image'
  | 'create-project' | 'rename-project' | 'delete-project' | 'join-project' | 'leave-project'
  | 'connect-project' | 'disconnect-project' | 'accept-project' | 'add-forward' | 'stop-forward' | 'copy-to' | 'copy-from'

// One submitted change. The epoch ties it to the host that was selected.
export interface Attempt {
  id: number
  epoch: number
  action: ActivityAction
  subject: string // for display only, or empty
  startedAt: number
}

// This holds no text from Scuro. A result can contain paths and diagnostics.
export interface ActivityEntry extends Attempt {
  receivedAt: number
  status: Outcome['status']
}

export const limit = 20

export const titles: Record<ActivityAction, string> = {
  'create-start': 'Create and Start',
  'save-stopped': 'Save Stopped',
  start: 'Start',
  stop: 'Stop',
  restart: 'Restart',
  pause: 'Pause',
  resume: 'Resume',
  // These are for all machines, so they have no subject.
  block: 'Block Networking',
  restore: 'Restore Networking',
  'block-network': 'Block Network',
  'restore-network': 'Restore Network',
  'pause-all': 'Pause All Machines',
  'resume-all': 'Resume All Machines',
  'apply-policy': 'Apply Policy',
  'edit-label': 'Edit Label',
  clone: 'Clone Machine',
  'remove-machine': 'Remove Machine',
  'delete-vault': 'Delete Vault',
  'delete-disk': 'Delete Disk',
  'delete-image': 'Delete Image',
  // The subject is the name of the project.
  'create-project': 'Create Project',
  'rename-project': 'Rename Project',
  'delete-project': 'Delete Project',
  'join-project': 'Add Machine to Project',
  'leave-project': 'Remove Machine from Project',
  'connect-project': 'Connect Machines in Project',
  'disconnect-project': 'Disconnect Machines in Project',
  'accept-project': 'Accept Access in Project',
  'add-forward': 'Add Forward to',
  'stop-forward': 'Stop Forward to',
  'copy-to': 'Copy Files to',
  'copy-from': 'Copy Files from',
}

export const results: Record<Outcome['status'], { label: string, tone: string }> = {
  done: { label: 'Confirmed', tone: 'ok' },
  partial: { label: 'Partly Completed', tone: 'warning' },
  unknown: { label: 'Unconfirmed', tone: 'warning' },
  rejected: { label: 'Rejected', tone: 'error' },
  changed: { label: 'Review Changed', tone: 'warning' },
  failed: { label: 'Not Completed', tone: 'error' },
  cancelled: { label: 'Cancelled', tone: '' },
}

// A name that is long or unusual is left out. The action still says what
// kind of resource it was.
export function subjectOf(name: string) {
  return /^[\p{L}\p{N}][\p{L}\p{N}._-]{0,62}$/u.test(name) ? name : ''
}

// Add a result once. The ID gives the order, because a clock can change.
export function record(entries: ActivityEntry[], attempt: Attempt, status: Outcome['status'], receivedAt: number): ActivityEntry[] {
  if (entries.some(e => e.id === attempt.id)) return entries
  const { id, epoch, action, subject, startedAt } = attempt
  return [{ id, epoch, action, subject, startedAt, receivedAt, status }, ...entries]
    .sort((a, b) => b.id - a.id).slice(0, limit)
}

// What to do next, from the action and the status only.
export function guidance({ action, status }: Pick<ActivityEntry, 'action' | 'status'>) {
  if (action.startsWith('copy-')) {
    if (status === 'done') return 'Scuro copied all files.'
    if (status === 'rejected') return 'Nothing was copied. Correct the cause and copy again.'
    if (status === 'changed') return 'The files changed after you chose them, so nothing was copied.'
    if (status === 'unknown') return 'The result is not known. Check the files before you copy them again.'
  }
  switch (status) {
    case 'done':
      if (action === 'remove-machine') return 'Scuro confirmed the removal. Storage that was kept is under Assets.'
      return 'Scuro confirmed this change. The host can have changed since then.'
    case 'partial':
      if (action === 'create-start') return 'Look for the saved machine before you create another one.'
      if (action.endsWith('-project')) return 'Some policies changed, and others did not. Open the project and review the same change again.'
      if (action === 'apply-policy') return 'The active rules can differ from the policy for the next start. Open the machine and compare them.'
      return 'Some steps completed. Check the current state before you continue.'
    case 'unknown':
      return 'The result is not known, and the request can still be running. Refresh and check the list before you try again.'
    case 'rejected':
      return 'The change was refused. Correct the cause or start a new review.'
    case 'changed':
      return 'The review was out of date, so nothing was sent. Start a new review.'
    case 'failed':
    case 'cancelled':
      return 'The copy ended early. Files that were already copied stay.'
  }
}

export interface Destination { page: Page, section: string, label: string, anchor?: string }

export function destination(action: ActivityAction): Destination {
  if (['block', 'restore', 'pause-all', 'resume-all'].includes(action)) return { page: 'Home', section: '', label: 'View Block and Pause', anchor: 'controls-title' }
  if (action === 'delete-vault') return { page: 'Assets', section: 'Vaults', label: 'View Vaults' }
  if (action === 'delete-disk') return { page: 'Assets', section: 'Disks', label: 'View Disks' }
  if (action === 'delete-image') return { page: 'Assets', section: 'Images', label: 'View Images' }
  if (action.endsWith('-forward')) return { page: 'Network', section: 'Forwards', label: 'View Forwards' }
  if (action.endsWith('-project')) return { page: 'Home', section: '', label: 'View Projects', anchor: 'projects-title' }
  return { page: 'Machines', section: '', label: 'View Machines' }
}
