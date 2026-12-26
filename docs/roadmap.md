# What comes next, and what is left out

Desktop covers the daily work with machines, access, projects and storage. The
work now is to finish the [platform checks](platform-checks.md) for the first
preview.

## Before Windows stops being experimental

- Scuro itself must qualify its WSL2 host.
- The open Windows cases must pass on a real PC: two distributions with the same
  machine name, two monitors with different scales, and files that OneDrive has
  only online.
- The program needs a signature.

## Later

- **Clone a machine.** This waits for a preview and a check of the source in
  `scuro clone`. The [decision](rename-and-clone.md) has the details.
- **Recipes in the form for a new machine.** Today you pick a policy file. A
  shared list needs recipes with versions.
- **Refresh by itself.** This needs a measurement of what a read costs in WSL2.

## Left out

| Not planned | Reason |
| --- | --- |
| Managing machines on another computer | The boundary is the `scuro` command of one host and one account. A machine can still connect to one on a [paired host](guide.md#paired-hosts). |
| Pairing hosts | It needs an administrator, a terminal on both hosts and a comparison of the check digits. |
| A terminal inside the window | Your own terminal does this better, and the output of a machine stays out of the webview. |
| Installing Scuro or WSL | Both change the host. Their own installers explain and check that. |
| A service in the background | Nothing should run when the window is closed. |
| Dropping files on the window | The page would then supply a path. You choose files in the system dialog. |
| Repeating a change after a lost reply | Desktop cannot know if the first one took effect. It shows what it found. |
