# Roadmap

Desktop covers the everyday management of machines, access rules, projects and storage. The next
step is to complete the [platform checks](platform-checks.md) for the next preview. The
[changelog](../CHANGELOG.md) lists the changes in this preview.

## Required before the Windows version is no longer experimental

- Scuro must complete the tests of its WSL2 support.
- The remaining Windows tests must pass on a real PC: two distributions that contain a machine
  with the same name, two monitors with different scaling, and files that OneDrive stores only
  online.
- The program must be code-signed.

## Later

- **Recipes in the New Machine form.** Currently, a recipe must be selected as a policy file. A
  shared list of recipes requires recipes with version numbers.
- **Automatic refresh.** This first requires a measurement of how long a refresh takes in WSL2.

## Not planned

| Function | Reason |
| --- | --- |
| Desktop on an ARM computer | Scuro supports these computers with its terminal dashboard. Desktop packages for ARM would require separate builds and tests. |
| Managing machines on another computer | Desktop uses the `scuro` command of one host and one account. A machine can still connect to a machine on a [paired host](guide.md#paired-hosts). |
| Pairing hosts | Pairing requires root access, a terminal on both hosts and a comparison of the verification digits. |
| A terminal inside the window | A separate terminal program has more functions, and the output of a machine does not reach the web page inside the window. |
| Installation of Scuro or WSL | Both change the host. Their own installers explain and check these changes. |
| Background service | No part of Desktop should run while its window is closed. |
| Dropping files on the window | The web page inside the window would then provide the path of the file. Only the file dialog of the operating system can guarantee that the user selected the file. |
| Repeating a change after a lost connection | Desktop cannot determine whether the first change took effect. It displays the current state of the host instead. |
