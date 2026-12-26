# Rename and clone: decision

**The label can be changed. Clone is deferred.** **Edit Label** changes only
the label of a machine. Its hostname stays, and Scuro has no command that
changes it. The desktop has no control for a clone, also not a disabled one.
Use `scuro clone` in a terminal.

The desktop makes a change only if Scuro can refuse it when the machine is no
longer the one that the user reviewed. Start, removal and policy changes have
such a check. `scuro rename` got one for this feature. Clone has none. A read
just before the change does not help, because the machine can be replaced after
the read.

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

`scuro clone [-image IMAGE] [-hostname HOSTNAME] [-project PROJECT] [-start]
[-json] VM LABEL` saves a new machine with the saved policy and the image of
the original. Memory, vault and disk are not copied.

| Question | Result |
| --- | --- |
| Can the request name the reviewed source? | No. It does not accept `-definition`. A source that was replaced, or has another policy since the review, is copied as it is now. |
| Is there a preview? | No. It does not accept `-dry-run`. `scuro create -dry-run` describes a policy file, not a saved machine. |
| What access does the copy get? | All rules of the saved policy. The JSON result does not list them. A running source can have other rules in force. |
| Is a second request after a lost reply safe? | Only with `-hostname`. The second one is then refused, because the hostname is in use. Without it, Scuro made a second copy with `-2` in its hostname. |
| Is a partial result clear? | Yes. After a failed start, the result has `outcome`, `completed` and `failed_step`, and the copy stays saved and stopped. A project that does not exist is refused before anything is saved. |

**Reconsider when** `scuro clone -dry-run -json` returns the source, the new
hostname, the access, the image and the storage, and `scuro clone` accepts the
reviewed source and policy and refuses any other. Start with a stopped copy
that joins no project.

Do not build a clone from `scuro policy save` and `scuro create`. The two
commands do not share one check, so the source can change between them.

## Before a control for a clone is added

Repeat these cases for a clone on a real host: cancel, a source that is replaced
after the review, a partial result, a lost reply, two quick requests, another
account and the recovery from each one. A clone does not block a preview
release.
