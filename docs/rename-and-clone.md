# Rename and clone: decision

**Edit Label** changes only the label of a machine. Its hostname stays the same, because Scuro has
no command that changes it. **Clone Machine** saves a stopped copy of a machine.

Desktop offers a change only if Scuro can refuse it when the machine is no longer the one that the
user reviewed. It is not enough for Desktop to read the machine again just before the change,
because the machine can still be replaced after this. `scuro clone` has such a check since Scuro
v0.1.0-alpha.3. With an older version of Scuro, Desktop does not show an action for cloning.

## Tests

The commands of the Scuro development version of 2026-12-22 were tested with the code of its
daemon and a replacement for the part that runs VMs, not on a real host. The check in
`scuro rename` was added later and was tested in the same way.

## Rename

`scuro rename [-definition ID] [-json] VM LABEL` changes the label. The hostname, the address, the
policy, the storage and the projects do not change. The JSON result contains `name`, `old_label`
and `label`.

| Question | Result |
| --- | --- |
| Can the request identify the reviewed machine? | Yes, with `-definition`. Without this option, a rename also changed a new machine that was created with the same hostname, and reported success. An older version of Scuro refuses the option and changes nothing. |
| Can it refuse if the label changed after the review? | No. Desktop compares the label just before the change. If somebody changes it after that, the last change is used. Nothing else depends on the label, and it can be changed back. |
| Is there a preview? | No, and none is necessary. Desktop can display the hostname and both labels itself. |
| Can two machines have the same label? | Yes, without a warning. A command that uses this label then changes nothing and lists the hostnames. |
| Is it safe to repeat the request if the reply was lost? | Yes, if nobody else changed the label since then. |

**Edit Label** shows that the hostname does not change. It displays a warning if the label is
already the label or the hostname of another machine, because a command in a terminal must then
use `@HOSTNAME`. The label can still be used.

On Windows, a label cannot contain a quotation mark or a backslash, because WSL can change these
characters before they reach Scuro. If Scuro reports a different label than the one that was
entered, Desktop displays it.

## Clone

`scuro clone -dry-run -json -definition ID VM LABEL` displays the copy without saving it.
`scuro clone -json -definition ID -base BASE -hostname HOSTNAME VM LABEL` saves it. The memory,
the vault and the disk are not copied.

| Question | Result |
| --- | --- |
| Can the request identify the reviewed machine? | Yes, with `-definition` and the `base` of the preview. Scuro refuses the request if the machine, its saved policy, its login keys or the settings of the copy have changed. |
| What access does the copy get? | All rules of the saved policy. The preview contains the complete policy, and `rules_differ` if the running machine currently uses other rules. |
| What else is copied? | The public SSH keys for the login. The preview contains their number, and the review displays it. |
| Is it safe to repeat the request if the reply was lost? | Yes. The request contains the reviewed hostname, so Scuro refuses a second request because the hostname is already in use. |

A copy is not started and does not belong to a project. It can be started and added to a project
later.

Do not replace `scuro clone` with a combination of `scuro policy save` and `scuro create`. These
two commands have no common check, so the machine could change between them.

## Remaining tests on a real host

Cancelling a clone, a machine that is replaced after the review, a lost reply, two requests in
quick succession, another account, and the recovery from each of these cases.
