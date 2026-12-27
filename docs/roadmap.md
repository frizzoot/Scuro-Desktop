# What comes next, and what is left out

Desktop covers the daily work with machines, access, projects and storage. The
work now is to finish the [platform checks](platform-checks.md) for the next
preview. The [changelog](../CHANGELOG.md) has what is new in it.

## Before Windows stops being experimental

- Scuro itself must qualify its WSL2 host.
- The open Windows cases must pass on a real PC: two distributions with the same
  machine name, two monitors with different scales, and files that OneDrive has
  only online.
- The program needs a signature.

## Later

- **Clone a machine.** This waits for a preview and a check of the source in
  `scuro clone`. The [decision](rename-and-clone.md) has the details.
- **Back up and verify a vault.** Today `scuro vault backup` does this in a
  terminal. In a window it needs a clear way to make and
  keep the private key that opens the backup.
- **Recipes in the form for a new machine.** Today you pick a policy file. A
  shared list needs recipes with versions.
- **Refresh by itself.** This needs a measurement of what a read costs in WSL2.

## Left out

| Not planned | Reason |
| --- | --- |
| Desktop on an ARM computer | Scuro runs there from source, with its terminal dashboard. A package of Desktop needs its own builds and tests first. |
| Managing machines on another computer | The boundary is the `scuro` command of one host and one account. A machine can still connect to one on a [paired host](guide.md#paired-hosts). |
| Pairing hosts | It needs an administrator, a terminal on both hosts and a comparison of the check digits. |
| A terminal inside the window | Your own terminal does this better, and the output of a machine stays out of the webview. |
| Installing Scuro or WSL | Both change the host. Their own installers explain and check that. |
| A service in the background | Nothing should run when the window is closed. |
| Dropping files on the window | The page would then supply a path. You choose files in the system dialog. |
| Repeating a change after a lost reply | Desktop cannot know if the first one took effect. It shows what it found. |
