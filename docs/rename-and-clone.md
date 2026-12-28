# Rename and clone: decision

**The label can be changed, and a machine can be cloned.** **Edit Label** changes
only the label of a machine. Its hostname stays, and Scuro has no command that
changes it. **Clone Machine** saves a stopped copy.

The desktop makes a change only if Scuro can refuse it when the machine is no
longer the one that the user reviewed. A read just before the change does not
help, because the machine can be replaced after the read. `scuro clone` has such
a check since Scuro v0.1.0-alpha.3. With an older Scuro, the desktop has no
control for a clone, also not a disabled one.

## What was checked

The commands of the Scuro development version of 2026-12-22 ran against its own
daemon code, with a stand-in for the part that runs VMs. They did not run on a
real host. The check of `scuro rename` was added after that and was tested in
the same way.

## Rename

`scuro rename [-definition ID] [-json] VM LABEL` changes the label. The
hostname, the address, the policy, the storage and the projects stay. The JSON
result has `name`, `old_label` and `label`.

| Question | Result |
| --- | --- |
| Can the request name the reviewed machine? | Yes, with `-definition`. Before this option, a rename changed a machine that was made again with the same hostname, and reported success. An older Scuro does not accept the option and changes nothing. |
| Can it refuse if the label changed since the review? | No. The desktop compares the label just before the change. If somebody changes it after that, the last change wins. Nothing else depends on the label, and it can be changed back. |
| Is there a preview? | No, and it needs none. The desktop can show the hostname and both labels itself. |
| Can two machines have one label? | Yes, without a warning. A command that uses this label then changes nothing and lists the hostnames. |
| Is a second request after a lost reply safe? | Yes, if nobody else changed the label in the meantime. |

**Edit Label** shows the hostname that stays. It warns if another machine has
the same label, or has it as its hostname, because a command in a terminal then
needs `@HOSTNAME`. The label can still be used.

On Windows, a label cannot contain a quotation mark or a backslash, because WSL
can change them on their way to Scuro. If Scuro reports another label than the
one that was entered, the desktop shows it.

## Clone

`scuro clone -dry-run -json -definition ID VM LABEL` shows the copy and saves
nothing. `scuro clone -json -definition ID -base BASE -hostname HOSTNAME VM LABEL`
saves it. Memory, vault and disk are not copied.

| Question | Result |
| --- | --- |
| Can the request name the reviewed source? | Yes, with `-definition` and the `base` of the preview. It is refused when the machine, its saved policy, its login keys or the settings of the copy are not the same. |
| What access does the copy get? | All rules of the saved policy. The preview has the whole policy, and `rules_differ` when the running source has other rules in force. |
| What else is copied? | The public SSH keys for login. The preview has their number, and the review shows it. |
| Is a second request after a lost reply safe? | Yes. The hostname is fixed to the reviewed one, so the second request is refused because the hostname is in use. |

A copy starts stopped and joins no project. Both can be done after it exists.

Do not build a clone from `scuro policy save` and `scuro create`. The two
commands do not share one check, so the source can change between them.

## Still to check on a real host

Cancel, a source that is replaced after the review, a lost reply, two quick
requests, another account and the recovery from each one.
